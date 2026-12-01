package server

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"

	"github.com/go-kratos/kratos/v3/log"
)

type rawSyslogMsg struct {
	sourceIP   string
	raw        string
	receivedAt time.Time
}

// SyslogServer 实现 kratos transport.Server, 监听 UDP Syslog (默认 0.0.0.0:1514),
// 解析 RFC3164/RFC5424 多厂商交换机日志并异步批量入库, 高危安全/环路事件自动升级告警。
type SyslogServer struct {
	addr        string
	managedOnly bool
	devices     biz.DeviceRepo
	alerts      *biz.AlertUsecase
	tel         *biz.Telemetry

	queue chan rawSyslogMsg
	done  chan struct{}

	mu      sync.Mutex
	conn    *net.UDPConn
	stopped bool
}

func NewSyslogServer(c *conf.Collector, devices biz.DeviceRepo, alerts *biz.AlertUsecase, tel *biz.Telemetry) *SyslogServer {
	return &SyslogServer{
		addr:        strings.TrimSpace(c.GetSyslogAddr()),
		managedOnly: c.GetSyslogManagedOnly(),
		devices:     devices,
		alerts:      alerts,
		tel:         tel,
		queue:       make(chan rawSyslogMsg, 4096),
		done:        make(chan struct{}),
	}
}

func (s *SyslogServer) Start(_ context.Context) error {
	if s.addr == "" {
		log.Info("Syslog listener disabled (collector.syslog_addr is empty)")
		return nil
	}
	udpAddr, err := net.ResolveUDPAddr("udp", s.addr)
	if err != nil {
		return err
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.conn = conn
	s.mu.Unlock()
	log.Info("Syslog UDP listener started", "addr", s.addr, "managed_only", s.managedOnly)

	go s.drainLoop()

	buf := make([]byte, 8192)
	for {
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			s.mu.Lock()
			stopped := s.stopped
			s.mu.Unlock()
			if stopped {
				return nil
			}
			log.Warn("syslog read error", "err", err)
			continue
		}
		raw := strings.TrimSpace(string(buf[:n]))
		if raw == "" || remote == nil {
			continue
		}
		select {
		case s.queue <- rawSyslogMsg{sourceIP: remote.IP.String(), raw: raw, receivedAt: time.Now()}:
			if s.tel != nil {
				s.tel.RecordSyslog(false)
			}
		default:
			// 队列满时丢弃新消息而非阻塞 UDP 收包循环
			if s.tel != nil {
				s.tel.RecordSyslog(true)
			}
		}
	}
}

func (s *SyslogServer) Stop(_ context.Context) error {
	s.mu.Lock()
	already := s.stopped
	s.stopped = true
	conn := s.conn
	s.mu.Unlock()
	if !already {
		close(s.done)
	}
	if conn != nil {
		return conn.Close()
	}
	return nil
}

