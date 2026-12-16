package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

type assetRepo struct {
	data *Data
}

func NewAssetRepo(d *Data) biz.AssetRepo {
	return &assetRepo{data: d}
}

func (r *assetRepo) toBiz(po *AssetPO, protos []AssetProtocolPO, accs []AssetAccountPO, secretNames map[uint]string, khs []SSHKnownHostPO) *biz.Asset {
	var tags []string
	if po.TagsJSON != "" {
		_ = json.Unmarshal([]byte(po.TagsJSON), &tags)
	}
	out := &biz.Asset{
		ID:          po.ID,
		Name:        po.Name,
		Address:     po.Address,
		Site:        po.Site,
		OSType:      po.OSType,
		Vendor:      po.Vendor,
		Tags:        tags,
		DeviceID:    po.DeviceID,
		AgentID:     po.AgentID,
		Enabled:     po.Enabled,
		Description: po.Description,
		CreatedAt:   po.CreatedAt,
		UpdatedAt:   po.UpdatedAt,
		Protocols:   make([]biz.AssetProtocol, 0, len(protos)),
		Accounts:    make([]biz.AssetAccount, 0, len(accs)),
		KnownHosts:  make([]biz.SSHKnownHost, 0, len(khs)),
	}
	for _, p := range protos {
		out.Protocols = append(out.Protocols, biz.AssetProtocol{
			ID:         p.ID,
			AssetID:    p.AssetID,
			Protocol:   p.Protocol,
			Port:       p.Port,
			ParamsJSON: p.ParamsJSON,
		})
	}
	for _, a := range accs {
		out.Accounts = append(out.Accounts, biz.AssetAccount{
			ID:          a.ID,
			AssetID:     a.AssetID,
			AccountName: a.AccountName,
			Username:    a.Username,
			Mode:        a.Mode,
			SecretID:    a.SecretID,
			SecretName:  secretNames[a.SecretID],
			Privileged:  a.Privileged,
		})
	}
	for _, kh := range khs {
		out.KnownHosts = append(out.KnownHosts, biz.SSHKnownHost{
			ID:          kh.ID,
			AssetID:     kh.AssetID,
			HostPort:    kh.HostPort,
			KeyType:     kh.KeyType,
			PublicKey:   kh.PublicKey,
			Fingerprint: kh.Fingerprint,
			FirstSeenAt: kh.FirstSeenAt,
			LastSeenAt:  kh.LastSeenAt,
		})
	}
	return out
}

