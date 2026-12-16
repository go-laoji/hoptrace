package data

import (
	"context"
	"errors"
	"strings"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

type sessionRepo struct {
	data *Data
}

func NewSessionRepo(d *Data) biz.SessionRepo {
	return &sessionRepo{data: d}
}

func (r *sessionRepo) toBiz(p *BastionSessionPO) *biz.BastionSession {
	return &biz.BastionSession{
		ID:              p.ID,
		Username:        p.Username,
		Role:            p.Role,
		AssetID:         p.AssetID,
		AssetName:       p.AssetName,
		AssetAddress:    p.AssetAddress,
		AccountName:     p.AccountName,
		RemoteUsername:  p.RemoteUsername,
		Protocol:        p.Protocol,
		Port:            p.Port,
		ClientIP:        p.ClientIP,
		Status:          p.Status,
		CloseReason:     p.CloseReason,
		RecordingPath:   p.RecordingPath,
		RecordingSize:   p.RecordingSize,
		RecordingSHA256: p.RecordingSHA256,
		StartedAt:       p.StartedAt,
		EndedAt:         p.EndedAt,
	}
}

func (r *sessionRepo) toPO(s *biz.BastionSession) *BastionSessionPO {
	return &BastionSessionPO{
		ID:              s.ID,
		Username:        s.Username,
		Role:            s.Role,
		AssetID:         s.AssetID,
		AssetName:       s.AssetName,
		AssetAddress:    s.AssetAddress,
		AccountName:     s.AccountName,
		RemoteUsername:  s.RemoteUsername,
		Protocol:        s.Protocol,
		Port:            s.Port,
		ClientIP:        s.ClientIP,
		Status:          s.Status,
		CloseReason:     s.CloseReason,
		RecordingPath:   s.RecordingPath,
		RecordingSize:   s.RecordingSize,
		RecordingSHA256: s.RecordingSHA256,
		StartedAt:       s.StartedAt,
		EndedAt:         s.EndedAt,
	}
}

func (r *sessionRepo) Create(ctx context.Context, s *biz.BastionSession) error {
	return r.data.db.WithContext(ctx).Create(r.toPO(s)).Error
}

func (r *sessionRepo) Update(ctx context.Context, s *biz.BastionSession) error {
	return r.data.db.WithContext(ctx).Save(r.toPO(s)).Error
}

func (r *sessionRepo) Get(ctx context.Context, id string) (*biz.BastionSession, error) {
	var po BastionSessionPO
	err := r.data.db.WithContext(ctx).First(&po, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.toBiz(&po), nil
}

func (r *sessionRepo) List(ctx context.Context, f biz.SessionFilter, page, size int) ([]*biz.BastionSession, int64, error) {
	q := r.data.db.WithContext(ctx).Model(&BastionSessionPO{})
	if s := strings.TrimSpace(f.Status); s != "" {
		q = q.Where("status = ?", s)
	}
	if f.AssetID > 0 {
		q = q.Where("asset_id = ?", f.AssetID)
	}
	if u := strings.TrimSpace(f.Username); u != "" {
		q = q.Where("username LIKE ?", "%"+u+"%")
	}
	if p := strings.TrimSpace(f.Protocol); p != "" {
		q = q.Where("protocol = ?", p)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var pos []BastionSessionPO
	offset := (page - 1) * size
	if err := q.Order("started_at desc").Offset(offset).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*biz.BastionSession, 0, len(pos))
	for i := range pos {
		out = append(out, r.toBiz(&pos[i]))
	}
	return out, total, nil
}
