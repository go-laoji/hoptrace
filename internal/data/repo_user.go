package data

import (
	"context"
	"errors"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

type UserPO struct {
	ID           uint       `gorm:"primaryKey"`
	Username     string     `gorm:"size:100;uniqueIndex"`
	DisplayName  string     `gorm:"size:100"`
	PasswordHash string     `gorm:"size:256"`
	Role         string     `gorm:"size:20"`
	TokenVersion int        `gorm:"default:1"`
	AllowedSites StringList `gorm:"type:text"`
	AuthSource   string     `gorm:"size:20;default:local"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (UserPO) TableName() string { return "users" }

func userToBiz(p *UserPO) *biz.User {
	ver := p.TokenVersion
	if ver <= 0 {
		ver = 1
	}
	src := p.AuthSource
	if src == "" {
		src = "local"
	}
	return &biz.User{
		ID:           p.ID,
		Username:     p.Username,
		DisplayName:  p.DisplayName,
		PasswordHash: p.PasswordHash,
		Role:         p.Role,
		TokenVersion: ver,
		AllowedSites: []string(p.AllowedSites),
		AuthSource:   src,
		CreatedAt:    p.CreatedAt,
	}
}

type userRepo struct {
	data *Data
}

func NewUserRepo(d *Data) biz.UserRepo {
	return &userRepo{data: d}
}

func (r *userRepo) Count(ctx context.Context) (int64, error) {
	var n int64
	err := r.data.db.WithContext(ctx).Model(&UserPO{}).Count(&n).Error
	return n, err
}

func (r *userRepo) List(ctx context.Context) ([]*biz.User, error) {
	var pos []UserPO
	if err := r.data.db.WithContext(ctx).Order("id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.User, 0, len(pos))
	for i := range pos {
		out = append(out, userToBiz(&pos[i]))
	}
	return out, nil
}

func (r *userRepo) Get(ctx context.Context, id uint) (*biz.User, error) {
	var po UserPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return userToBiz(&po), nil
}

func (r *userRepo) FindByUsername(ctx context.Context, username string) (*biz.User, error) {
	var po UserPO
	err := r.data.db.WithContext(ctx).Where("username = ?", username).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return userToBiz(&po), nil
}

func (r *userRepo) Create(ctx context.Context, u *biz.User) (*biz.User, error) {
	ver := u.TokenVersion
	if ver <= 0 {
		ver = 1
	}
	src := u.AuthSource
	if src == "" {
		src = "local"
	}
	po := &UserPO{
		Username:     u.Username,
		DisplayName:  u.DisplayName,
		PasswordHash: u.PasswordHash,
		Role:         u.Role,
		TokenVersion: ver,
		AllowedSites: StringList(u.AllowedSites),
		AuthSource:   src,
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return userToBiz(po), nil
}

func (r *userRepo) Update(ctx context.Context, u *biz.User) (*biz.User, error) {
	ver := u.TokenVersion
	if ver <= 0 {
		ver = 1
	}
	err := r.data.db.WithContext(ctx).Model(&UserPO{}).Where("id = ?", u.ID).Updates(map[string]any{
		"display_name":  u.DisplayName,
		"role":          u.Role,
		"allowed_sites": StringList(u.AllowedSites),
		"token_version": ver,
	}).Error
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, u.ID)
}

func (r *userRepo) UpdatePassword(ctx context.Context, id uint, hash string, tokenVersion int) error {
	updates := map[string]any{"password_hash": hash}
	if tokenVersion > 0 {
		updates["token_version"] = tokenVersion
	}
	return r.data.db.WithContext(ctx).Model(&UserPO{}).Where("id = ?", id).Updates(updates).Error
}

func (r *userRepo) Delete(ctx context.Context, id uint) error {
	res := r.data.db.WithContext(ctx).Delete(&UserPO{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return biz.ErrUserNotFound
	}
	return nil
}
