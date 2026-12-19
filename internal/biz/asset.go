package biz

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	ProtocolSSH    = "ssh"
	ProtocolTelnet = "telnet"
	ProtocolSFTP   = "sftp"
	ProtocolRDP    = "rdp" // 预留
	ProtocolVNC    = "vnc" // 预留

	AccountModeManaged = "managed"
	AccountModeManual  = "manual"
)

// Asset 堡垒机受管资产 DO。
type Asset struct {
	ID          uint
	Name        string
	Address     string
	Site        string
	OSType      string
	Vendor      string
	Tags        []string
	DeviceID    uint
	AgentID     uint
	Enabled     bool
	Description string
	Protocols   []AssetProtocol
	Accounts    []AssetAccount
	KnownHosts  []SSHKnownHost
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type AssetProtocol struct {
	ID         uint
	AssetID    uint
	Protocol   string // ssh / telnet / sftp / rdp / vnc
	Port       int
	ParamsJSON string
}

type AssetAccount struct {
	ID          uint
	AssetID     uint
	AccountName string
	Username    string
	Mode        string // managed / manual
	SecretID    uint
	SecretName  string
	Privileged  bool
}

type SSHKnownHost struct {
	ID          uint
	AssetID     uint
	HostPort    string
	KeyType     string
	PublicKey   string
	Fingerprint string
	FirstSeenAt time.Time
	LastSeenAt  time.Time
}

type AssetFilter struct {
	Keyword      string
	Site         string
	OSType       string
	Protocol     string
	Tag          string
	AllowedSites []string
}

type AssetRepo interface {
	List(ctx context.Context, f AssetFilter) ([]*Asset, error)
	Get(ctx context.Context, id uint) (*Asset, error)
	GetByDeviceID(ctx context.Context, deviceID uint) (*Asset, error)
	Save(ctx context.Context, a *Asset) (*Asset, error)
	Delete(ctx context.Context, id uint) error
	GetKnownHost(ctx context.Context, assetID uint, hostPort, keyType string) (*SSHKnownHost, error)
	SaveKnownHost(ctx context.Context, kh *SSHKnownHost) error
	DeleteKnownHost(ctx context.Context, assetID, hostID uint) error
}

type AssetUsecase struct {
	repo    AssetRepo
	devices DeviceRepo
	vault   VaultRepo
	audit   AuditRepo
}

func NewAssetUsecase(repo AssetRepo, devices DeviceRepo, vault VaultRepo, audit AuditRepo) *AssetUsecase {
	return &AssetUsecase{repo: repo, devices: devices, vault: vault, audit: audit}
}

func DefaultPortForProtocol(proto string) int {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case ProtocolSSH, ProtocolSFTP:
		return 22
	case ProtocolTelnet:
		return 23
	case ProtocolRDP:
		return 3389
	case ProtocolVNC:
		return 5900
	default:
		return 22
	}
}

func checkAssetSiteAccess(ctx context.Context, site string) error {
	if strings.TrimSpace(site) == "" {
		return nil
	}
	return CheckSiteAccess(ctx, site)
}

func (uc *AssetUsecase) List(ctx context.Context, f AssetFilter) ([]*Asset, error) {
	if allowed, restricted := AllowedSitesFromContext(ctx); restricted {
		f.AllowedSites = allowed
	}
	return uc.repo.List(ctx, f)
}

func (uc *AssetUsecase) Get(ctx context.Context, id uint) (*Asset, error) {
	if id == 0 {
		return nil, ErrAssetInvalid
	}
	a, err := uc.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkAssetSiteAccess(ctx, a.Site); err != nil {
		return nil, err
	}
	return a, nil
}

