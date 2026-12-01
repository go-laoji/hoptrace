package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type IpamService struct {
	v1.UnimplementedIpamServiceServer
	uc *biz.IpamUsecase
}

func NewIpamService(uc *biz.IpamUsecase) *IpamService { return &IpamService{uc: uc} }

func (s *IpamService) ListSubnets(ctx context.Context, _ *emptypb.Empty) (*v1.ListSubnetsReply, error) {
	items, err := s.uc.ListSubnets(ctx)
	if err != nil {
		return nil, err
	}
	reply := &v1.ListSubnetsReply{Items: make([]*v1.SubnetSummary, 0, len(items))}
	for _, x := range items {
		reply.Items = append(reply.Items, toProtoSubnetSummary(x))
	}
	return reply, nil
}

func (s *IpamService) GetSubnetDetail(ctx context.Context, req *v1.GetSubnetDetailRequest) (*v1.SubnetDetail, error) {
	d, err := s.uc.GetSubnetDetail(ctx, req.GetCidr())
	if err != nil {
		return nil, err
	}
	reply := &v1.SubnetDetail{
		Summary: toProtoSubnetSummary(d.Summary),
		Leases:  make([]*v1.IpLease, 0, len(d.Leases)),
	}
	for _, l := range d.Leases {
		reply.Leases = append(reply.Leases, &v1.IpLease{
			Ip: l.IP, Used: l.Used, Mac: l.MAC, Macs: l.MACs, Conflict: l.Conflict,
			Vendor: l.Vendor, EndpointName: l.EndpointName, DeviceName: l.DeviceName, IfName: l.IfName,
			Reserved: l.Reserved, ReservationKind: l.ReservationKind, ReservationNote: l.ReservationNote,
			PingAlive: l.PingAlive, Compliance: l.Compliance,
		})
	}
	return reply, nil
}

func (s *IpamService) ListAnomalies(ctx context.Context, _ *emptypb.Empty) (*v1.ListAnomaliesReply, error) {
	items, err := s.uc.ListAnomalies(ctx)
	if err != nil {
		return nil, err
	}
	reply := &v1.ListAnomaliesReply{Items: make([]*v1.NetworkAnomaly, 0, len(items))}
	for _, a := range items {
		reply.Items = append(reply.Items, &v1.NetworkAnomaly{
			Kind: a.Kind, Severity: a.Severity, Target: a.Target, Detail: a.Detail,
			DeviceId: int64(a.DeviceID), DeviceName: a.DeviceName, IfName: a.IfName,
		})
	}
	return reply, nil
}

