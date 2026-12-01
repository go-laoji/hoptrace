package snmpx

import (
	"context"
	"hash/fnv"
	"math"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var pingRttRe = regexp.MustCompile(`time[=<]([0-9.]+)\s*ms`)

// MeasurePing 测量目标设备管理 IP 的往返延迟(ms)与丢包率(%)。
// 模拟模式下返回确定性低延迟基线;真机模式下优先使用系统非特权 ping 单发/双发探测,受限容器环境自动降级为 TCP 握手测速。
func MeasurePing(ctx context.Context, ip string, simulate bool) (rttMs, lossPct float64) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return 0, 0
	}
	if simulate {
		h := fnv.New32a()
		_, _ = h.Write([]byte(ip))
		jitter := float64(h.Sum32()%180) / 100.0 // 0.00 ~ 1.79ms
		switch {
		case strings.HasPrefix(ip, "10.255.30."): // 上海分支专线
			return math.Round((12.4+jitter)*100) / 100, 0
		case strings.HasPrefix(ip, "10.255.40."): // 深圳分支专线
			return math.Round((26.8+jitter)*100) / 100, 0
		default: // 园区/核心内网
			return math.Round((0.65+jitter)*100) / 100, 0
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()

	var args []string
	if runtime.GOOS == "darwin" {
		args = []string{"-c", "2", "-W", "800", "-q", ip}
	} else {
		args = []string{"-c", "2", "-W", "1", "-q", ip}
	}
	// 尝试调用系统 ping 获取真实 ICMP 指标
	cmd := exec.CommandContext(probeCtx, "ping", append([]string{"-n"}, args...)...)
	if outBytes, err := cmd.CombinedOutput(); len(outBytes) > 0 {
		out := string(outBytes)
		if rtt, loss, ok := parsePingSummary(out); ok {
			return rtt, loss
		}
		_ = err
	}

	// 容器无 ping 二进制或无 ICMP 权限时,降级使用 TCP 22/80/443 连接建立耗时估算 RTT
	for _, port := range []string{"22", "80", "443"} {
		start := time.Now()
		d := net.Dialer{Timeout: 600 * time.Millisecond}
		conn, err := d.DialContext(probeCtx, "tcp", net.JoinHostPort(ip, port))
		elapsed := float64(time.Since(start).Microseconds()) / 1000.0
		if err == nil {
			_ = conn.Close()
			return math.Round(elapsed*100) / 100, 0
		}
		// 若收到 RST (connection refused),说明对端网络栈已回包,同样可精确测出网络层 RTT!
		if strings.Contains(strings.ToLower(err.Error()), "refused") {
			return math.Round(elapsed*100) / 100, 0
		}
	}
	return 0, 100
}

var (
	lossRe     = regexp.MustCompile(`([0-9.]+)%\s*packet loss`)
	rttStatsRe = regexp.MustCompile(`=\s*([0-9.]+)/([0-9.]+)/([0-9.]+)`)
)

func parsePingSummary(out string) (rttMs, lossPct float64, ok bool) {
	if m := lossRe.FindStringSubmatch(out); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			lossPct = v
			ok = true
		}
	}
	if m := rttStatsRe.FindStringSubmatch(out); len(m) >= 3 {
		if avg, err := strconv.ParseFloat(m[2], 64); err == nil {
			rttMs = math.Round(avg*100) / 100
			ok = true
		}
	} else if m := pingRttRe.FindStringSubmatch(out); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			rttMs = math.Round(v*100) / 100
			ok = true
		}
	}
	return rttMs, lossPct, ok
}
