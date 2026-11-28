package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type DashboardService struct {
	v1.UnimplementedDashboardServiceServer
	uc *biz.DashboardUsecase
}

func NewDashboardService(uc *biz.DashboardUsecase) *DashboardService {
	return &DashboardService{uc: uc}
}

func (s *DashboardService) GetDashboard(ctx context.Context, _ *emptypb.Empty) (*v1.Dashboard, error) {
	st, err := s.uc.Get(ctx)
	if err != nil {
		return nil, err
	}
	reply := &v1.Dashboard{
		DevicesTotal:       st.DevicesTotal,
		DevicesOnline:      st.DevicesOnline,
		DevicesOffline:     st.DevicesOffline,
		DevicesUnmanaged:   st.DevicesUnmanaged,
		LinksTotal:         st.LinksTotal,
		LinksDown:          st.LinksDown,
		LinksStale:         st.LinksStale,
		EndpointsTotal:     st.EndpointsTotal,
		EndpointsOnline:    st.EndpointsOnline,
		EndpointsNew_24H:   st.EndpointsNew24h,
		EndpointsUntrusted: st.EndpointsUntrust,
		DevicesByRole:      make([]*v1.KV, 0, len(st.DevicesByRole)),
		EndpointsByType:    make([]*v1.KV, 0, len(st.EndpointsByType)),
		RecentEvents:       make([]*v1.EndpointEvent, 0, len(st.RecentEvents)),
		HotInterfaces:      make([]*v1.HotInterface, 0, len(st.HotInterfaces)),
	}
	for _, kv := range st.DevicesByRole {
		reply.DevicesByRole = append(reply.DevicesByRole, &v1.KV{Name: kv.Name, Value: kv.Value})
	}
	for _, kv := range st.EndpointsByType {
		reply.EndpointsByType = append(reply.EndpointsByType, &v1.KV{Name: kv.Name, Value: kv.Value})
	}
	for _, ev := range st.RecentEvents {
		reply.RecentEvents = append(reply.RecentEvents, toProtoEvent(ev))
	}
	for _, hi := range st.HotInterfaces {
		reply.HotInterfaces = append(reply.HotInterfaces, &v1.HotInterface{
			DeviceId:       int64(hi.DeviceID),
			DeviceName:     hi.DeviceName,
			DeviceIp:       hi.DeviceIP,
			IfIndex:        int32(hi.IfIndex),
			IfName:         hi.IfName,
			Kind:           hi.Kind,
			SpeedMbps:      hi.SpeedMbps,
			InBps:          hi.InBps,
			OutBps:         hi.OutBps,
			TotalBps:       hi.TotalBps,
			UtilizationPct: hi.UtilizationPct,
			InErrors:       hi.InErrors,
			OutErrors:      hi.OutErrors,
			PeerKind:       hi.PeerKind,
			PeerName:       hi.PeerName,
			PeerPort:       hi.PeerPort,
			PeerId:         int64(hi.PeerID),
			Level:          hi.Level,
		})
	}
	return reply, nil
}
