package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type RackService struct {
	v1.UnimplementedRackServiceServer
	uc *biz.RackUsecase
}

func NewRackService(uc *biz.RackUsecase) *RackService {
	return &RackService{uc: uc}
}

func (s *RackService) ListRacks(ctx context.Context, req *v1.ListRacksRequest) (*v1.ListRacksReply, error) {
	items, err := s.uc.List(ctx, biz.RackFilter{
		SiteID:  uint(req.GetSiteId()),
		Keyword: req.GetKeyword(),
		Status:  req.GetStatus(),
	})
	if err != nil {
		return nil, err
	}
	reply := &v1.ListRacksReply{Items: make([]*v1.Rack, 0, len(items))}
	for _, it := range items {
		reply.Items = append(reply.Items, toProtoRack(it))
	}
	return reply, nil
}

func (s *RackService) GetRack(ctx context.Context, req *v1.GetRackRequest) (*v1.Rack, error) {
	it, err := s.uc.Get(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return toProtoRack(it), nil
}

func (s *RackService) CreateRack(ctx context.Context, req *v1.CreateRackRequest) (*v1.Rack, error) {
	it, err := s.uc.Create(ctx, &biz.Rack{
		SiteID:      uint(req.GetSiteId()),
		Name:        req.GetName(),
		Code:        req.GetCode(),
		Row:         int(req.GetRow()),
		Col:         int(req.GetCol()),
		UHeight:     int(req.GetUHeight()),
		WidthMm:     int(req.GetWidthMm()),
		DepthMm:     int(req.GetDepthMm()),
		MaxPowerW:   int(req.GetMaxPowerW()),
		Status:      req.GetStatus(),
		Description: req.GetDescription(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoRack(it), nil
}

func (s *RackService) UpdateRack(ctx context.Context, req *v1.UpdateRackRequest) (*v1.Rack, error) {
	it, err := s.uc.Update(ctx, &biz.Rack{
		ID:          uint(req.GetId()),
		SiteID:      uint(req.GetSiteId()),
		Name:        req.GetName(),
		Code:        req.GetCode(),
		Row:         int(req.GetRow()),
		Col:         int(req.GetCol()),
		UHeight:     int(req.GetUHeight()),
		WidthMm:     int(req.GetWidthMm()),
		DepthMm:     int(req.GetDepthMm()),
		MaxPowerW:   int(req.GetMaxPowerW()),
		Status:      req.GetStatus(),
		Description: req.GetDescription(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoRack(it), nil
}

func (s *RackService) DeleteRack(ctx context.Context, req *v1.DeleteRackRequest) (*emptypb.Empty, error) {
	if err := s.uc.Delete(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *RackService) MountDevice(ctx context.Context, req *v1.MountDeviceRequest) (*v1.Device, error) {
	dev, err := s.uc.MountDevice(
		ctx,
		uint(req.GetRackId()),
		uint(req.GetDeviceId()),
		int(req.GetUStart()),
		int(req.GetUHeight()),
		req.GetSide(),
	)
	if err != nil {
		return nil, err
	}
	return toProtoDevice(dev), nil
}

func (s *RackService) UnmountDevice(ctx context.Context, req *v1.UnmountDeviceRequest) (*emptypb.Empty, error) {
	if err := s.uc.UnmountDevice(ctx, uint(req.GetRackId()), uint(req.GetDeviceId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *RackService) MountEndpoint(ctx context.Context, req *v1.MountEndpointRequest) (*v1.Endpoint, error) {
	ep, err := s.uc.MountEndpoint(
		ctx,
		uint(req.GetRackId()),
		uint(req.GetEndpointId()),
		int(req.GetUStart()),
		int(req.GetUHeight()),
		req.GetSide(),
	)
	if err != nil {
		return nil, err
	}
	return toProtoEndpoint(ep), nil
}

func (s *RackService) UnmountEndpoint(ctx context.Context, req *v1.UnmountEndpointRequest) (*emptypb.Empty, error) {
	if err := s.uc.UnmountEndpoint(ctx, uint(req.GetRackId()), uint(req.GetEndpointId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *RackService) GetRackScene(ctx context.Context, req *v1.GetRackSceneRequest) (*v1.RackScene, error) {
	sc, err := s.uc.GetScene(ctx, uint(req.GetSiteId()), uint(req.GetRackId()))
	if err != nil {
		return nil, err
	}
	out := &v1.RackScene{
		Racks:      make([]*v1.Rack, 0, len(sc.Racks)),
		Devices:    make([]*v1.Device, 0, len(sc.Devices)),
		Links:      make([]*v1.RackLink, 0, len(sc.Links)),
		Interfaces: make([]*v1.Interface, 0, len(sc.Interfaces)),
		Endpoints:  make([]*v1.Endpoint, 0, len(sc.Endpoints)),
	}
	for _, r := range sc.Racks {
		out.Racks = append(out.Racks, toProtoRack(r))
	}
	for _, d := range sc.Devices {
		out.Devices = append(out.Devices, toProtoDevice(d))
	}
	for _, it := range sc.Interfaces {
		out.Interfaces = append(out.Interfaces, toProtoInterface(it))
	}
	for _, ep := range sc.Endpoints {
		out.Endpoints = append(out.Endpoints, toProtoEndpoint(ep))
	}
	for _, l := range sc.Links {
		out.Links = append(out.Links, &v1.RackLink{
			Id:          int64(l.ID),
			Key:         l.Key,
			ADeviceId:   int64(l.ADeviceID),
			ADeviceName: l.ADeviceName,
			ARackId:     int64(l.ARackID),
			AIfName:     l.AIfName,
			BDeviceId:   int64(l.BDeviceID),
			BDeviceName: l.BDeviceName,
			BRackId:     int64(l.BRackID),
			BIfName:     l.BIfName,
			Kind:        l.Kind,
			Status:      l.Status,
			Members:     l.Members,
			AIsEndpoint: l.AIsEndpoint,
			BIsEndpoint: l.BIsEndpoint,
		})
	}
	return out, nil
}

func toProtoRack(it *biz.Rack) *v1.Rack {
	return &v1.Rack{
		Id:                int64(it.ID),
		SiteId:            int64(it.SiteID),
		SiteName:          it.SiteName,
		Name:              it.Name,
		Code:              it.Code,
		Row:               int32(it.Row),
		Col:               int32(it.Col),
		UHeight:           int32(it.UHeight),
		WidthMm:           int32(it.WidthMm),
		DepthMm:           int32(it.DepthMm),
		MaxPowerW:         int32(it.MaxPowerW),
		Status:            it.Status,
		Description:       it.Description,
		UsedU:             int32(it.UsedU),
		FreeU:             int32(it.FreeU),
		DeviceCount:       int32(it.DeviceCount),
		OnlineDeviceCount: int32(it.OnlineDeviceCount),
		CreatedAt:         it.CreatedAt.Unix(),
	}
}