func (r *assetRepo) List(ctx context.Context, f biz.AssetFilter) ([]*biz.Asset, error) {
	q := r.data.db.WithContext(ctx).Model(&AssetPO{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR address LIKE ? OR vendor LIKE ? OR description LIKE ?", like, like, like, like)
	}
	if s := strings.TrimSpace(f.Site); s != "" {
		q = q.Where("site = ?", s)
	}
	if osType := strings.TrimSpace(f.OSType); osType != "" {
		q = q.Where("os_type = ?", osType)
	}
	if len(f.AllowedSites) > 0 {
		q = q.Where("site IN ? OR site = ''", f.AllowedSites)
	}
	var pos []AssetPO
	if err := q.Order("id desc").Find(&pos).Error; err != nil {
		return nil, err
	}
	if len(pos) == 0 {
		return []*biz.Asset{}, nil
	}

	ids := make([]uint, 0, len(pos))
	for _, p := range pos {
		ids = append(ids, p.ID)
	}
	var allProtos []AssetProtocolPO
	_ = r.data.db.WithContext(ctx).Where("asset_id IN ?", ids).Order("id asc").Find(&allProtos).Error
	protoMap := make(map[uint][]AssetProtocolPO, len(pos))
	for _, pr := range allProtos {
		protoMap[pr.AssetID] = append(protoMap[pr.AssetID], pr)
	}

	var allAccs []AssetAccountPO
	_ = r.data.db.WithContext(ctx).Where("asset_id IN ?", ids).Order("id asc").Find(&allAccs).Error
	accMap := make(map[uint][]AssetAccountPO, len(pos))
	secIDs := make([]uint, 0)
	for _, ac := range allAccs {
		accMap[ac.AssetID] = append(accMap[ac.AssetID], ac)
		if ac.SecretID > 0 {
			secIDs = append(secIDs, ac.SecretID)
		}
	}
	secNames := r.loadSecretNames(ctx, secIDs)

	var allKH []SSHKnownHostPO
	_ = r.data.db.WithContext(ctx).Where("asset_id IN ?", ids).Order("id asc").Find(&allKH).Error
	khMap := make(map[uint][]SSHKnownHostPO, len(pos))
	for _, kh := range allKH {
		khMap[kh.AssetID] = append(khMap[kh.AssetID], kh)
	}

	filterProto := strings.ToLower(strings.TrimSpace(f.Protocol))
	filterTag := strings.TrimSpace(f.Tag)
	out := make([]*biz.Asset, 0, len(pos))
	for i := range pos {
		a := r.toBiz(&pos[i], protoMap[pos[i].ID], accMap[pos[i].ID], secNames, khMap[pos[i].ID])
		if filterProto != "" {
			matched := false
			for _, pr := range a.Protocols {
				if pr.Protocol == filterProto {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if filterTag != "" {
			matched := false
			for _, t := range a.Tags {
				if strings.EqualFold(t, filterTag) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *assetRepo) loadSecretNames(ctx context.Context, ids []uint) map[uint]string {
	res := make(map[uint]string)
	if len(ids) == 0 {
		return res
	}
	var rows []struct {
		ID   uint
		Name string
	}
	_ = r.data.db.WithContext(ctx).Model(&VaultSecretPO{}).Select("id, name").Where("id IN ?", ids).Scan(&rows).Error
	for _, row := range rows {
		res[row.ID] = row.Name
	}
	return res
}

func (r *assetRepo) Get(ctx context.Context, id uint) (*biz.Asset, error) {
	var po AssetPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrAssetNotFound
	}
	if err != nil {
		return nil, err
	}
	var protos []AssetProtocolPO
	_ = r.data.db.WithContext(ctx).Where("asset_id = ?", id).Order("id asc").Find(&protos).Error
	var accs []AssetAccountPO
	_ = r.data.db.WithContext(ctx).Where("asset_id = ?", id).Order("id asc").Find(&accs).Error
	secIDs := make([]uint, 0, len(accs))
	for _, ac := range accs {
		if ac.SecretID > 0 {
			secIDs = append(secIDs, ac.SecretID)
		}
	}
	var khs []SSHKnownHostPO
	_ = r.data.db.WithContext(ctx).Where("asset_id = ?", id).Order("id asc").Find(&khs).Error
	return r.toBiz(&po, protos, accs, r.loadSecretNames(ctx, secIDs), khs), nil
}

func (r *assetRepo) GetByDeviceID(ctx context.Context, deviceID uint) (*biz.Asset, error) {
	var po AssetPO
	err := r.data.db.WithContext(ctx).Where("device_id = ?", deviceID).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrAssetNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, po.ID)
}

func (r *assetRepo) Save(ctx context.Context, a *biz.Asset) (*biz.Asset, error) {
	tagsRaw, _ := json.Marshal(a.Tags)
	po := &AssetPO{
		ID:          a.ID,
		Name:        a.Name,
		Address:     a.Address,
		Site:        a.Site,
		OSType:      a.OSType,
		Vendor:      a.Vendor,
		TagsJSON:    string(tagsRaw),
		DeviceID:    a.DeviceID,
		AgentID:     a.AgentID,
		Enabled:     a.Enabled,
		Description: a.Description,
		CreatedAt:   a.CreatedAt,
		UpdatedAt:   a.UpdatedAt,
	}

	err := r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(po).Error; err != nil {
			return err
		}
		if err := tx.Where("asset_id = ?", po.ID).Delete(&AssetProtocolPO{}).Error; err != nil {
			return err
		}
		for _, pr := range a.Protocols {
			if err := tx.Create(&AssetProtocolPO{
				AssetID:    po.ID,
				Protocol:   pr.Protocol,
				Port:       pr.Port,
				ParamsJSON: pr.ParamsJSON,
			}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("asset_id = ?", po.ID).Delete(&AssetAccountPO{}).Error; err != nil {
			return err
		}
		for _, ac := range a.Accounts {
			if err := tx.Create(&AssetAccountPO{
				AssetID:     po.ID,
				AccountName: ac.AccountName,
				Username:    ac.Username,
				Mode:        ac.Mode,
				SecretID:    ac.SecretID,
				Privileged:  ac.Privileged,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, po.ID)
}

func (r *assetRepo) Delete(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Delete(&AssetPO{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return biz.ErrAssetNotFound
		}
		_ = tx.Where("asset_id = ?", id).Delete(&AssetProtocolPO{}).Error
		_ = tx.Where("asset_id = ?", id).Delete(&AssetAccountPO{}).Error
		_ = tx.Where("asset_id = ?", id).Delete(&SSHKnownHostPO{}).Error
		return nil
	})
}

func (r *assetRepo) GetKnownHost(ctx context.Context, assetID uint, hostPort, keyType string) (*biz.SSHKnownHost, error) {
	var po SSHKnownHostPO
	err := r.data.db.WithContext(ctx).
		Where("asset_id = ? AND host_port = ? AND key_type = ?", assetID, hostPort, keyType).
		First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &biz.SSHKnownHost{
		ID:          po.ID,
		AssetID:     po.AssetID,
		HostPort:    po.HostPort,
		KeyType:     po.KeyType,
		PublicKey:   po.PublicKey,
		Fingerprint: po.Fingerprint,
		FirstSeenAt: po.FirstSeenAt,
		LastSeenAt:  po.LastSeenAt,
	}, nil
}

func (r *assetRepo) SaveKnownHost(ctx context.Context, kh *biz.SSHKnownHost) error {
	po := &SSHKnownHostPO{
		ID:          kh.ID,
		AssetID:     kh.AssetID,
		HostPort:    kh.HostPort,
		KeyType:     kh.KeyType,
		PublicKey:   kh.PublicKey,
		Fingerprint: kh.Fingerprint,
		FirstSeenAt: kh.FirstSeenAt,
		LastSeenAt:  kh.LastSeenAt,
	}
	return r.data.db.WithContext(ctx).Save(po).Error
}

func (r *assetRepo) DeleteKnownHost(ctx context.Context, assetID, hostID uint) error {
	res := r.data.db.WithContext(ctx).
		Where("asset_id = ? AND id = ?", assetID, hostID).
		Delete(&SSHKnownHostPO{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return biz.ErrAssetNotFound
	}
	return nil
}
