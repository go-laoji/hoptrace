package service

import (
	"context"
	"strings"
	"time"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"github.com/go-kratos/kratos/v3/transport"
	"google.golang.org/protobuf/types/known/emptypb"
)

type AgentService struct {
	v1.UnimplementedAgentServiceServer
	uc *biz.AgentUsecase
}

func NewAgentService(uc *biz.AgentUsecase) *AgentService {
	return &AgentService{uc: uc}
}

func extractAgentToken(ctx context.Context) string {
	tr, ok := transport.FromServerContext(ctx)
	if !ok {
		return ""
	}
	if tok := strings.TrimSpace(tr.RequestHeader().Get("x-agent-token")); tok != "" {
		return tok
	}
	if tok := strings.TrimSpace(tr.RequestHeader().Get("X-Agent-Token")); tok != "" {
		return tok
	}
	if auth := strings.TrimSpace(tr.RequestHeader().Get("Authorization")); strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	return ""
}

func (s *AgentService) ListAgents(ctx context.Context, req *v1.ListAgentsRequest) (*v1.ListAgentsReply, error) {
	items, err := s.uc.List(ctx, biz.AgentFilter{
		Site:    req.GetSite(),
		Status:  req.GetStatus(),
		Keyword: req.GetKeyword(),
	})
	if err != nil {
		return nil, err
	}
	reply := &v1.ListAgentsReply{Items: make([]*v1.Agent, 0, len(items))}
	for _, a := range items {
		reply.Items = append(reply.Items, toProtoAgent(a))
	}
	return reply, nil
}

func (s *AgentService) CreateAgent(ctx context.Context, req *v1.CreateAgentRequest) (*v1.CreateAgentReply, error) {
	ag, tok, err := s.uc.Create(ctx, req.GetName(), req.GetSite(), req.GetDescription())
	if err != nil {
		return nil, err
	}
	return &v1.CreateAgentReply{Agent: toProtoAgent(ag), Token: tok}, nil
}

func (s *AgentService) UpdateAgent(ctx context.Context, req *v1.UpdateAgentRequest) (*v1.Agent, error) {
	ag, err := s.uc.Update(ctx, uint(req.GetId()), req.GetName(), req.GetSite(), req.GetDescription(), req.GetEnabled(), req.GetEnabledSpecified())
	if err != nil {
		return nil, err
	}
	return toProtoAgent(ag), nil
}

