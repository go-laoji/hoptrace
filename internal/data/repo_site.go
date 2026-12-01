package data

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

// SitePO 机房/办公区持久化对象。
type SitePO struct {
	ID          uint       `gorm:"primaryKey"`
	Name        string     `gorm:"size:100;uniqueIndex"`
	Code        string     `gorm:"size:50;index"`
	Type        string     `gorm:"size:30;index"`
	Address     string     `gorm:"size:300"`
	Contact     string     `gorm:"size:120"`
	CIDRs       StringList `gorm:"column:cidrs;type:text"`
	Description string     `gorm:"size:500"`
	AgentID     uint       `gorm:"index"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (SitePO) TableName() string { return "sites" }

func siteToPO(s *biz.Site) *SitePO {
	return &SitePO{
		ID:          s.ID,
		Name:        s.Name,
		Code:        s.Code,
		Type:        s.Type,
		Address:     s.Address,
		Contact:     s.Contact,
		CIDRs:       StringList(s.CIDRs),
		Description: s.Description,
		AgentID:     s.AgentID,
		CreatedAt:   s.CreatedAt,
	}
}

func siteToBiz(p *SitePO) *biz.Site {
	return &biz.Site{
		ID:          p.ID,
		Name:        p.Name,
		Code:        p.Code,
		Type:        p.Type,
		Address:     p.Address,
		Contact:     p.Contact,
		CIDRs:       []string(p.CIDRs),
		Description: p.Description,
		AgentID:     p.AgentID,
		CreatedAt:   p.CreatedAt,
	}
}

type siteRepo struct {
	data *Data
}

func NewSiteRepo(d *Data) biz.SiteRepo {
	return &siteRepo{data: d}
}

func (r *siteRepo) fillStats(ctx context.Context, sites []*biz.Site) {
	if len(sites) == 0 {
		return
	}
	names := make([]string, 0, len(sites))
	for _, s := range sites {
		names = append(names, s.Name)
	}
	var devs []DevicePO
	_ = r.data.db.WithContext(ctx).Select("id, site, status").Where("site IN ?", names).Find(&devs).Error
	devCount := map[string]int{}
	onlineCount := map[string]int{}
	devSite := map[uint]string{}
	devIDs := make([]uint, 0, len(devs))
	for _, d := range devs {
		devCount[d.Site]++
		if d.Status == biz.StatusOnline {
			onlineCount[d.Site]++
		}
		devSite[d.ID] = d.Site
		devIDs = append(devIDs, d.ID)
	}

	epCount := map[string]int{}
	// 1) 显式指定了 site 的终端按 SQL GROUP BY 聚合,避免全表扫描
	var explicitRows []struct {
		Site string
		Cnt  int
	}
	_ = r.data.db.WithContext(ctx).Model(&EndpointPO{}).
		Select("site, count(*) as cnt").
		Where("site IN ?", names).
		Group("site").Scan(&explicitRows).Error
	for _, row := range explicitRows {
		epCount[row.Site] += row.Cnt
	}
	// 2) 未显式指定 site 的终端按其接入设备归属站点聚合
	if len(devIDs) > 0 {
		var inheritedRows []struct {
			DeviceID uint
			Cnt      int
		}
		_ = r.data.db.WithContext(ctx).Model(&EndpointPO{}).
			Select("device_id, count(*) as cnt").
			Where("(site = '' OR site IS NULL) AND device_id IN ?", devIDs).
			Group("device_id").Scan(&inheritedRows).Error
		for _, row := range inheritedRows {
			if sn, ok := devSite[row.DeviceID]; ok {
				epCount[sn] += row.Cnt
			}
		}
	}

	for _, s := range sites {
		s.DeviceCount = devCount[s.Name]
		s.OnlineDeviceCount = onlineCount[s.Name]
		s.EndpointCount = epCount[s.Name]
	}
	if r.data.db.Migrator().HasTable("agents") {
		var agRows []struct {
			ID   uint
			Name string
		}
		_ = r.data.db.WithContext(ctx).Table("agents").Select("id, name").Scan(&agRows).Error
		agMap := make(map[uint]string, len(agRows))
		for _, a := range agRows {
			agMap[a.ID] = a.Name
		}
		for _, s := range sites {
			if s.AgentID > 0 {
				s.AgentName = agMap[s.AgentID]
			}
		}
	}
}

func (r *siteRepo) List(ctx context.Context, f biz.SiteFilter) ([]*biz.Site, error) {
	q := r.data.db.WithContext(ctx).Model(&SitePO{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR code LIKE ? OR address LIKE ? OR contact LIKE ? OR description LIKE ?", like, like, like, like, like)
	}
	if t := strings.TrimSpace(f.Type); t != "" {
		q = q.Where("type = ?", t)
	}
	var pos []SitePO
	if err := q.Order("id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Site, 0, len(pos))
	for i := range pos {
		out = append(out, siteToBiz(&pos[i]))
	}
	r.fillStats(ctx, out)
	return out, nil
}

func (r *siteRepo) Get(ctx context.Context, id uint) (*biz.Site, error) {
	var po SitePO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrSiteNotFound
	}
	if err != nil {
		return nil, err
	}
	s := siteToBiz(&po)
	r.fillStats(ctx, []*biz.Site{s})
	return s, nil
}

func (r *siteRepo) FindByName(ctx context.Context, name string) (*biz.Site, error) {
	var po SitePO
	err := r.data.db.WithContext(ctx).Where("name = ?", name).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return siteToBiz(&po), nil
}

func parseSitePrefixes(cidrs []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, raw := range cidrs {
		p, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err == nil {
			out = append(out, p)
		}
	}
	return out
}

func ipMatchesPrefixes(ipStr string, prefixes []netip.Prefix) bool {
	if len(prefixes) == 0 {
		return false
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false
	}
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// autoAssignByCIDRs 按站点关联网段自动将匹配的网络设备与终端划入该站点。
func autoAssignByCIDRs(tx *gorm.DB, siteName string, cidrs []string) error {
	prefixes := parseSitePrefixes(cidrs)
	if siteName == "" || len(prefixes) == 0 {
		return nil
	}

	var devs []DevicePO
	if err := tx.Select("id, mgmt_ip, ips, site").Find(&devs).Error; err != nil {
		return err
	}
	matchedDevIDs := make([]uint, 0)
	for _, d := range devs {
		if d.Site == siteName {
			continue
		}
		matched := ipMatchesPrefixes(d.MgmtIP, prefixes)
		if !matched {
			for _, ip := range d.IPs {
				if ipMatchesPrefixes(ip, prefixes) {
					matched = true
					break
				}
			}
		}
		if matched {
			matchedDevIDs = append(matchedDevIDs, d.ID)
		}
	}
	if len(matchedDevIDs) > 0 {
		if err := tx.Model(&DevicePO{}).Where("id IN ?", matchedDevIDs).Update("site", siteName).Error; err != nil {
			return err
		}
	}

	var eps []EndpointPO
	if err := tx.Select("id, ip, ips, site").Find(&eps).Error; err != nil {
		return err
	}
	matchedEpIDs := make([]uint, 0)
	for _, e := range eps {
		if e.Site == siteName {
			continue
		}
		matched := ipMatchesPrefixes(e.IP, prefixes)
		if !matched {
			for _, ip := range e.IPs {
				if ipMatchesPrefixes(ip, prefixes) {
					matched = true
					break
				}
			}
		}
		if matched {
			matchedEpIDs = append(matchedEpIDs, e.ID)
		}
	}
	if len(matchedEpIDs) > 0 {
		if err := tx.Model(&EndpointPO{}).Where("id IN ?", matchedEpIDs).Update("site", siteName).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *siteRepo) Create(ctx context.Context, s *biz.Site) (*biz.Site, error) {
	po := siteToPO(s)
	err := r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(po).Error; err != nil {
			return err
		}
		return autoAssignByCIDRs(tx, po.Name, s.CIDRs)
	})
	if err != nil {
		return nil, err
	}
	out := siteToBiz(po)
	r.fillStats(ctx, []*biz.Site{out})
	return out, nil
}

func (r *siteRepo) Update(ctx context.Context, s *biz.Site, oldName string) (*biz.Site, error) {
	err := r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&SitePO{}).Where("id = ?", s.ID).Updates(map[string]any{
			"name":        s.Name,
			"code":        s.Code,
			"type":        s.Type,
			"address":     s.Address,
			"contact":     s.Contact,
			"cidrs":       StringList(s.CIDRs),
			"description": s.Description,
		}).Error; err != nil {
			return err
		}
		// 若站点改名，同步更新已归属设备与终端的 site 字段
		if oldName != "" && oldName != s.Name {
			if err := tx.Model(&DevicePO{}).Where("site = ?", oldName).Update("site", s.Name).Error; err != nil {
				return err
			}
			if err := tx.Model(&EndpointPO{}).Where("site = ?", oldName).Update("site", s.Name).Error; err != nil {
				return err
			}
		}
		// 若设置了关联网段，自动将匹配的设备与终端划入此区域
		return autoAssignByCIDRs(tx, s.Name, s.CIDRs)
	})
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, s.ID)
}

func (r *siteRepo) Delete(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var po SitePO
		if err := tx.First(&po, id).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return biz.ErrSiteNotFound
			}
			return err
		}
		if po.Name != "" {
			_ = tx.Model(&DevicePO{}).Where("site = ?", po.Name).Update("site", "").Error
			_ = tx.Model(&EndpointPO{}).Where("site = ?", po.Name).Update("site", "").Error
			_ = tx.Model(&WirelessAPPO{}).Where("site = ?", po.Name).Update("site", "").Error
			_ = tx.Where("site = ?", po.Name).Delete(&SiteLayoutPO{}).Error
		}
		return tx.Delete(&SitePO{}, id).Error
	})
}

func (r *siteRepo) AssignDevices(ctx context.Context, siteName string, deviceIDs []uint) error {
	if len(deviceIDs) == 0 {
		return nil
	}
	return r.data.db.WithContext(ctx).Model(&DevicePO{}).Where("id IN ?", deviceIDs).Update("site", siteName).Error
}