func (s *IpamService) SaveSubnet(ctx context.Context, req *v1.SaveSubnetRequest) (*v1.SubnetSummary, error) {
	sum, err := s.uc.SaveSubnet(ctx, &biz.ManagedSubnet{
		ID:          uint(req.GetId()),
		CIDR:        req.GetCidr(),
		Name:        req.GetName(),
		VLAN:        int(req.GetVlan()),
		Site:        req.GetSite(),
		Gateway:     req.GetGateway(),
		DhcpStart:   req.GetDhcpStart(),
		DhcpEnd:     req.GetDhcpEnd(),
		Description: req.GetDescription(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoSubnetSummary(*sum), nil
}

func (s *IpamService) DeleteSubnet(ctx context.Context, req *v1.DeleteSubnetRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteSubnet(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *IpamService) ListIpReservations(ctx context.Context, req *v1.ListIpReservationsRequest) (*v1.ListIpReservationsReply, error) {
	items, err := s.uc.ListReservations(ctx, req.GetCidr())
	if err != nil {
		return nil, err
	}
	out := make([]*v1.IpReservation, 0, len(items))
	for _, r := range items {
		out = append(out, toProtoReservation(r))
	}
	return &v1.ListIpReservationsReply{Items: out}, nil
}

func (s *IpamService) SaveIpReservation(ctx context.Context, req *v1.SaveIpReservationRequest) (*v1.IpReservation, error) {
	saved, err := s.uc.SaveReservation(ctx, &biz.IPReservation{
		ID:       uint(req.GetId()),
		CIDR:     req.GetCidr(),
		IP:       req.GetIp(),
		Kind:     req.GetKind(),
		Hostname: req.GetHostname(),
		MAC:      req.GetMac(),
		Owner:    req.GetOwner(),
		Remark:   req.GetRemark(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoReservation(saved), nil
}

func (s *IpamService) DeleteIpReservation(ctx context.Context, req *v1.DeleteIpReservationRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteReservation(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *IpamService) ListIpBindings(ctx context.Context, req *v1.ListIpBindingsRequest) (*v1.ListIpBindingsReply, error) {
	items, err := s.uc.ListBindings(ctx, req.GetSite(), req.GetStatus(), req.GetKeyword())
	if err != nil {
		return nil, err
	}
	out := make([]*v1.IpBinding, 0, len(items))
	for _, b := range items {
		out = append(out, toProtoBinding(b))
	}
	return &v1.ListIpBindingsReply{Items: out}, nil
}

func (s *IpamService) SaveIpBinding(ctx context.Context, req *v1.SaveIpBindingRequest) (*v1.IpBinding, error) {
	saved, err := s.uc.SaveBinding(ctx, &biz.IPBinding{
		ID:        uint(req.GetId()),
		IP:        req.GetIp(),
		MAC:       req.GetMac(),
		DeviceID:  uint(req.GetDeviceId()),
		IfIndex:   int(req.GetIfIndex()),
		IfName:    req.GetIfName(),
		Site:      req.GetSite(),
		Owner:     req.GetOwner(),
		Remark:    req.GetRemark(),
		AutoBlock: req.GetAutoBlock(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoBinding(saved), nil
}

func (s *IpamService) DeleteIpBinding(ctx context.Context, req *v1.DeleteIpBindingRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteBinding(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *IpamService) GetIpHistory(ctx context.Context, req *v1.GetIpHistoryRequest) (*v1.GetIpHistoryReply, error) {
	items, err := s.uc.GetIpHistory(ctx, req.GetIp())
	if err != nil {
		return nil, err
	}
	out := make([]*v1.IpHistoryEntry, 0, len(items))
	for _, h := range items {
		out = append(out, &v1.IpHistoryEntry{
			Id:           int64(h.ID),
			Ip:           h.IP,
			Mac:          h.MAC,
			EndpointName: h.EndpointName,
			DeviceId:     int64(h.DeviceID),
			DeviceName:   h.DeviceName,
			IfName:       h.IfName,
			FirstSeen:    h.FirstSeen.Unix(),
			LastSeen:     h.LastSeen.Unix(),
		})
	}
	return &v1.GetIpHistoryReply{Items: out}, nil
}

func (s *IpamService) ScanSubnet(ctx context.Context, req *v1.ScanSubnetRequest) (*v1.ScanSubnetReply, error) {
	res, err := s.uc.ScanSubnet(ctx, req.GetCidr())
	if err != nil {
		return nil, err
	}
	return &v1.ScanSubnetReply{
		Cidr:         res.CIDR,
		Probed:       int32(res.Probed),
		Alive:        int32(res.Alive),
		AliveIps:     res.AliveIPs,
		NewlySeenIps: res.NewlySeenIPs,
		ScannedAt:    res.ScannedAt.Unix(),
	}, nil
}

func toProtoSubnetSummary(x biz.SubnetSummary) *v1.SubnetSummary {
	return &v1.SubnetSummary{
		Id: int64(x.ID), Cidr: x.CIDR, Name: x.Name, Vlan: int32(x.VLAN),
		Site: x.Site, Gateway: x.Gateway, DhcpStart: x.DhcpStart, DhcpEnd: x.DhcpEnd,
		Description: x.Description, Managed: x.Managed,
		TotalHosts: int32(x.TotalHosts), UsedHosts: int32(x.UsedHosts),
		FreeHosts: int32(x.FreeHosts), ReservedHosts: int32(x.ReservedHosts),
		UsagePct: x.UsagePct, ConflictCount: int32(x.ConflictCount),
		GatewayDevice: x.GatewayDevice,
	}
}

func toProtoReservation(r *biz.IPReservation) *v1.IpReservation {
	return &v1.IpReservation{
		Id: int64(r.ID), Cidr: r.CIDR, Ip: r.IP, Kind: r.Kind,
		Hostname: r.Hostname, Mac: r.MAC, Owner: r.Owner, Remark: r.Remark,
		CreatedAt: r.CreatedAt.Unix(),
	}
}

func toProtoBinding(b *biz.IPBinding) *v1.IpBinding {
	return &v1.IpBinding{
		Id: int64(b.ID), Ip: b.IP, Mac: b.MAC, DeviceId: int64(b.DeviceID),
		DeviceName: b.DeviceName, IfIndex: int32(b.IfIndex), IfName: b.IfName,
		Site: b.Site, Owner: b.Owner, Remark: b.Remark, AutoBlock: b.AutoBlock,
		Status: b.Status, ViolationDetail: b.ViolationDetail, CreatedAt: b.CreatedAt.Unix(),
	}
}
