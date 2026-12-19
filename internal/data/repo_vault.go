package data

import (
	"context"
	"errors"
	"strings"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

type vaultRepo struct {
	data *Data
}

func NewVaultRepo(d *Data) biz.VaultRepo {
	return &vaultRepo{data: d}
}

func (r *vaultRepo) toBiz(p *VaultSecretPO, boundCount int64) (*biz.VaultSecret, error) {
	secVal, err := r.data.envelope.Open(p.Ciphertext, p.DEKWrapped)
	if err != nil {
		return nil, err
	}
	passVal, err := r.data.envelope.Open(p.PassCiphertext, p.PassDEKWrapped)
	if err != nil {
		return nil, err
	}
	return &biz.VaultSecret{
		ID:            p.ID,
		Name:          p.Name,
		Type:          p.Type,
		Username:      p.Username,
		SecretValue:   secVal,
		Passphrase:    passVal,
		HasSecret:     p.Ciphertext != "",
		HasPassphrase: p.PassCiphertext != "",
		Description:   p.Description,
		KeyVersion:    p.KeyVersion,
		SourceCredID:  p.SourceCredID,
		BoundAccounts: boundCount,
		CreatedBy:     p.CreatedBy,
		RotatedAt:     p.RotatedAt,
		CreatedAt:     p.CreatedAt,
		UpdatedAt:     p.UpdatedAt,
	}, nil
}

func (r *vaultRepo) toPO(s *biz.VaultSecret) (*VaultSecretPO, error) {
	ct, dek, kv, err := r.data.envelope.Seal(s.SecretValue)
	if err != nil {
		return nil, err
	}
	pct, pdek, _, err := r.data.envelope.Seal(s.Passphrase)
	if err != nil {
		return nil, err
	}
	return &VaultSecretPO{
		ID:             s.ID,
		Name:           s.Name,
		Type:           s.Type,
		Username:       s.Username,
		Ciphertext:     ct,
		DEKWrapped:     dek,
		PassCiphertext: pct,
		PassDEKWrapped: pdek,
		KeyVersion:     kv,
		Description:    s.Description,
		SourceCredID:   s.SourceCredID,
		CreatedBy:      s.CreatedBy,
		RotatedAt:      s.RotatedAt,
		CreatedAt:      s.CreatedAt,
		UpdatedAt:      s.UpdatedAt,
	}, nil
}

func (r *vaultRepo) List(ctx context.Context, f biz.VaultFilter) ([]*biz.VaultSecret, error) {
	q := r.data.db.WithContext(ctx).Model(&VaultSecretPO{})
	if t := strings.TrimSpace(f.Type); t != "" {
		q = q.Where("type = ?", t)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR username LIKE ? OR description LIKE ?", like, like, like)
	}
	var pos []VaultSecretPO
	if err := q.Order("id desc").Find(&pos).Error; err != nil {
		return nil, err
	}

	// 批量统计每个 secret 绑定的资产账号数
	type countRow struct {
		SecretID uint
		Cnt      int64
	}
	var counts []countRow
	_ = r.data.db.WithContext(ctx).Model(&AssetAccountPO{}).
		Select("secret_id, count(*) as cnt").
		Where("secret_id > 0").
		Group("secret_id").
		Scan(&counts).Error
	countMap := make(map[uint]int64, len(counts))
	for _, c := range counts {
		countMap[c.SecretID] = c.Cnt
	}

	out := make([]*biz.VaultSecret, 0, len(pos))
	for i := range pos {
		p := &pos[i]
		// 列表仅返回元数据，不在内存中解密全部密文，兼顾性能与最小暴露面
		out = append(out, &biz.VaultSecret{
			ID:            p.ID,
			Name:          p.Name,
			Type:          p.Type,
			Username:      p.Username,
			HasSecret:     p.Ciphertext != "",
			HasPassphrase: p.PassCiphertext != "",
			Description:   p.Description,
			KeyVersion:    p.KeyVersion,
			SourceCredID:  p.SourceCredID,
			BoundAccounts: countMap[p.ID],
			CreatedBy:     p.CreatedBy,
			RotatedAt:     p.RotatedAt,
			CreatedAt:     p.CreatedAt,
			UpdatedAt:     p.UpdatedAt,
		})
	}
	return out, nil
}

func (r *vaultRepo) Get(ctx context.Context, id uint) (*biz.VaultSecret, error) {
	var po VaultSecretPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrVaultSecretNotFound
	}
	if err != nil {
		return nil, err
	}
	cnt, _ := r.CountBoundAccounts(ctx, id)
	return r.toBiz(&po, cnt)
}

func (r *vaultRepo) GetBySourceCredID(ctx context.Context, credID uint) (*biz.VaultSecret, error) {
	var po VaultSecretPO
	err := r.data.db.WithContext(ctx).Where("source_cred_id = ?", credID).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrVaultSecretNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.toBiz(&po, 0)
}

func (r *vaultRepo) Save(ctx context.Context, s *biz.VaultSecret) (*biz.VaultSecret, error) {
	po, err := r.toPO(s)
	if err != nil {
		return nil, err
	}
	if err := r.data.db.WithContext(ctx).Save(po).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return nil, biz.ErrVaultSecretInvalid
		}
		return nil, err
	}
	cnt, _ := r.CountBoundAccounts(ctx, po.ID)
	return r.toBiz(po, cnt)
}

func (r *vaultRepo) Delete(ctx context.Context, id uint) error {
	res := r.data.db.WithContext(ctx).Delete(&VaultSecretPO{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return biz.ErrVaultSecretNotFound
	}
	return nil
}

func (r *vaultRepo) CountBoundAccounts(ctx context.Context, id uint) (int64, error) {
	var n int64
	err := r.data.db.WithContext(ctx).Model(&AssetAccountPO{}).Where("secret_id = ?", id).Count(&n).Error
	return n, err
}