func (s *AgentService) RotateAgentToken(ctx context.Context, req *v1.RotateAgentTokenRequest) (*v1.CreateAgentReply, error) {
	ag, tok, err := s.uc.RotateToken(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &v1.CreateAgentReply{Agent: toProtoAgent(ag), Token: tok}, nil
}

func (s *AgentService) DeleteAgent(ctx context.Context, req *v1.DeleteAgentRequest) (*emptypb.Empty, error) {
	if err := s.uc.Delete(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *AgentService) ListAgentTasks(ctx context.Context, req *v1.ListAgentTasksRequest) (*v1.ListAgentTasksReply, error) {
	tasks, names, err := s.uc.ListTasks(ctx, uint(req.GetAgentId()), req.GetStatus(), int(req.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := make([]*v1.AgentTaskRecord, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, &v1.AgentTaskRecord{
			Id:        int64(t.ID),
			AgentId:   int64(t.AgentID),
			AgentName: names[t.AgentID],
			Kind:      t.Kind,
			DeviceId:  int64(t.DeviceID),
			DeviceIp:  t.MgmtIP,
			Status:    t.Status,
			CreatedAt: t.CreatedAt.Unix(),
		})
	}
	return &v1.ListAgentTasksReply{Items: out}, nil
}

func (s *AgentService) Heartbeat(ctx context.Context, req *v1.AgentHeartbeatRequest) (*v1.AgentHeartbeatReply, error) {
	ag, pollSec, err := s.uc.Heartbeat(ctx, extractAgentToken(ctx), req.GetVersion(), req.GetHostname(), req.GetIp())
	if err != nil {
		return nil, err
	}
	return &v1.AgentHeartbeatReply{
		AgentId:         int64(ag.ID),
		Name:            ag.Name,
		Site:            ag.Site,
		PollIntervalSec: int32(pollSec),
		ServerTime:      time.Now().Unix(),
	}, nil
}

func (s *AgentService) PullTasks(ctx context.Context, req *v1.PullAgentTasksRequest) (*v1.PullAgentTasksReply, error) {
	tasks, err := s.uc.PullTasks(ctx, extractAgentToken(ctx), int(req.GetMaxTasks()))
	if err != nil {
		return nil, err
	}
	reply := &v1.PullAgentTasksReply{Tasks: make([]*v1.AgentTask, 0, len(tasks))}
	for _, t := range tasks {
		pt := &v1.AgentTask{
			Id:            int64(t.ID),
			Kind:          t.Kind,
			DeviceId:      int64(t.DeviceID),
			MgmtIp:        t.MgmtIP,
			SnmpPort:      int32(t.SNMPPort),
			Vendor:        t.Vendor,
			Family:        t.Family,
			RefId:         int64(t.RefID),
			ControlAction: t.ControlAction,
			IfIndex:       int32(t.IfIndex),
			IfName:        t.IfName,
			ParamValue:    t.ParamValue,
			Protocol:      t.Protocol,
			Commands:      t.Commands,
		}
		if t.SNMPCred != nil {
			pt.SnmpCred = &v1.AgentSNMPCredential{
				Version:      t.SNMPCred.Version,
				Community:    t.SNMPCred.Community,
				Username:     t.SNMPCred.Username,
				AuthProtocol: t.SNMPCred.AuthProtocol,
				AuthPassword: t.SNMPCred.AuthPassword,
				PrivProtocol: t.SNMPCred.PrivProtocol,
				PrivPassword: t.SNMPCred.PrivPassword,
				Port:         int32(t.SNMPCred.Port),
			}
		}
		if t.WriteCred != nil {
			pt.WriteCred = &v1.AgentWriteCredential{
				Protocol:       t.WriteCred.Protocol,
				Username:       t.WriteCred.Username,
				Password:       t.WriteCred.Password,
				Port:           int32(t.WriteCred.Port),
				PrivateKey:     t.WriteCred.PrivateKey,
				EnablePassword: t.WriteCred.EnablePassword,
			}
		}
		reply.Tasks = append(reply.Tasks, pt)
	}
	return reply, nil
}

func (s *AgentService) ReportSnapshots(ctx context.Context, req *v1.ReportAgentSnapshotsRequest) (*v1.ReportAgentSnapshotsReply, error) {
	items := make([]biz.AgentSnapshotReport, 0, len(req.GetItems()))
	for _, it := range req.GetItems() {
		items = append(items, biz.AgentSnapshotReport{
			TaskID:       uint(it.GetTaskId()),
			DeviceID:     uint(it.GetDeviceId()),
			MgmtIP:       it.GetMgmtIp(),
			Error:        it.GetError(),
			PingRttMs:    it.GetPingRttMs(),
			PingLossPct:  it.GetPingLossPct(),
			SnapshotJSON: it.GetSnapshotJson(),
		})
	}
	n, err := s.uc.ReportSnapshots(ctx, extractAgentToken(ctx), items)
	if err != nil {
		return nil, err
	}
	return &v1.ReportAgentSnapshotsReply{Accepted: int32(n)}, nil
}

func (s *AgentService) ReportTaskResult(ctx context.Context, req *v1.ReportAgentTaskResultRequest) (*emptypb.Empty, error) {
	if err := s.uc.ReportTaskResult(ctx, extractAgentToken(ctx), uint(req.GetTaskId()), req.GetOk(), req.GetOutput(), req.GetError()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *AgentService) ReportEvents(ctx context.Context, req *v1.ReportAgentEventsRequest) (*emptypb.Empty, error) {
	traps := make([]biz.AgentTrapReport, 0, len(req.GetTraps()))
	for _, tr := range req.GetTraps() {
		traps = append(traps, biz.AgentTrapReport{
			SourceIP:   tr.GetSourceIp(),
			TrapOID:    tr.GetTrapOid(),
			IfIndex:    int(tr.GetIfIndex()),
			Detail:     tr.GetDetail(),
			ReceivedAt: time.Unix(tr.GetReceivedAt(), 0),
		})
	}
	syslogs := make([]biz.AgentSyslogReport, 0, len(req.GetSyslogs()))
	for _, sl := range req.GetSyslogs() {
		syslogs = append(syslogs, biz.AgentSyslogReport{
			SourceIP:   sl.GetSourceIp(),
			RawMessage: sl.GetRawMessage(),
			ReceivedAt: time.Unix(sl.GetReceivedAt(), 0),
		})
	}
	if err := s.uc.ReportEvents(ctx, extractAgentToken(ctx), traps, syslogs); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func toProtoAgent(a *biz.Agent) *v1.Agent {
	var hb int64
	if a.LastHeartbeatAt != nil {
		hb = a.LastHeartbeatAt.Unix()
	}
	return &v1.Agent{
		Id:              int64(a.ID),
		Name:            a.Name,
		Site:            a.Site,
		Description:     a.Description,
		Status:          a.Status,
		Version:         a.Version,
		Hostname:        a.Hostname,
		Ip:              a.IP,
		DeviceCount:     int32(a.DeviceCount),
		PendingTasks:    int32(a.PendingTasks),
		LastHeartbeatAt: hb,
		CreatedAt:       a.CreatedAt.Unix(),
		Enabled:         a.Enabled,
	}
}
