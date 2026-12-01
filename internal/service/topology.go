package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type TopologyService struct {
	v1.UnimplementedTopologyServiceServer
	uc   *biz.TopologyUsecase
	poll *biz.PollUsecase
}

func NewTopologyService(uc *biz.TopologyUsecase, poll *biz.PollUsecase) *TopologyService {
	return &TopologyService{uc: uc, poll: poll}
}

func (s *TopologyService) GetTopology(ctx context.Context, req *v1.GetTopologyRequest) (*v1.Topology, error) {
	expand := make([]uint, 0, len(req.GetExpandDeviceIds()))
	for _, id := range req.GetExpandDeviceIds() {
		expand = append(expand, uint(id))
	}
	t, err := s.uc.Get(ctx, expand, req.GetIncludeAllEndpoints(), req.GetSite())
	if err != nil {
		return nil, err
	}
	reply := &v1.Topology{
		Nodes: make([]*v1.TopoNode, 0, len(t.Nodes)),
		Links: make([]*v1.TopoLink, 0, len(t.Links)),
	}
	for _, n := range t.Nodes {
		reply.Nodes = append(reply.Nodes, &v1.TopoNode{
			Id:            n.ID,
			Kind:          n.Kind,
			RefId:         int64(n.RefID),
			Name:          n.Name,
			Ip:            n.IP,
			Role:          n.Role,
			Family:        n.Family,
			Status:        n.Status,
			Vendor:        n.Vendor,
			Model:         n.Model,
			Type:          n.Type,
			Managed:       n.Managed,
			EndpointCount: int32(n.EndpointCount),
			PosX:          n.PosX,
			PosY:          n.PosY,
			HasPos:        n.HasPos,
		})
	}
	for _, l := range t.Links {
		reply.Links = append(reply.Links, &v1.TopoLink{
			Id:             l.ID,
			Source:         l.Source,
			Target:         l.Target,
			SourcePort:     l.SourcePort,
			TargetPort:     l.TargetPort,
			Kind:           l.Kind,
			Confidence:     l.Confidence,
			Status:         l.Status,
			Members:        l.Members,
			InBps:          l.InBps,
			OutBps:         l.OutBps,
			UtilizationPct: l.UtilizationPct,
			Manual:         l.Manual,
			RawId:          int64(l.RawID),
			StpState:       l.STPState,
			Note:           l.Note,
		})
	}
	return reply, nil
}

func (s *TopologyService) Rebuild(ctx context.Context, _ *emptypb.Empty) (*emptypb.Empty, error) {
	if err := s.poll.Refresh(ctx); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *TopologyService) TracePath(ctx context.Context, req *v1.TracePathRequest) (*v1.TracePathReply, error) {
	res, err := s.uc.TracePath(ctx, req.GetSource(), req.GetTarget())
	if err != nil {
		return nil, err
	}
	reply := &v1.TracePathReply{
		Found: res.Found, Message: res.Message, NodeIds: res.NodeIDs, LinkIds: res.LinkIDs,
		Hops: make([]*v1.PathHop, 0, len(res.Hops)),
	}
	for _, h := range res.Hops {
		reply.Hops = append(reply.Hops, &v1.PathHop{
			NodeId: h.NodeID, Kind: h.Kind, Name: h.Name, Ip: h.IP, Role: h.Role,
			InPort: h.InPort, OutPort: h.OutPort, LinkId: h.LinkID,
		})
	}
	return reply, nil
}

