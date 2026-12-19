package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type VaultService struct {
	v1.UnimplementedVaultServiceServer
	uc *biz.VaultUsecase
}

func NewVaultService(uc *biz.VaultUsecase) *VaultService {
	return &VaultService{uc: uc}
}

func (s *VaultService) ListSecrets(ctx context.Context, req *v1.ListSecretsRequest) (*v1.ListSecretsReply, error) {
	items, err := s.uc.List(ctx, biz.VaultFilter{
		Type:    req.GetType(),
		Keyword: req.GetKeyword(),
	})
	if err != nil {
		return nil, err
	}
	out := &v1.ListSecretsReply{Items: make([]*v1.VaultSecret, 0, len(items))}
	for _, it := range items {
		out.Items = append(out.Items, toProtoVaultSecret(it))
	}
	return out, nil
}

func (s *VaultService) GetSecret(ctx context.Context, req *v1.GetSecretRequest) (*v1.VaultSecret, error) {
	item, err := s.uc.Get(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return toProtoVaultSecret(item), nil
}

func (s *VaultService) CreateSecret(ctx context.Context, req *v1.SaveSecretRequest) (*v1.VaultSecret, error) {
	item, err := s.uc.Save(ctx, convertVaultSecret(req, 0))
	if err != nil {
		return nil, err
	}
	return toProtoVaultSecret(item), nil
}

func (s *VaultService) UpdateSecret(ctx context.Context, req *v1.SaveSecretRequest) (*v1.VaultSecret, error) {
	item, err := s.uc.Save(ctx, convertVaultSecret(req, uint(req.GetId())))
	if err != nil {
		return nil, err
	}
	return toProtoVaultSecret(item), nil
}

func (s *VaultService) DeleteSecret(ctx context.Context, req *v1.DeleteSecretRequest) (*emptypb.Empty, error) {
	if err := s.uc.Delete(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *VaultService) RevealSecret(ctx context.Context, req *v1.RevealSecretRequest) (*v1.RevealSecretReply, error) {
	item, err := s.uc.Reveal(ctx, uint(req.GetId()), req.GetReason())
	if err != nil {
		return nil, err
	}
	return &v1.RevealSecretReply{
		Id:          int64(item.ID),
		Name:        item.Name,
		Type:        item.Type,
		Username:    item.Username,
		SecretValue: item.SecretValue,
		Passphrase:  item.Passphrase,
	}, nil
}

func (s *VaultService) RotateSecret(ctx context.Context, req *v1.RotateSecretRequest) (*v1.VaultSecret, error) {
	item, err := s.uc.Rotate(ctx, uint(req.GetId()), req.GetSecretValue(), req.GetPassphrase())
	if err != nil {
		return nil, err
	}
	return toProtoVaultSecret(item), nil
}

func (s *VaultService) MigrateSNMPCredentials(ctx context.Context, _ *emptypb.Empty) (*v1.MigrateSNMPReply, error) {
	m, sk, err := s.uc.MigrateSNMPCredentials(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.MigrateSNMPReply{Migrated: int32(m), Skipped: int32(sk)}, nil
}

func convertVaultSecret(req *v1.SaveSecretRequest, id uint) *biz.VaultSecret {
	return &biz.VaultSecret{
		ID:          id,
		Name:        req.GetName(),
		Type:        req.GetType(),
		Username:    req.GetUsername(),
		SecretValue: req.GetSecretValue(),
		Passphrase:  req.GetPassphrase(),
		Description: req.GetDescription(),
	}
}

func toProtoVaultSecret(s *biz.VaultSecret) *v1.VaultSecret {
	var rotatedAt int64
	if s.RotatedAt != nil {
		rotatedAt = s.RotatedAt.Unix()
	}
	return &v1.VaultSecret{
		Id:            int64(s.ID),
		Name:          s.Name,
		Type:          s.Type,
		Username:      s.Username,
		Description:   s.Description,
		HasSecret:     s.HasSecret || s.SecretValue != "",
		HasPassphrase: s.HasPassphrase || s.Passphrase != "",
		KeyVersion:    int32(s.KeyVersion),
		SourceCredId:  int64(s.SourceCredID),
		BoundAccounts: s.BoundAccounts,
		CreatedBy:     s.CreatedBy,
		RotatedAt:     rotatedAt,
		CreatedAt:     s.CreatedAt.Unix(),
		UpdatedAt:     s.UpdatedAt.Unix(),
	}
}