func (uc *AssetUsecase) Save(ctx context.Context, a *Asset) (*Asset, error) {
	a.Name = strings.TrimSpace(a.Name)
	a.Address = strings.TrimSpace(a.Address)
	a.Site = strings.TrimSpace(a.Site)
	a.OSType = strings.ToLower(strings.TrimSpace(a.OSType))
	a.Vendor = strings.TrimSpace(a.Vendor)
	a.Description = strings.TrimSpace(a.Description)
	if a.Name == "" || a.Address == "" {
		return nil, ErrAssetInvalid
	}
	if a.OSType == "" {
		a.OSType = "linux"
	}

	// 规范化协议列表，若为空则默认挂载 SSH:22
	if len(a.Protocols) == 0 {
		a.Protocols = []AssetProtocol{{Protocol: ProtocolSSH, Port: 22}}
	} else {
		seen := make(map[string]bool)
		cleaned := make([]AssetProtocol, 0, len(a.Protocols))
		for _, p := range a.Protocols {
			proto := strings.ToLower(strings.TrimSpace(p.Protocol))
			switch proto {
			case ProtocolSSH, ProtocolTelnet, ProtocolSFTP, ProtocolRDP, ProtocolVNC:
			default:
				return nil, ErrAssetInvalid
			}
			port := p.Port
			if port <= 0 || port > 65535 {
				port = DefaultPortForProtocol(proto)
			}
			key := fmt.Sprintf("%s:%d", proto, port)
			if seen[key] {
				continue
			}
			seen[key] = true
			cleaned = append(cleaned, AssetProtocol{
				ID:         p.ID,
				Protocol:   proto,
				Port:       port,
				ParamsJSON: strings.TrimSpace(p.ParamsJSON),
			})
		}
		a.Protocols = cleaned
	}

	// 规范化账号列表并校验托管凭据存在性
	cleanedAccs := make([]AssetAccount, 0, len(a.Accounts))
	for _, acc := range a.Accounts {
		acc.AccountName = strings.TrimSpace(acc.AccountName)
		acc.Username = strings.TrimSpace(acc.Username)
		acc.Mode = strings.ToLower(strings.TrimSpace(acc.Mode))
		if acc.Mode == "" {
			if acc.SecretID > 0 {
				acc.Mode = AccountModeManaged
			} else {
				acc.Mode = AccountModeManual
			}
		}
		if acc.Mode != AccountModeManaged && acc.Mode != AccountModeManual {
			return nil, ErrAssetInvalid
		}
		if acc.Mode == AccountModeManaged {
			if acc.SecretID == 0 {
				return nil, ErrAssetInvalid
			}
			if uc.vault != nil {
				sec, err := uc.vault.Get(ctx, acc.SecretID)
				if err != nil {
					return nil, err
				}
				if acc.Username == "" {
					acc.Username = sec.Username
				}
				if acc.AccountName == "" {
					acc.AccountName = sec.Name
				}
			}
		}
		if acc.AccountName == "" {
			acc.AccountName = acc.Username
		}
		if acc.AccountName == "" {
			acc.AccountName = "default"
		}
		cleanedAccs = append(cleanedAccs, acc)
	}
	a.Accounts = cleanedAccs

	// 清洗 tags
	tagSeen := make(map[string]bool)
	tags := make([]string, 0, len(a.Tags))
	for _, t := range a.Tags {
		t = strings.TrimSpace(t)
		if t == "" || tagSeen[t] {
			continue
		}
		tagSeen[t] = true
		tags = append(tags, t)
	}
	a.Tags = tags

	now := time.Now()
	if a.ID > 0 {
		old, err := uc.repo.Get(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		if err := checkAssetSiteAccess(ctx, old.Site); err != nil {
			return nil, err
		}
		if err := checkAssetSiteAccess(ctx, a.Site); err != nil {
			return nil, err
		}
		a.CreatedAt = old.CreatedAt
		a.UpdatedAt = now
	} else {
		if err := checkAssetSiteAccess(ctx, a.Site); err != nil {
			return nil, err
		}
		a.CreatedAt = now
		a.UpdatedAt = now
	}

	saved, err := uc.repo.Save(ctx, a)
	if err != nil {
		return nil, err
	}
	action := "asset.create"
	if a.ID > 0 {
		action = "asset.update"
	}
	RecordAudit(ctx, uc.audit, action, "asset", fmt.Sprintf("%d", saved.ID), "ok",
		fmt.Sprintf("name=%s address=%s", saved.Name, saved.Address))
	return saved, nil
}

func (uc *AssetUsecase) Delete(ctx context.Context, id uint) error {
	if id == 0 {
		return ErrAssetInvalid
	}
	a, err := uc.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := checkAssetSiteAccess(ctx, a.Site); err != nil {
		return err
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return err
	}
	RecordAudit(ctx, uc.audit, "asset.delete", "asset", fmt.Sprintf("%d", id), "ok", "")
	return nil
}

// SyncFromDevices 将现有网络设备表中的已纳管设备幂等导入为堡垒机资产。
func (uc *AssetUsecase) SyncFromDevices(ctx context.Context) (created, skipped int, err error) {
	if uc.devices == nil {
		return 0, 0, nil
	}
	devs, err := uc.devices.ListAll(ctx)
	if err != nil {
		return 0, 0, err
	}
	var allowedSiteSet map[string]bool
	if c, ok := ClaimsFromContext(ctx); ok && len(c.AllowedSites) > 0 && c.Role != UserRoleAdmin {
		allowedSiteSet = make(map[string]bool, len(c.AllowedSites))
		for _, s := range c.AllowedSites {
			allowedSiteSet[s] = true
		}
	}
	for _, d := range devs {
		if len(allowedSiteSet) > 0 && !allowedSiteSet[d.Site] {
			continue
		}
		if !d.Managed || strings.TrimSpace(d.MgmtIP) == "" {
			skipped++
			continue
		}
		if existing, err := uc.repo.GetByDeviceID(ctx, d.ID); err == nil && existing != nil {
			skipped++
			continue
		}
		osType := strings.ToLower(strings.TrimSpace(d.Family))
		if osType == "" || osType == FamilyUnknown {
			osType = "network"
		}
		tags := []string{"network-device"}
		if d.Role != "" {
			tags = append(tags, d.Role)
		}
		a := &Asset{
			Name:        d.Name,
			Address:     d.MgmtIP,
			Site:        d.Site,
			OSType:      osType,
			Vendor:      d.Vendor,
			Tags:        tags,
			DeviceID:    d.ID,
			AgentID:     d.AgentID,
			Enabled:     true,
			Description: fmt.Sprintf("Synced from device #%d (%s)", d.ID, d.Model),
			Protocols: []AssetProtocol{
				{Protocol: ProtocolSSH, Port: 22},
				{Protocol: ProtocolTelnet, Port: 23},
			},
		}
		if _, err := uc.Save(ctx, a); err != nil {
			skipped++
			continue
		}
		created++
	}
	RecordAudit(ctx, uc.audit, "asset.sync_devices", "asset", "", "ok",
		fmt.Sprintf("created=%d skipped=%d", created, skipped))
	return created, skipped, nil
}

// ImportCSV 批量导入 CSV 资产(支持表头: name,address,site,os_type,protocol,port,tags)。
func (uc *AssetUsecase) ImportCSV(ctx context.Context, raw string) (created, skipped int, errs []string) {
	r := csv.NewReader(strings.NewReader(raw))
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	lineNo := 0
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		lineNo++
		if err != nil {
			errs = append(errs, fmt.Sprintf("line %d: %v", lineNo, err))
			skipped++
			continue
		}
		if len(rec) < 2 {
			skipped++
			continue
		}
		// 跳过表头
		if lineNo == 1 && strings.EqualFold(strings.TrimSpace(rec[0]), "name") {
			continue
		}
		col := func(i int) string {
			if i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		name := col(0)
		addr := col(1)
		site := col(2)
		osType := col(3)
		proto := strings.ToLower(col(4))
		if proto == "" {
			proto = ProtocolSSH
		}
		port := DefaultPortForProtocol(proto)
		if pStr := col(5); pStr != "" {
			if v, err := strconv.Atoi(pStr); err == nil && v > 0 && v <= 65535 {
				port = v
			}
		}
		var tags []string
		if rawTags := col(6); rawTags != "" {
			for _, t := range strings.Split(rawTags, ";") {
				if t = strings.TrimSpace(t); t != "" {
					tags = append(tags, t)
				}
			}
		}
		_, err = uc.Save(ctx, &Asset{
			Name:      name,
			Address:   addr,
			Site:      site,
			OSType:    osType,
			Tags:      tags,
			Enabled:   true,
			Protocols: []AssetProtocol{{Protocol: proto, Port: port}},
		})
		if err != nil {
			errs = append(errs, fmt.Sprintf("line %d (%s): %v", lineNo, name, err))
			skipped++
			continue
		}
		created++
	}
	return created, skipped, errs
}

type ConnectivityResult struct {
	OK        bool
	Address   string
	Port      int
	LatencyMs int64
	Message   string
}

// TestConnectivity 对资产目标端口执行 TCP 拨号探测。
func (uc *AssetUsecase) TestConnectivity(ctx context.Context, id uint, protocol string) (*ConnectivityResult, error) {
	a, err := uc.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkAssetSiteAccess(ctx, a.Site); err != nil {
		return nil, err
	}
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	port := 0
	for _, p := range a.Protocols {
		if protocol == "" || p.Protocol == protocol {
			port = p.Port
			break
		}
	}
	if port == 0 {
		if protocol == "" {
			port = 22
		} else {
			port = DefaultPortForProtocol(protocol)
		}
	}
	target := net.JoinHostPort(a.Address, strconv.Itoa(port))
	start := time.Now()
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", target)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return &ConnectivityResult{
			OK:        false,
			Address:   a.Address,
			Port:      port,
			LatencyMs: latency,
			Message:   err.Error(),
		}, nil
	}
	_ = conn.Close()
	return &ConnectivityResult{
		OK:        true,
		Address:   a.Address,
		Port:      port,
		LatencyMs: latency,
		Message:   "TCP connection succeeded",
	}, nil
}

