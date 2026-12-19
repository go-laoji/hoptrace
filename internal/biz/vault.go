package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	SecretTypePassword = "password"
	SecretTypeSSHKey   = "ssh_key"
	SecretTypeSNMP     = "snmp"
)

// VaultSecret 堡垒机保险库凭据 DO。
// SecretValue / Passphrase 在内存 DO 中为明文，存储层必须以信封加密落盘，API 列表/详情永不回显。
type VaultSecret struct {
	ID            uint
	Name          string
	Type          string // password / ssh_key / snmp
	Username      string
	SecretValue   string
	Passphrase    string
	HasSecret     bool
	HasPassphrase bool
	Description   string
	KeyVersion    int
	SourceCredID  uint
	BoundAccounts int64
	CreatedBy     string
	RotatedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type VaultFilter struct {
	Type    string
	Keyword string
}

type VaultRepo interface {
	List(ctx context.Context, f VaultFilter) ([]*VaultSecret, error)
	Get(ctx context.Context, id uint) (*VaultSecret, error)
	GetBySourceCredID(ctx context.Context, credID uint) (*VaultSecret, error)
	Save(ctx context.Context, s *VaultSecret) (*VaultSecret, error)
	Delete(ctx context.Context, id uint) error
	CountBoundAccounts(ctx context.Context, id uint) (int64, error)
}

type VaultUsecase struct {
	repo  VaultRepo
	creds CredentialRepo
	audit AuditRepo
}

func NewVaultUsecase(repo VaultRepo, creds CredentialRepo, audit AuditRepo) *VaultUsecase {
	return &VaultUsecase{repo: repo, creds: creds, audit: audit}
}

func (uc *VaultUsecase) List(ctx context.Context, f VaultFilter) ([]*VaultSecret, error) {
	return uc.repo.List(ctx, f)
}

func (uc *VaultUsecase) Get(ctx context.Context, id uint) (*VaultSecret, error) {
	if id == 0 {
		return nil, ErrVaultSecretInvalid
	}
	return uc.repo.Get(ctx, id)
}

func (uc *VaultUsecase) Save(ctx context.Context, s *VaultSecret) (*VaultSecret, error) {
	s.Name = strings.TrimSpace(s.Name)
	s.Type = strings.ToLower(strings.TrimSpace(s.Type))
	s.Username = strings.TrimSpace(s.Username)
	s.Description = strings.TrimSpace(s.Description)
	if s.Type == "" {
		s.Type = SecretTypePassword
	}
	if s.Name == "" {
		return nil, ErrVaultSecretInvalid
	}
	switch s.Type {
	case SecretTypePassword, SecretTypeSSHKey, SecretTypeSNMP:
	default:
		return nil, ErrVaultSecretInvalid
	}

	now := time.Now()
	if s.ID > 0 {
		old, err := uc.repo.Get(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		if s.SecretValue == "" {
			s.SecretValue = old.SecretValue
		} else {
			s.RotatedAt = &now
		}
		if s.Passphrase == "" {
			s.Passphrase = old.Passphrase
		}
		if s.RotatedAt == nil {
			s.RotatedAt = old.RotatedAt
		}
		s.SourceCredID = old.SourceCredID
		s.CreatedBy = old.CreatedBy
		s.CreatedAt = old.CreatedAt
		s.UpdatedAt = now
	} else {
		if s.SecretValue == "" {
			return nil, ErrVaultSecretInvalid
		}
		if c, ok := ClaimsFromContext(ctx); ok && c.Username != "" {
			s.CreatedBy = c.Username
		}
		s.CreatedAt = now
		s.UpdatedAt = now
		s.RotatedAt = &now
	}

	saved, err := uc.repo.Save(ctx, s)
	if err != nil {
		return nil, err
	}
	action := "vault.create"
	if s.ID > 0 {
		action = "vault.update"
	}
	RecordAudit(ctx, uc.audit, action, "vault_secret", fmt.Sprintf("%d", saved.ID), "ok",
		fmt.Sprintf("name=%s type=%s", saved.Name, saved.Type))
	return saved, nil
}

func (uc *VaultUsecase) Delete(ctx context.Context, id uint) error {
	if id == 0 {
		return ErrVaultSecretInvalid
	}
	n, err := uc.repo.CountBoundAccounts(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrVaultSecretInUse
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return err
	}
	RecordAudit(ctx, uc.audit, "vault.delete", "vault_secret", fmt.Sprintf("%d", id), "ok", "")
	return nil
}

// Reveal 返回明文凭据并强制写入审计日志。
func (uc *VaultUsecase) Reveal(ctx context.Context, id uint, reason string) (*VaultSecret, error) {
	if id == 0 {
		return nil, ErrVaultSecretInvalid
	}
	s, err := uc.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	RecordAudit(ctx, uc.audit, "vault.reveal", "vault_secret", fmt.Sprintf("%d", s.ID), "ok",
		fmt.Sprintf("name=%s type=%s reason=%s", s.Name, s.Type, strings.TrimSpace(reason)))
	return s, nil
}

// Rotate 轮换凭据密文并更新轮换时间。
func (uc *VaultUsecase) Rotate(ctx context.Context, id uint, newSecret, newPassphrase string) (*VaultSecret, error) {
	if id == 0 || strings.TrimSpace(newSecret) == "" {
		return nil, ErrVaultSecretInvalid
	}
	old, err := uc.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	old.SecretValue = newSecret
	if newPassphrase != "" {
		old.Passphrase = newPassphrase
	}
	old.RotatedAt = &now
	old.UpdatedAt = now
	saved, err := uc.repo.Save(ctx, old)
	if err != nil {
		return nil, err
	}
	RecordAudit(ctx, uc.audit, "vault.rotate", "vault_secret", fmt.Sprintf("%d", saved.ID), "ok",
		fmt.Sprintf("name=%s key_version=%d", saved.Name, saved.KeyVersion))
	return saved, nil
}

// MigrateSNMPCredentials 将历史 SNMP 凭据表幂等同步到保险库中(type=snmp)。
func (uc *VaultUsecase) MigrateSNMPCredentials(ctx context.Context) (migrated, skipped int, err error) {
	if uc.creds == nil {
		return 0, 0, nil
	}
	list, err := uc.creds.List(ctx)
	if err != nil {
		return 0, 0, err
	}
	now := time.Now()
	for _, c := range list {
		if existing, err := uc.repo.GetBySourceCredID(ctx, c.ID); err == nil && existing != nil {
			skipped++
			continue
		}
		payload, _ := json.Marshal(map[string]any{
			"version":       c.Version,
			"community":     c.Community,
			"auth_protocol": c.AuthProtocol,
			"auth_password": c.AuthPassword,
			"priv_protocol": c.PrivProtocol,
			"priv_password": c.PrivPassword,
			"port":          c.Port,
		})
		s := &VaultSecret{
			Name:         fmt.Sprintf("SNMP/%s", c.Name),
			Type:         SecretTypeSNMP,
			Username:     c.Username,
			SecretValue:  string(payload),
			Description:  fmt.Sprintf("Migrated from SNMP credential #%d (%s)", c.ID, c.Version),
			SourceCredID: c.ID,
			CreatedBy:    "system-migration",
			RotatedAt:    &now,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if _, err := uc.repo.Save(ctx, s); err != nil {
			skipped++
			continue
		}
		migrated++
	}
	RecordAudit(ctx, uc.audit, "vault.migrate_snmp", "vault_secret", "", "ok",
		fmt.Sprintf("migrated=%d skipped=%d", migrated, skipped))
	return migrated, skipped, nil
}