func (s *TopologyService) SaveLayout(ctx context.Context, req *v1.SaveLayoutRequest) (*emptypb.Empty, error) {
	pos := make([]biz.NodePos, 0, len(req.GetPositions()))
	for _, p := range req.GetPositions() {
		pos = append(pos, biz.NodePos{DeviceID: uint(p.GetDeviceId()), X: p.GetX(), Y: p.GetY()})
	}
	if err := s.uc.SaveLayout(ctx, req.GetSite(), pos); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *TopologyService) ResetLayout(ctx context.Context, req *v1.ResetLayoutRequest) (*emptypb.Empty, error) {
	if err := s.uc.ResetLayout(ctx, req.GetSite()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *TopologyService) CreateManualLink(ctx context.Context, req *v1.CreateManualLinkRequest) (*v1.TopoLink, error) {
	l, err := s.uc.CreateManualLink(ctx, &biz.Link{
		ADeviceID: uint(req.GetADeviceId()),
		AIfIndex:  int(req.GetAIfIndex()),
		AIfName:   req.GetAIfName(),
		BDeviceID: uint(req.GetBDeviceId()),
		BIfIndex:  int(req.GetBIfIndex()),
		BIfName:   req.GetBIfName(),
		Kind:      req.GetKind(),
		Status:    req.GetStatus(),
		Note:      req.GetNote(),
	})
	if err != nil {
		return nil, err
	}
	return &v1.TopoLink{
		Id:         "l" + formatUint(l.ID),
		Source:     "d" + formatUint(l.ADeviceID),
		Target:     "d" + formatUint(l.BDeviceID),
		SourcePort: l.AIfName,
		TargetPort: l.BIfName,
		Kind:       l.Kind,
		Confidence: l.Confidence,
		Status:     l.Status,
		Manual:     l.Manual,
		RawId:      int64(l.ID),
		StpState:   l.STPState,
		Note:       l.Note,
	}, nil
}

func (s *TopologyService) DeleteManualLink(ctx context.Context, req *v1.DeleteManualLinkRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteManualLink(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *TopologyService) CreateTopologySnapshot(ctx context.Context, req *v1.CreateTopologySnapshotRequest) (*v1.TopologySnapshot, error) {
	by := "system"
	if c, ok := biz.ClaimsFromContext(ctx); ok && c.Username != "" {
		by = c.Username
	}
	snap, err := s.uc.CreateSnapshot(ctx, req.GetName(), req.GetSite(), by)
	if err != nil {
		return nil, err
	}
	return toProtoTopologySnapshot(snap), nil
}

func (s *TopologyService) ListTopologySnapshots(ctx context.Context, req *v1.ListTopologySnapshotsRequest) (*v1.ListTopologySnapshotsReply, error) {
	items, err := s.uc.ListSnapshots(ctx, req.GetSite(), int(req.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := make([]*v1.TopologySnapshot, 0, len(items))
	for _, it := range items {
		out = append(out, toProtoTopologySnapshot(it))
	}
	return &v1.ListTopologySnapshotsReply{Items: out}, nil
}

func (s *TopologyService) DeleteTopologySnapshot(ctx context.Context, req *v1.DeleteTopologySnapshotRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteSnapshot(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *TopologyService) DiffTopologySnapshots(ctx context.Context, req *v1.DiffTopologySnapshotsRequest) (*v1.DiffTopologySnapshotsReply, error) {
	diff, err := s.uc.DiffSnapshots(ctx, uint(req.GetFromId()), uint(req.GetToId()), req.GetSite())
	if err != nil {
		return nil, err
	}
	items := make([]*v1.TopologyDiffItem, 0, len(diff.Items))
	for _, it := range diff.Items {
		items = append(items, &v1.TopologyDiffItem{
			Change:     it.Change,
			TargetType: it.TargetType,
			Key:        it.Key,
			Name:       it.Name,
			Before:     it.Before,
			After:      it.After,
		})
	}
	return &v1.DiffTopologySnapshotsReply{
		From:         toProtoTopologySnapshot(diff.From),
		To:           toProtoTopologySnapshot(diff.To),
		AddedNodes:   int32(diff.AddedNodes),
		RemovedNodes: int32(diff.RemovedNodes),
		ChangedNodes: int32(diff.ChangedNodes),
		AddedLinks:   int32(diff.AddedLinks),
		RemovedLinks: int32(diff.RemovedLinks),
		ChangedLinks: int32(diff.ChangedLinks),
		Items:        items,
	}, nil
}

func toProtoTopologySnapshot(s *biz.TopologySnapshot) *v1.TopologySnapshot {
	if s == nil {
		return nil
	}
	return &v1.TopologySnapshot{
		Id:        int64(s.ID),
		Name:      s.Name,
		Site:      s.Site,
		NodeCount: int32(s.NodeCount),
		LinkCount: int32(s.LinkCount),
		CreatedBy: s.CreatedBy,
		CreatedAt: s.CreatedAt.Unix(),
	}
}

func formatUint(v uint) string {
	return fmtUint(v)
}

func fmtUint(v uint) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
