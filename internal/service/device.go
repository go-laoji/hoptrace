package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type DeviceService struct {
	v1.UnimplementedDeviceServiceServer
	uc *biz.DeviceUsecase
}

func NewDeviceService(uc *biz.DeviceUsecase) *DeviceService {
	return &DeviceService{uc: uc}
}

func (s *DeviceService) ListDevices(ctx context.Context, req *v1.ListDevicesRequest) (*v1.ListDevicesReply, error) {
	items, total, err := s.uc.List(ctx, biz.DeviceFilter{
		Keyword: req.GetKeyword(),
		Status:  req.GetStatus(),
		Family:  req.GetFamily(),
		Role:    req.GetRole(),
		Site:    req.GetSite(),
		RackID:  uint(req.GetRackId()),
		AgentID: uint(req.GetAgentId()),
	}, int(req.GetPage()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListDevicesReply{Total: total, Items: make([]*v1.Device, 0, len(items))}
	for _, d := range items {
		reply.Items = append(reply.Items, toProtoDevice(d))
	}
	return reply, nil
}

func (s *DeviceService) GetDevice(ctx context.Context, req *v1.GetDeviceRequest) (*v1.Device, error) {
	d, err := s.uc.Get(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return toProtoDevice(d), nil
}

func (s *DeviceService) CreateDevice(ctx context.Context, req *v1.CreateDeviceRequest) (*v1.Device, error) {
	d, err := s.uc.Create(ctx, &biz.Device{
		Name:              req.GetName(),
		MgmtIP:            req.GetMgmtIp(),
		SNMPPort:          int(req.GetSnmpPort()),
		CredentialID:      uint(req.GetCredentialId()),
		Site:              req.GetSite(),
		Location:          req.GetLocation(),
		WriteCredentialID: uint(req.GetWriteCredentialId()),
		AgentID:           uint(req.GetAgentId()),
	})
	if err != nil {
		return nil, err
	}
	return toProtoDevice(d), nil
}

func (s *DeviceService) UpdateDevice(ctx context.Context, req *v1.UpdateDeviceRequest) (*v1.Device, error) {
	d, err := s.uc.Update(ctx, uint(req.GetId()), req.GetName(), uint(req.GetCredentialId()),
		req.GetRole(), req.GetSite(), req.GetLocation(), biz.DeviceUpdatePatch{
			WriteCredentialID:        uint(req.GetWriteCredentialId()),
			WriteCredentialSpecified: req.GetWriteCredentialSpecified(),
			AgentID:                  uint(req.GetAgentId()),
			AgentSpecified:           req.GetAgentSpecified(),
			PollPaused:               req.GetPollPaused(),
			PollPausedSpecified:      req.GetPollPausedSpecified(),
		})
	if err != nil {
		return nil, err
	}
	return toProtoDevice(d), nil
}

func (s *DeviceService) DeleteDevice(ctx context.Context, req *v1.DeleteDeviceRequest) (*emptypb.Empty, error) {
	if err := s.uc.Delete(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *DeviceService) PollDevice(ctx context.Context, req *v1.PollDeviceRequest) (*v1.Device, error) {
	d, err := s.uc.PollAsync(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return toProtoDevice(d), nil
}

func (s *DeviceService) ListInterfaces(ctx context.Context, req *v1.ListInterfacesRequest) (*v1.ListInterfacesReply, error) {
	items, err := s.uc.Interfaces(ctx, uint(req.GetDeviceId()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListInterfacesReply{Items: make([]*v1.Interface, 0, len(items))}
	for _, it := range items {
		reply.Items = append(reply.Items, toProtoInterface(it))
	}
	return reply, nil
}

func toProtoInterface(it *biz.Interface) *v1.Interface {
	return &v1.Interface{
		Id:             int64(it.ID),
		DeviceId:       int64(it.DeviceID),
		IfIndex:        int32(it.IfIndex),
		Name:           it.Name,
		Descr:          it.Descr,
		Alias:          it.Alias,
		SpeedMbps:      it.SpeedMbps,
		AdminStatus:    it.AdminStatus,
		OperStatus:     it.OperStatus,
		Mac:            it.MAC,
		Kind:           it.Kind,
		AggIfIndex:     int32(it.AggIfIndex),
		MacCount:       int32(it.MACCount),
		Neighbor:       it.Neighbor,
		InBps:          it.InBps,
		OutBps:         it.OutBps,
		UtilizationPct: it.UtilizationPct,
		InErrors:       it.InErrors,
		OutErrors:      it.OutErrors,
		StpState:       it.STPState,
		PoeStatus:      it.PoeStatus,
		PoePowerW:      it.PoePowerW,
		OpticalPresent: it.OpticalPresent,
		OpticalRxDbm:   it.OpticalRxDbm,
		OpticalTxDbm:   it.OpticalTxDbm,
		OpticalTempC:   it.OpticalTempC,
		OpticalBiasMa:  it.OpticalBiasMa,
		OpticalSerial:  it.OpticalSerial,
		OpticalModel:   it.OpticalModel,
		Pvid:           int32(it.PVID),
		PortMode:       it.PortMode,
	}
}

func (s *DeviceService) ListDeviceMetrics(ctx context.Context, req *v1.ListDeviceMetricsRequest) (*v1.ListDeviceMetricsReply, error) {
	pts, err := s.uc.DeviceMetrics(ctx, uint(req.GetDeviceId()), int(req.GetLimit()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListDeviceMetricsReply{Items: make([]*v1.DeviceMetricPoint, 0, len(pts))}
	for _, p := range pts {
		reply.Items = append(reply.Items, &v1.DeviceMetricPoint{
			At: p.At.Unix(), CpuUsage: int32(p.CPUUsage), MemUsage: int32(p.MemUsage),
			Temperature: int32(p.Temperature), PingRttMs: p.PingRttMs, PingLossPct: p.PingLossPct,
			PoeUsedW: int32(p.PoeUsedW),
		})
	}
	return reply, nil
}

func (s *DeviceService) ListDeviceRoutes(ctx context.Context, req *v1.ListDeviceRoutesRequest) (*v1.ListDeviceRoutesReply, error) {
	dev, routes, vrrps, err := s.uc.DeviceRoutes(ctx, uint(req.GetDeviceId()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListDeviceRoutesReply{
		HaRole:     dev.HARole,
		HaGroup:    dev.HAGroup,
		Routes:     make([]*v1.RouteEntry, 0, len(routes)),
		VrrpGroups: make([]*v1.VrrpGroup, 0, len(vrrps)),
	}
	for _, r := range routes {
		reply.Routes = append(reply.Routes, &v1.RouteEntry{
			DestCidr: r.DestCIDR, NextHop: r.NextHop, IfIndex: int32(r.IfIndex),
			IfName: r.IfName, Protocol: r.Protocol, Metric: int32(r.Metric), Vrf: r.VRF,
		})
	}
	for _, v := range vrrps {
		reply.VrrpGroups = append(reply.VrrpGroups, &v1.VrrpGroup{
			Vrid: int32(v.VRID), IfIndex: int32(v.IfIndex), IfName: v.IfName,
			State: v.State, VirtualIp: v.VirtualIP, Priority: int32(v.Priority),
		})
	}
	return reply, nil
}

func (s *DeviceService) ListWirelessAPs(ctx context.Context, req *v1.ListWirelessAPsRequest) (*v1.ListWirelessAPsReply, error) {
	items, err := s.uc.WirelessAPs(ctx, biz.WirelessAPFilter{
		ACDeviceID: uint(req.GetAcDeviceId()),
		Site:       req.GetSite(),
		Status:     req.GetStatus(),
		Keyword:    req.GetKeyword(),
	})
	if err != nil {
		return nil, err
	}
	reply := &v1.ListWirelessAPsReply{Items: make([]*v1.WirelessAP, 0, len(items))}
	for _, x := range items {
		reply.Items = append(reply.Items, &v1.WirelessAP{
			Id: int64(x.ID), AcDeviceId: int64(x.ACDeviceID), AcName: x.ACName,
			Name: x.Name, Mac: x.MAC, Ip: x.IP, Model: x.Model, Serial: x.Serial,
			Status: x.Status, ClientCount: int32(x.ClientCount), Channel_2G: int32(x.Channel2G),
			Channel_5G: int32(x.Channel5G), UtilPct: int32(x.UtilPct), GroupName: x.GroupName,
			Site: x.Site, UptimeSeconds: x.UptimeSecs, LastSeen: x.LastSeen.Unix(),
		})
	}
	return reply, nil
}

func (s *DeviceService) ListInterfaceMetrics(ctx context.Context, req *v1.ListInterfaceMetricsRequest) (*v1.ListInterfaceMetricsReply, error) {
	pts, err := s.uc.InterfaceMetrics(ctx, uint(req.GetDeviceId()), int(req.GetIfIndex()), int(req.GetLimit()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListInterfaceMetricsReply{Items: make([]*v1.InterfaceMetricPoint, 0, len(pts))}
	for _, p := range pts {
		reply.Items = append(reply.Items, &v1.InterfaceMetricPoint{
			At: p.At.Unix(), InBps: p.InBps, OutBps: p.OutBps, UtilizationPct: p.UtilizationPct,
			InErrors: p.InErrors, OutErrors: p.OutErrors,
		})
	}
	return reply, nil
}

func (s *DeviceService) SaveDeviceBoards(ctx context.Context, req *v1.SaveDeviceBoardsRequest) (*v1.Device, error) {
	boards := make([]biz.DeviceBoard, 0, len(req.GetBoards()))
	for _, b := range req.GetBoards() {
		boards = append(boards, biz.DeviceBoard{
			Slot:         int(b.GetSlot()),
			Subslot:      int(b.GetSubslot()),
			Name:         b.GetName(),
			Prefix:       b.GetPrefix(),
			PortCount:    int(b.GetPortCount()),
			StartPort:    int(b.GetStartPort()),
			UplinkPrefix: b.GetUplinkPrefix(),
			UplinkCount:  int(b.GetUplinkCount()),
			UplinkStart:  int(b.GetUplinkStart()),
		})
	}
	d, err := s.uc.SaveBoards(ctx, uint(req.GetId()), boards)
	if err != nil {
		return nil, err
	}
	return toProtoDevice(d), nil
}

func toProtoDevice(d *biz.Device) *v1.Device {
	var lastPoll int64
	if d.LastPollAt != nil {
		lastPoll = d.LastPollAt.Unix()
	}
	protoBoards := make([]*v1.DeviceBoard, 0, len(d.Boards))
	for _, b := range d.Boards {
		protoBoards = append(protoBoards, &v1.DeviceBoard{
			Slot:         int32(b.Slot),
			Subslot:      int32(b.Subslot),
			Name:         b.Name,
			Prefix:       b.Prefix,
			PortCount:    int32(b.PortCount),
			StartPort:    int32(b.StartPort),
			UplinkPrefix: b.UplinkPrefix,
			UplinkCount:  int32(b.UplinkCount),
			UplinkStart:  int32(b.UplinkStart),
		})
	}
	return &v1.Device{
		Id:             int64(d.ID),
		Name:           d.Name,
		MgmtIp:         d.MgmtIP,
		SnmpPort:       int32(d.SNMPPort),
		CredentialId:   int64(d.CredentialID),
		Managed:        d.Managed,
		SysName:        d.SysName,
		SysDescr:       d.SysDescr,
		SysOid:         d.SysOID,
		Vendor:         d.Vendor,
		Family:         d.Family,
		Model:          d.Model,
		OsVersion:      d.OSVersion,
		Serial:         d.Serial,
		Role:           d.Role,
		RoleManual:     d.RoleManual,
		Status:         d.Status,
		Site:           d.Site,
		Location:       d.Location,
		Ips:            d.IPs,
		ChassisMac:     d.ChassisMAC,
		CpuUsage:       int32(d.CPUUsage),
		MemUsage:       int32(d.MemUsage),
		Temperature:    int32(d.Temperature),
		StackMembers:   int32(d.StackMembers),
		UptimeSeconds:  d.UptimeSecs,
		LastPollAt:     lastPoll,
		LastError:      d.LastError,
		CreatedAt:      d.CreatedAt.Unix(),
		InterfaceCount: int32(d.InterfaceCount),
		EndpointCount:  int32(d.EndpointCount),
		RackId:         int64(d.RackID),
		RackUStart:     int32(d.RackUStart),
		RackUHeight:    int32(d.RackUHeight),
		RackSide:          d.RackSide,
		Boards:            protoBoards,
		WriteCredentialId: int64(d.WriteCredentialID),
		AgentId:           int64(d.AgentID),
		AgentName:         d.AgentName,
		PoeBudgetW:        int32(d.PoeBudgetW),
		PoeUsedW:          int32(d.PoeUsedW),
		HaRole:            d.HARole,
		HaGroup:           d.HAGroup,
		PingRttMs:         d.PingRttMs,
		PingLossPct:       d.PingLossPct,
		PollPaused:        d.PollPaused,
	}
}
