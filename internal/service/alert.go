package service

import (
	"context"
	"time"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type AlertService struct {
	v1.UnimplementedAlertServiceServer
	uc *biz.AlertUsecase
}

func NewAlertService(uc *biz.AlertUsecase) *AlertService { return &AlertService{uc: uc} }

func (s *AlertService) ListAlerts(ctx context.Context, req *v1.ListAlertsRequest) (*v1.ListAlertsReply, error) {
	items, total, err := s.uc.ListAlerts(ctx, biz.AlertFilter{
		Status:            req.GetStatus(),
		Severity:          req.GetSeverity(),
		Kind:              req.GetKind(),
		Site:              req.GetSite(),
		IncludeSuppressed: req.GetIncludeSuppressed(),
	}, int(req.GetPage()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListAlertsReply{Total: total, Items: make([]*v1.Alert, 0, len(items))}
	for _, a := range items {
		reply.Items = append(reply.Items, toProtoAlert(a))
	}
	return reply, nil
}

func (s *AlertService) AckAlert(ctx context.Context, req *v1.AckAlertRequest) (*v1.Alert, error) {
	a, err := s.uc.Ack(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return toProtoAlert(a), nil
}

func (s *AlertService) ResolveAlert(ctx context.Context, req *v1.ResolveAlertRequest) (*v1.Alert, error) {
	a, err := s.uc.Resolve(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return toProtoAlert(a), nil
}

func (s *AlertService) ListChannels(ctx context.Context, _ *emptypb.Empty) (*v1.ListChannelsReply, error) {
	items, err := s.uc.ListChannels(ctx)
	if err != nil {
		return nil, err
	}
	reply := &v1.ListChannelsReply{Items: make([]*v1.AlertChannel, 0, len(items))}
	for _, c := range items {
		reply.Items = append(reply.Items, toProtoChannel(c))
	}
	return reply, nil
}

func (s *AlertService) SaveChannel(ctx context.Context, req *v1.SaveChannelRequest) (*v1.AlertChannel, error) {
	c, err := s.uc.SaveChannel(ctx, &biz.AlertChannel{
		ID:           uint(req.GetId()),
		Name:         req.GetName(),
		Kind:         req.GetKind(),
		WebhookURL:   req.GetWebhookUrl(),
		Secret:       req.GetSecret(),
		Enabled:      req.GetEnabled(),
		Kinds:        req.GetKinds(),
		SMTPHost:     req.GetSmtpHost(),
		SMTPPort:     int(req.GetSmtpPort()),
		SMTPUser:     req.GetSmtpUser(),
		SMTPPassword: req.GetSmtpPassword(),
		SMTPFrom:     req.GetSmtpFrom(),
		SMTPTo:       req.GetSmtpTo(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoChannel(c), nil
}

func (s *AlertService) DeleteChannel(ctx context.Context, req *v1.DeleteChannelRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteChannel(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *AlertService) TestChannel(ctx context.Context, req *v1.TestChannelRequest) (*v1.TestChannelReply, error) {
	ok, detail, err := s.uc.TestChannel(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &v1.TestChannelReply{Ok: ok, Detail: detail}, nil
}

func (s *AlertService) ListSyslogs(ctx context.Context, req *v1.ListSyslogsRequest) (*v1.ListSyslogsReply, error) {
	items, total, err := s.uc.ListSyslogs(ctx, biz.SyslogFilter{
		Keyword: req.GetKeyword(), SourceIP: req.GetSourceIp(), MaxSeverity: int(req.GetMaxSeverity()),
	}, int(req.GetPage()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListSyslogsReply{Total: total, Items: make([]*v1.SyslogEntry, 0, len(items))}
	for _, e := range items {
		reply.Items = append(reply.Items, &v1.SyslogEntry{
			Id: int64(e.ID), SourceIp: e.SourceIP, DeviceId: int64(e.DeviceID), DeviceName: e.DeviceName,
			Severity: int32(e.Severity), Facility: e.Facility, Tag: e.Tag, Message: e.Message,
			ReceivedAt: e.ReceivedAt.Unix(),
		})
	}
	return reply, nil
}

func (s *AlertService) ListMaintenanceWindows(ctx context.Context, _ *emptypb.Empty) (*v1.ListMaintenanceWindowsReply, error) {
	items, err := s.uc.ListMaintenanceWindows(ctx)
	if err != nil {
		return nil, err
	}
	reply := &v1.ListMaintenanceWindowsReply{Items: make([]*v1.MaintenanceWindow, 0, len(items))}
	for _, w := range items {
		reply.Items = append(reply.Items, toProtoMaintenanceWindow(w))
	}
	return reply, nil
}

func (s *AlertService) SaveMaintenanceWindow(ctx context.Context, req *v1.SaveMaintenanceWindowRequest) (*v1.MaintenanceWindow, error) {
	ids := make([]uint, 0, len(req.GetDeviceIds()))
	for _, id := range req.GetDeviceIds() {
		if id > 0 {
			ids = append(ids, uint(id))
		}
	}
	w, err := s.uc.SaveMaintenanceWindow(ctx, &biz.MaintenanceWindow{
		ID:        uint(req.GetId()),
		Name:      req.GetName(),
		Site:      req.GetSite(),
		DeviceIDs: ids,
		StartsAt:  time.Unix(req.GetStartsAt(), 0),
		EndsAt:    time.Unix(req.GetEndsAt(), 0),
		Reason:    req.GetReason(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoMaintenanceWindow(w), nil
}

func (s *AlertService) DeleteMaintenanceWindow(ctx context.Context, req *v1.DeleteMaintenanceWindowRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteMaintenanceWindow(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func toProtoAlert(a *biz.Alert) *v1.Alert {
	var resAt int64
	if a.ResolvedAt != nil {
		resAt = a.ResolvedAt.Unix()
	}
	return &v1.Alert{
		Id: int64(a.ID), Kind: a.Kind, Severity: a.Severity, Title: a.Title, Message: a.Message,
		TargetKey: a.TargetKey, DeviceId: int64(a.DeviceID), EndpointId: int64(a.EndpointID),
		Status: a.Status, AckedBy: a.AckedBy, CreatedAt: a.CreatedAt.Unix(), UpdatedAt: a.UpdatedAt.Unix(),
		Suppressed: a.Suppressed, SuppressedBy: a.SuppressedBy, ResolvedAt: resAt, Site: a.Site,
	}
}

func toProtoChannel(c *biz.AlertChannel) *v1.AlertChannel {
	return &v1.AlertChannel{
		Id: int64(c.ID), Name: c.Name, Kind: c.Kind, WebhookUrl: c.WebhookURL,
		Enabled: c.Enabled, Kinds: c.Kinds, CreatedAt: c.CreatedAt.Unix(),
		HasSecret: c.Secret != "", SmtpHost: c.SMTPHost, SmtpPort: int32(c.SMTPPort),
		SmtpUser: c.SMTPUser, SmtpFrom: c.SMTPFrom, SmtpTo: c.SMTPTo, HasSmtpPassword: c.SMTPPassword != "",
	}
}

func toProtoMaintenanceWindow(w *biz.MaintenanceWindow) *v1.MaintenanceWindow {
	ids := make([]int64, 0, len(w.DeviceIDs))
	for _, id := range w.DeviceIDs {
		ids = append(ids, int64(id))
	}
	return &v1.MaintenanceWindow{
		Id: int64(w.ID), Name: w.Name, Site: w.Site, DeviceIds: ids,
		StartsAt: w.StartsAt.Unix(), EndsAt: w.EndsAt.Unix(), Reason: w.Reason,
		CreatedBy: w.CreatedBy, Active: w.Active, CreatedAt: w.CreatedAt.Unix(),
	}
}