func (s *SyslogServer) drainLoop() {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	const maxBatch = 100
	batch := make([]rawSyslogMsg, 0, maxBatch)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		s.flushBatch(batch)
		batch = batch[:0]
	}
	for {
		select {
		case <-s.done:
			for {
				select {
				case m := <-s.queue:
					batch = append(batch, m)
					if len(batch) >= maxBatch {
						flush()
					}
				default:
					flush()
					return
				}
			}
		case m := <-s.queue:
			batch = append(batch, m)
			if len(batch) >= maxBatch {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (s *SyslogServer) flushBatch(msgs []rawSyslogMsg) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// 批内缓存 sourceIP -> (deviceID, deviceName) 避免重复查库
	type devInfo struct {
		id      uint
		name    string
		managed bool
	}
	cache := make(map[string]devInfo, len(msgs))
	entries := make([]*biz.SyslogEntry, 0, len(msgs))
	for _, m := range msgs {
		info, ok := cache[m.sourceIP]
		if !ok && s.devices != nil {
			if d, err := s.devices.FindByIP(ctx, m.sourceIP); err == nil && d != nil {
				info = devInfo{id: d.ID, name: d.Name, managed: d.Managed}
			}
			cache[m.sourceIP] = info
		}
		if s.managedOnly && (info.id == 0 || !info.managed) {
			continue
		}
		sev, fac, tag, msg := ParseSyslogPacket(m.raw)
		entries = append(entries, &biz.SyslogEntry{
			SourceIP: m.sourceIP, DeviceID: info.id, DeviceName: info.name,
			Severity: sev, Facility: fac, Tag: tag, Message: msg, ReceivedAt: m.receivedAt,
		})
	}
	if len(entries) == 0 {
		return
	}
	if err := s.alerts.RecordSyslogBatch(ctx, entries); err != nil {
		log.Warn("record syslog batch failed", "count", len(entries), "err", err)
	}
}

var syslogFacilities = []string{
	"kern", "user", "mail", "daemon", "auth", "syslog", "lpr", "news",
	"uucp", "cron", "authpriv", "ftp", "ntp", "audit", "alert", "clock",
	"local0", "local1", "local2", "local3", "local4", "local5", "local6", "local7",
}

// ParseSyslogPacket 解析 RFC3164/RFC5424 及华为/思科/H3C/锐捷 Syslog 报文中的 PRI/Facility/Severity/Tag/Message。
func ParseSyslogPacket(raw string) (severity int, facility, tag, message string) {
	severity = 6 // info
	facility = "local7"
	rest := raw
	if strings.HasPrefix(rest, "<") {
		if end := strings.IndexByte(rest, '>'); end > 1 && end <= 4 {
			if pri, err := strconv.Atoi(rest[1:end]); err == nil && pri >= 0 {
				severity = pri & 7
				facIdx := pri >> 3
				if facIdx >= 0 && facIdx < len(syslogFacilities) {
					facility = syslogFacilities[facIdx]
				}
				rest = strings.TrimSpace(rest[end+1:])
			}
		}
	}
	// 1. 华为/H3C 双百分号格式: ... %%01IFNET/4/LINK_STATE(l)[12]: ...
	if idx := strings.Index(rest, "%%"); idx >= 0 {
		sub := rest[idx:]
		if colon := strings.Index(sub, ":"); colon > 0 && colon < 80 {
			tag = strings.TrimSpace(sub[:colon])
			message = strings.TrimSpace(sub[colon+1:])
			return
		}
	}
	// 2. Cisco / Ruijie / Arista 格式: ... %LINK-3-UPDOWN: ... 或 %ETHCNTR-3-LOOP_BACK_DETECTED: ...
	if idx := strings.Index(rest, "%"); idx >= 0 {
		sub := rest[idx:]
		if colon := strings.Index(sub, ":"); colon > 2 && colon < 64 {
			cand := strings.TrimSpace(sub[:colon])
			if !strings.Contains(cand, " ") && strings.Count(cand, "-") >= 2 {
				tag = cand
				message = strings.TrimSpace(sub[colon+1:])
				return
			}
		}
	}
	// 3. RFC5424 格式: "1 TIMESTAMP HOST APP-NAME PROCID MSGID [SD] MSG"
	if strings.HasPrefix(rest, "1 ") {
		parts := strings.SplitN(rest, " ", 7)
		if len(parts) == 7 {
			if parts[3] != "-" {
				tag = parts[3]
			}
			tail := strings.TrimSpace(parts[6])
			if strings.HasPrefix(tail, "- ") {
				message = strings.TrimSpace(tail[2:])
			} else if strings.HasPrefix(tail, "[") {
				if endSD := strings.Index(tail, "] "); endSD > 0 {
					message = strings.TrimSpace(tail[endSD+2:])
				} else {
					message = tail
				}
			} else {
				message = tail
			}
			return
		}
	}
	message = rest
	return
}
