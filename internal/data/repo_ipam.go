package data

import (
	"context"
	"strings"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

// ---------- IPAM PO ----------

type ManagedSubnetPO struct {
	ID          uint      `gorm:"primaryKey"`
	CIDR        string    `gorm:"column:cidr;size:64;uniqueIndex"`
	Name        string    `gorm:"size:128"`
	VLAN        int       `gorm:"column:vlan"`
	Site        string    `gorm:"size:100;index"`
	Gateway     string    `gorm:"size:64"`
	DhcpStart   string    `gorm:"size:64"`
	DhcpEnd     string    `gorm:"size:64"`
	Description string    `gorm:"size:500"`
	CreatedAt   time.Time
}

func (ManagedSubnetPO) TableName() string { return "ipam_subnets" }

type IPReservationPO struct {
	ID        uint      `gorm:"primaryKey"`
	CIDR      string    `gorm:"column:cidr;size:64;index"`
	IP        string    `gorm:"column:ip;size:64;uniqueIndex"`
	Kind      string    `gorm:"size:32"`
	Hostname  string    `gorm:"size:128"`
	MAC       string    `gorm:"column:mac;size:20"`
	Owner     string    `gorm:"size:100"`
	Remark    string    `gorm:"size:500"`
	CreatedAt time.Time
}

func (IPReservationPO) TableName() string { return "ipam_reservations" }

type IPBindingPO struct {
	ID         uint      `gorm:"primaryKey"`
	IP         string    `gorm:"column:ip;size:64;index"`
	MAC        string    `gorm:"column:mac;size:20;index"`
	DeviceID   uint      `gorm:"index"`
	IfIndex    int
	IfName     string    `gorm:"size:100"`
	Site       string    `gorm:"size:100;index"`
	Owner      string    `gorm:"size:100"`
	Remark     string    `gorm:"size:500"`
	AutoBlock  bool
	CreatedAt  time.Time
}

func (IPBindingPO) TableName() string { return "ipam_bindings" }

type IPHistoryPO struct {
	ID           uint      `gorm:"primaryKey"`
	IP           string    `gorm:"column:ip;size:64;index"`
	MAC          string    `gorm:"column:mac;size:20;index"`
	EndpointName string    `gorm:"size:200"`
	DeviceID     uint
	DeviceName   string    `gorm:"size:200"`
	IfName       string    `gorm:"size:100"`
	FirstSeen    time.Time
	LastSeen     time.Time `gorm:"index"`
}

func (IPHistoryPO) TableName() string { return "ipam_ip_history" }

type ipamRepo struct {
	data *Data
}

func NewIpamRepo(d *Data) biz.IpamRepo {
	return &ipamRepo{data: d}
}

func subnetToBiz(p *ManagedSubnetPO) *biz.ManagedSubnet {
	return &biz.ManagedSubnet{
		ID: p.ID, CIDR: p.CIDR, Name: p.Name, VLAN: p.VLAN, Site: p.Site,
		Gateway: p.Gateway, DhcpStart: p.DhcpStart, DhcpEnd: p.DhcpEnd,
		Description: p.Description, CreatedAt: p.CreatedAt,
	}
}

func (r *ipamRepo) ListSubnets(ctx context.Context) ([]*biz.ManagedSubnet, error) {
	var pos []ManagedSubnetPO
	if err := r.data.db.WithContext(ctx).Order("cidr asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.ManagedSubnet, 0, len(pos))
	for i := range pos {
		out = append(out, subnetToBiz(&pos[i]))
	}
	return out, nil
}

func (r *ipamRepo) GetSubnetByCIDR(ctx context.Context, cidr string) (*biz.ManagedSubnet, error) {
	var po ManagedSubnetPO
	if err := r.data.db.WithContext(ctx).Where("cidr = ?", cidr).First(&po).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return subnetToBiz(&po), nil
}

func (r *ipamRepo) SaveSubnet(ctx context.Context, s *biz.ManagedSubnet) (*biz.ManagedSubnet, error) {
	if s.ID > 0 {
		var po ManagedSubnetPO
		if err := r.data.db.WithContext(ctx).First(&po, s.ID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil, biz.ErrSubnetNotFound
			}
			return nil, err
		}
		po.CIDR = s.CIDR
		po.Name = s.Name
		po.VLAN = s.VLAN
		po.Site = s.Site
		po.Gateway = s.Gateway
		po.DhcpStart = s.DhcpStart
		po.DhcpEnd = s.DhcpEnd
		po.Description = s.Description
		if err := r.data.db.WithContext(ctx).Save(&po).Error; err != nil {
			return nil, err
		}
		return subnetToBiz(&po), nil
	}
	// 同 CIDR 存在时转为更新
	var existing ManagedSubnetPO
	if err := r.data.db.WithContext(ctx).Where("cidr = ?", s.CIDR).First(&existing).Error; err == nil {
		existing.Name = s.Name
		existing.VLAN = s.VLAN
		existing.Site = s.Site
		existing.Gateway = s.Gateway
		existing.DhcpStart = s.DhcpStart
		existing.DhcpEnd = s.DhcpEnd
		existing.Description = s.Description
		if err := r.data.db.WithContext(ctx).Save(&existing).Error; err != nil {
			return nil, err
		}
		return subnetToBiz(&existing), nil
	}
	po := &ManagedSubnetPO{
		CIDR: s.CIDR, Name: s.Name, VLAN: s.VLAN, Site: s.Site,
		Gateway: s.Gateway, DhcpStart: s.DhcpStart, DhcpEnd: s.DhcpEnd,
		Description: s.Description, CreatedAt: time.Now(),
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return subnetToBiz(po), nil
}

func (r *ipamRepo) DeleteSubnet(ctx context.Context, id uint) error {
	res := r.data.db.WithContext(ctx).Delete(&ManagedSubnetPO{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return biz.ErrSubnetNotFound
	}
	return nil
}

func reservationToBiz(p *IPReservationPO) *biz.IPReservation {
	return &biz.IPReservation{
		ID: p.ID, CIDR: p.CIDR, IP: p.IP, Kind: p.Kind, Hostname: p.Hostname,
		MAC: p.MAC, Owner: p.Owner, Remark: p.Remark, CreatedAt: p.CreatedAt,
	}
}

func (r *ipamRepo) ListReservations(ctx context.Context, cidr string) ([]*biz.IPReservation, error) {
	q := r.data.db.WithContext(ctx).Model(&IPReservationPO{})
	if cidr != "" {
		q = q.Where("cidr = ?", cidr)
	}
	var pos []IPReservationPO
	if err := q.Order("ip asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.IPReservation, 0, len(pos))
	for i := range pos {
		out = append(out, reservationToBiz(&pos[i]))
	}
	return out, nil
}

func (r *ipamRepo) SaveReservation(ctx context.Context, res *biz.IPReservation) (*biz.IPReservation, error) {
	if res.ID > 0 {
		var po IPReservationPO
		if err := r.data.db.WithContext(ctx).First(&po, res.ID).Error; err != nil {
			return nil, err
		}
		po.CIDR, po.IP, po.Kind = res.CIDR, res.IP, res.Kind
		po.Hostname, po.MAC, po.Owner, po.Remark = res.Hostname, res.MAC, res.Owner, res.Remark
		if err := r.data.db.WithContext(ctx).Save(&po).Error; err != nil {
			return nil, err
		}
		return reservationToBiz(&po), nil
	}
	var existing IPReservationPO
	if err := r.data.db.WithContext(ctx).Where("ip = ?", res.IP).First(&existing).Error; err == nil {
		existing.CIDR, existing.Kind = res.CIDR, res.Kind
		existing.Hostname, existing.MAC, existing.Owner, existing.Remark = res.Hostname, res.MAC, res.Owner, res.Remark
		if err := r.data.db.WithContext(ctx).Save(&existing).Error; err != nil {
			return nil, err
		}
		return reservationToBiz(&existing), nil
	}
	po := &IPReservationPO{
		CIDR: res.CIDR, IP: res.IP, Kind: res.Kind, Hostname: res.Hostname,
		MAC: res.MAC, Owner: res.Owner, Remark: res.Remark, CreatedAt: time.Now(),
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return reservationToBiz(po), nil
}

func (r *ipamRepo) DeleteReservation(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Delete(&IPReservationPO{}, id).Error
}

func bindingToBiz(p *IPBindingPO) *biz.IPBinding {
	return &biz.IPBinding{
		ID: p.ID, IP: p.IP, MAC: p.MAC, DeviceID: p.DeviceID, IfIndex: p.IfIndex,
		IfName: p.IfName, Site: p.Site, Owner: p.Owner, Remark: p.Remark,
		AutoBlock: p.AutoBlock, CreatedAt: p.CreatedAt,
	}
}

func (r *ipamRepo) ListBindings(ctx context.Context, site, keyword string) ([]*biz.IPBinding, error) {
	q := r.data.db.WithContext(ctx).Model(&IPBindingPO{})
	if site != "" {
		q = q.Where("site = ?", site)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("ip LIKE ? OR mac LIKE ? OR owner LIKE ? OR remark LIKE ?", like, like, like, like)
	}
	var pos []IPBindingPO
	if err := q.Order("id desc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.IPBinding, 0, len(pos))
	for i := range pos {
		out = append(out, bindingToBiz(&pos[i]))
	}
	return out, nil
}

func (r *ipamRepo) SaveBinding(ctx context.Context, b *biz.IPBinding) (*biz.IPBinding, error) {
	if b.ID > 0 {
		var po IPBindingPO
		if err := r.data.db.WithContext(ctx).First(&po, b.ID).Error; err != nil {
			return nil, err
		}
		po.IP, po.MAC, po.DeviceID, po.IfIndex, po.IfName = b.IP, b.MAC, b.DeviceID, b.IfIndex, b.IfName
		po.Site, po.Owner, po.Remark, po.AutoBlock = b.Site, b.Owner, b.Remark, b.AutoBlock
		if err := r.data.db.WithContext(ctx).Save(&po).Error; err != nil {
			return nil, err
		}
		return bindingToBiz(&po), nil
	}
	po := &IPBindingPO{
		IP: b.IP, MAC: b.MAC, DeviceID: b.DeviceID, IfIndex: b.IfIndex, IfName: b.IfName,
		Site: b.Site, Owner: b.Owner, Remark: b.Remark, AutoBlock: b.AutoBlock, CreatedAt: time.Now(),
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return bindingToBiz(po), nil
}

func (r *ipamRepo) DeleteBinding(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Delete(&IPBindingPO{}, id).Error
}

func (r *ipamRepo) ListHistory(ctx context.Context, ip string) ([]*biz.IPHistoryEntry, error) {
	var pos []IPHistoryPO
	if err := r.data.db.WithContext(ctx).Where("ip = ?", ip).Order("last_seen desc").Limit(100).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.IPHistoryEntry, 0, len(pos))
	for i := range pos {
		p := &pos[i]
		out = append(out, &biz.IPHistoryEntry{
			ID: p.ID, IP: p.IP, MAC: p.MAC, EndpointName: p.EndpointName,
			DeviceID: p.DeviceID, DeviceName: p.DeviceName, IfName: p.IfName,
			FirstSeen: p.FirstSeen, LastSeen: p.LastSeen,
		})
	}
	return out, nil
}

func (r *ipamRepo) RecordHistory(ctx context.Context, entries []*biz.IPHistoryEntry) error {
	if len(entries) == 0 {
		return nil
	}
	now := time.Now()
	for _, e := range entries {
		if e.IP == "" || e.MAC == "" {
			continue
		}
		var po IPHistoryPO
		err := r.data.db.WithContext(ctx).Where("ip = ? AND mac = ?", e.IP, e.MAC).First(&po).Error
		if err == nil {
			po.LastSeen = now
			if e.EndpointName != "" {
				po.EndpointName = e.EndpointName
			}
			if e.DeviceID > 0 {
				po.DeviceID = e.DeviceID
				po.DeviceName = e.DeviceName
				po.IfName = e.IfName
			}
			_ = r.data.db.WithContext(ctx).Save(&po).Error
		} else if err == gorm.ErrRecordNotFound {
			_ = r.data.db.WithContext(ctx).Create(&IPHistoryPO{
				IP: e.IP, MAC: e.MAC, EndpointName: e.EndpointName,
				DeviceID: e.DeviceID, DeviceName: e.DeviceName, IfName: e.IfName,
				FirstSeen: now, LastSeen: now,
			}).Error
		}
	}
	return nil
}
