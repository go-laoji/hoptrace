package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type OfficeService struct {
	v1.UnimplementedOfficeServiceServer
	uc *biz.OfficeUsecase
}

func NewOfficeService(uc *biz.OfficeUsecase) *OfficeService {
	return &OfficeService{uc: uc}
}

func (s *OfficeService) ListOfficeZones(ctx context.Context, req *v1.ListOfficeZonesRequest) (*v1.ListOfficeZonesReply, error) {
	items, err := s.uc.ListZones(ctx, uint(req.GetSiteId()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListOfficeZonesReply{Items: make([]*v1.OfficeZone, 0, len(items))}
	for _, it := range items {
		reply.Items = append(reply.Items, toProtoOfficeZone(it))
	}
	return reply, nil
}

func (s *OfficeService) CreateOfficeZone(ctx context.Context, req *v1.CreateOfficeZoneRequest) (*v1.OfficeZone, error) {
	it, err := s.uc.CreateZone(ctx, &biz.OfficeZone{
		SiteID:      uint(req.GetSiteId()),
		Name:        req.GetName(),
		Code:        req.GetCode(),
		Kind:        req.GetKind(),
		Rows:        int(req.GetRows()),
		Cols:        int(req.GetCols()),
		PosX:        req.GetPosX(),
		PosZ:        req.GetPosZ(),
		RotationDeg: req.GetRotationDeg(),
		WidthM:      req.GetWidthM(),
		DepthM:      req.GetDepthM(),
		Color:       req.GetColor(),
		Description: req.GetDescription(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoOfficeZone(it), nil
}

func (s *OfficeService) UpdateOfficeZone(ctx context.Context, req *v1.UpdateOfficeZoneRequest) (*v1.OfficeZone, error) {
	it, err := s.uc.UpdateZone(ctx, &biz.OfficeZone{
		ID:          uint(req.GetId()),
		Name:        req.GetName(),
		Code:        req.GetCode(),
		Kind:        req.GetKind(),
		Rows:        int(req.GetRows()),
		Cols:        int(req.GetCols()),
		PosX:        req.GetPosX(),
		PosZ:        req.GetPosZ(),
		RotationDeg: req.GetRotationDeg(),
		WidthM:      req.GetWidthM(),
		DepthM:      req.GetDepthM(),
		Color:       req.GetColor(),
		Description: req.GetDescription(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoOfficeZone(it), nil
}

func (s *OfficeService) DeleteOfficeZone(ctx context.Context, req *v1.DeleteOfficeZoneRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteZone(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *OfficeService) AssignOfficeSeat(ctx context.Context, req *v1.AssignOfficeSeatRequest) (*v1.OfficeSeat, error) {
	st, err := s.uc.AssignSeat(ctx, &biz.OfficeSeat{
		ZoneID:     uint(req.GetZoneId()),
		Row:        int(req.GetRow()),
		Col:        int(req.GetCol()),
		Label:      req.GetLabel(),
		EndpointID: uint(req.GetEndpointId()),
		DeviceID:   uint(req.GetDeviceId()),
		Remark:     req.GetRemark(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoOfficeSeat(st), nil
}

func (s *OfficeService) ClearOfficeSeat(ctx context.Context, req *v1.ClearOfficeSeatRequest) (*emptypb.Empty, error) {
	if err := s.uc.ClearSeat(ctx, uint(req.GetZoneId()), int(req.GetRow()), int(req.GetCol())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *OfficeService) GetOfficeScene(ctx context.Context, req *v1.GetOfficeSceneRequest) (*v1.OfficeScene, error) {
	sc, err := s.uc.GetScene(ctx, uint(req.GetSiteId()))
	if err != nil {
		return nil, err
	}
	out := &v1.OfficeScene{
		Zones:     make([]*v1.OfficeZone, 0, len(sc.Zones)),
		Seats:     make([]*v1.OfficeSeat, 0, len(sc.Seats)),
		Endpoints: make([]*v1.Endpoint, 0, len(sc.Endpoints)),
		Devices:   make([]*v1.Device, 0, len(sc.Devices)),
	}
	for _, z := range sc.Zones {
		out.Zones = append(out.Zones, toProtoOfficeZone(z))
	}
	for _, st := range sc.Seats {
		out.Seats = append(out.Seats, toProtoOfficeSeat(st))
	}
	for _, e := range sc.Endpoints {
		out.Endpoints = append(out.Endpoints, toProtoEndpoint(e))
	}
	for _, d := range sc.Devices {
		out.Devices = append(out.Devices, toProtoDevice(d))
	}
	return out, nil
}

func toProtoOfficeZone(z *biz.OfficeZone) *v1.OfficeZone {
	return &v1.OfficeZone{
		Id:            int64(z.ID),
		SiteId:        int64(z.SiteID),
		SiteName:      z.SiteName,
		Name:          z.Name,
		Code:          z.Code,
		Kind:          z.Kind,
		Rows:          int32(z.Rows),
		Cols:          int32(z.Cols),
		PosX:          z.PosX,
		PosZ:          z.PosZ,
		RotationDeg:   z.RotationDeg,
		WidthM:        z.WidthM,
		DepthM:        z.DepthM,
		Color:         z.Color,
		Description:   z.Description,
		SeatCount:     int32(z.SeatCount),
		AssignedCount: int32(z.AssignedCount),
		CreatedAt:     z.CreatedAt.Unix(),
	}
}

func toProtoOfficeSeat(s *biz.OfficeSeat) *v1.OfficeSeat {
	return &v1.OfficeSeat{
		Id:         int64(s.ID),
		SiteId:     int64(s.SiteID),
		ZoneId:     int64(s.ZoneID),
		Row:        int32(s.Row),
		Col:        int32(s.Col),
		Label:      s.Label,
		EndpointId: int64(s.EndpointID),
		DeviceId:   int64(s.DeviceID),
		Remark:     s.Remark,
	}
}
