package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type AssetService struct {
	v1.UnimplementedAssetServiceServer
	uc *biz.AssetUsecase
}

func NewAssetService(uc *biz.AssetUsecase) *AssetService {
	return &AssetService{uc: uc}
}

func (s *AssetService) ListAssets(ctx context.Context, req *v1.ListAssetsRequest) (*v1.ListAssetsReply, error) {
	items, err := s.uc.List(ctx, biz.AssetFilter{
		Keyword:  req.GetKeyword(),
		Site:     req.GetSite(),
		OSType:   req.GetOsType(),
		Protocol: req.GetProtocol(),
		Tag:      req.GetTag(),
	})
	if err != nil {
		return nil, err
	}
	out := &v1.ListAssetsReply{Items: make([]*v1.Asset, 0, len(items))}
	for _, a := range items {
		out.Items = append(out.Items, toProtoAsset(a))
	}
	return out, nil
}

func (s *AssetService) GetAsset(ctx context.Context, req *v1.GetAssetRequest) (*v1.Asset, error) {
	a, err := s.uc.Get(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return toProtoAsset(a), nil
}

func (s *AssetService) CreateAsset(ctx context.Context, req *v1.SaveAssetRequest) (*v1.Asset, error) {
	a, err := s.uc.Save(ctx, convertAsset(req, 0))
	if err != nil {
		return nil, err
	}
	return toProtoAsset(a), nil
}

func (s *AssetService) UpdateAsset(ctx context.Context, req *v1.SaveAssetRequest) (*v1.Asset, error) {
	a, err := s.uc.Save(ctx, convertAsset(req, uint(req.GetId())))
	if err != nil {
		return nil, err
	}
	return toProtoAsset(a), nil
}

func (s *AssetService) DeleteAsset(ctx context.Context, req *v1.DeleteAssetRequest) (*emptypb.Empty, error) {
	if err := s.uc.Delete(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *AssetService) SyncFromDevices(ctx context.Context, _ *emptypb.Empty) (*v1.SyncDevicesReply, error) {
	created, skipped, err := s.uc.SyncFromDevices(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.SyncDevicesReply{Created: int32(created), Skipped: int32(skipped)}, nil
}

func (s *AssetService) ImportAssetsCSV(ctx context.Context, req *v1.ImportAssetsCSVRequest) (*v1.ImportAssetsCSVReply, error) {
	created, skipped, errs := s.uc.ImportCSV(ctx, req.GetCsvContent())
	return &v1.ImportAssetsCSVReply{
		Created: int32(created),
		Skipped: int32(skipped),
		Errors:  errs,
	}, nil
}

func (s *AssetService) TestAssetConnectivity(ctx context.Context, req *v1.TestAssetRequest) (*v1.TestAssetReply, error) {
	res, err := s.uc.TestConnectivity(ctx, uint(req.GetId()), req.GetProtocol())
	if err != nil {
		return nil, err
	}
	return &v1.TestAssetReply{
		Ok:        res.OK,
		Address:   res.Address,
		Port:      int32(res.Port),
		LatencyMs: res.LatencyMs,
		Message:   res.Message,
	}, nil
}

func (s *AssetService) ResetKnownHost(ctx context.Context, req *v1.ResetKnownHostRequest) (*emptypb.Empty, error) {
	if err := s.uc.ResetKnownHost(ctx, uint(req.GetAssetId()), uint(req.GetHostId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func convertAsset(req *v1.SaveAssetRequest, id uint) *biz.Asset {
	protos := make([]biz.AssetProtocol, 0, len(req.GetProtocols()))
	for _, p := range req.GetProtocols() {
		protos = append(protos, biz.AssetProtocol{
			ID:         uint(p.GetId()),
			Protocol:   p.GetProtocol(),
			Port:       int(p.GetPort()),
			ParamsJSON: p.GetParamsJson(),
		})
	}
	accs := make([]biz.AssetAccount, 0, len(req.GetAccounts()))
	for _, a := range req.GetAccounts() {
		accs = append(accs, biz.AssetAccount{
			ID:          uint(a.GetId()),
			AccountName: a.GetAccountName(),
			Username:    a.GetUsername(),
			Mode:        a.GetMode(),
			SecretID:    uint(a.GetSecretId()),
			Privileged:  a.GetPrivileged(),
		})
	}
	return &biz.Asset{
		ID:          id,
		Name:        req.GetName(),
		Address:     req.GetAddress(),
		Site:        req.GetSite(),
		OSType:      req.GetOsType(),
		Vendor:      req.GetVendor(),
		Tags:        req.GetTags(),
		DeviceID:    uint(req.GetDeviceId()),
		AgentID:     uint(req.GetAgentId()),
		Enabled:     req.GetEnabled(),
		Description: req.GetDescription(),
		Protocols:   protos,
		Accounts:    accs,
	}
}

func toProtoAsset(a *biz.Asset) *v1.Asset {
	protos := make([]*v1.AssetProtocol, 0, len(a.Protocols))
	for _, p := range a.Protocols {
		protos = append(protos, &v1.AssetProtocol{
			Id:         int64(p.ID),
			Protocol:   p.Protocol,
			Port:       int32(p.Port),
			ParamsJson: p.ParamsJSON,
		})
	}
	accs := make([]*v1.AssetAccount, 0, len(a.Accounts))
	for _, ac := range a.Accounts {
		accs = append(accs, &v1.AssetAccount{
			Id:          int64(ac.ID),
			AccountName: ac.AccountName,
			Username:    ac.Username,
			Mode:        ac.Mode,
			SecretId:    int64(ac.SecretID),
			SecretName:  ac.SecretName,
			Privileged:  ac.Privileged,
		})
	}
	khs := make([]*v1.SSHKnownHost, 0, len(a.KnownHosts))
	for _, kh := range a.KnownHosts {
		khs = append(khs, &v1.SSHKnownHost{
			Id:          int64(kh.ID),
			HostPort:    kh.HostPort,
			KeyType:     kh.KeyType,
			Fingerprint: kh.Fingerprint,
			FirstSeenAt: kh.FirstSeenAt.Unix(),
			LastSeenAt:  kh.LastSeenAt.Unix(),
		})
	}
	return &v1.Asset{
		Id:          int64(a.ID),
		Name:        a.Name,
		Address:     a.Address,
		Site:        a.Site,
		OsType:      a.OSType,
		Vendor:      a.Vendor,
		Tags:        a.Tags,
		DeviceId:    int64(a.DeviceID),
		AgentId:     int64(a.AgentID),
		Enabled:     a.Enabled,
		Description: a.Description,
		Protocols:   protos,
		Accounts:    accs,
		KnownHosts:  khs,
		CreatedAt:   a.CreatedAt.Unix(),
		UpdatedAt:   a.UpdatedAt.Unix(),
	}
}