// VerifyOrTrustHostKey 实现 SSH 主机密钥 TOFU(首次信任并落库，后续变更则告警拒绝)。
func (uc *AssetUsecase) VerifyOrTrustHostKey(ctx context.Context, assetID uint, hostPort, keyType, pubKey, fingerprint string) error {
	existing, err := uc.repo.GetKnownHost(ctx, assetID, hostPort, keyType)
	if err != nil {
		return err
	}
	now := time.Now()
	if existing == nil {
		return uc.repo.SaveKnownHost(ctx, &SSHKnownHost{
			AssetID:     assetID,
			HostPort:    hostPort,
			KeyType:     keyType,
			PublicKey:   pubKey,
			Fingerprint: fingerprint,
			FirstSeenAt: now,
			LastSeenAt:  now,
		})
	}
	if existing.Fingerprint != fingerprint || existing.PublicKey != pubKey {
		RecordAudit(ctx, uc.audit, "ssh.host_key_mismatch", "asset", fmt.Sprintf("%d", assetID), "failed",
			fmt.Sprintf("host=%s expected=%s got=%s", hostPort, existing.Fingerprint, fingerprint))
		return ErrHostKeyMismatch
	}
	existing.LastSeenAt = now
	return uc.repo.SaveKnownHost(ctx, existing)
}

func (uc *AssetUsecase) ResetKnownHost(ctx context.Context, assetID, hostID uint) error {
	if assetID == 0 || hostID == 0 {
		return ErrAssetInvalid
	}
	a, err := uc.repo.Get(ctx, assetID)
	if err != nil {
		return err
	}
	if err := checkAssetSiteAccess(ctx, a.Site); err != nil {
		return err
	}
	if err := uc.repo.DeleteKnownHost(ctx, assetID, hostID); err != nil {
		return err
	}
	RecordAudit(ctx, uc.audit, "ssh.host_key_reset", "asset", fmt.Sprintf("%d", assetID), "ok",
		fmt.Sprintf("known_host_id=%d", hostID))
	return nil
}
