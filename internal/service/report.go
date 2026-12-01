package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type ReportService struct {
	v1.UnimplementedReportServiceServer
	uc *biz.ReportUsecase
}

func NewReportService(uc *biz.ReportUsecase) *ReportService {
	return &ReportService{uc: uc}
}

func (s *ReportService) ListReports(ctx context.Context, req *v1.ListReportsRequest) (*v1.ListReportsReply, error) {
	items, total, err := s.uc.List(ctx, req.GetSite(), int(req.GetPage()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*v1.InspectionReport, 0, len(items))
	for _, r := range items {
		out = append(out, toProtoReport(r))
	}
	return &v1.ListReportsReply{Items: out, Total: total}, nil
}

func (s *ReportService) GenerateReport(ctx context.Context, req *v1.GenerateReportRequest) (*v1.InspectionReport, error) {
	by := "system"
	if c, ok := biz.ClaimsFromContext(ctx); ok && c.Username != "" {
		by = c.Username
	}
	r, err := s.uc.Generate(ctx, req.GetTitle(), req.GetSite(), req.GetPeriod(), by)
	if err != nil {
		return nil, err
	}
	return toProtoReport(r), nil
}

func (s *ReportService) GetReport(ctx context.Context, req *v1.GetReportRequest) (*v1.InspectionReport, error) {
	r, err := s.uc.Get(ctx, uint(req.GetId()))
	if err != nil {
		return nil, err
	}
	return toProtoReport(r), nil
}

func (s *ReportService) DeleteReport(ctx context.Context, req *v1.DeleteReportRequest) (*emptypb.Empty, error) {
	if err := s.uc.Delete(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func toProtoReport(r *biz.InspectionReport) *v1.InspectionReport {
	if r == nil {
		return nil
	}
	risks := make([]*v1.ReportRiskItem, 0, len(r.Risks))
	for _, rk := range r.Risks {
		risks = append(risks, &v1.ReportRiskItem{
			Category:   rk.Category,
			Severity:   rk.Severity,
			Target:     rk.Target,
			Detail:     rk.Detail,
			Suggestion: rk.Suggestion,
		})
	}
	topIfs := make([]*v1.HotInterface, 0, len(r.TopInterfaces))
	for _, h := range r.TopInterfaces {
		topIfs = append(topIfs, &v1.HotInterface{
			DeviceId:       int64(h.DeviceID),
			DeviceName:     h.DeviceName,
			DeviceIp:       h.DeviceIP,
			IfIndex:        int32(h.IfIndex),
			IfName:         h.IfName,
			Kind:           h.Kind,
			SpeedMbps:      h.SpeedMbps,
			InBps:          h.InBps,
			OutBps:         h.OutBps,
			TotalBps:       h.TotalBps,
			UtilizationPct: h.UtilizationPct,
			InErrors:       h.InErrors,
			OutErrors:      h.OutErrors,
			PeerKind:       h.PeerKind,
			PeerName:       h.PeerName,
			PeerPort:       h.PeerPort,
			PeerId:         int64(h.PeerID),
			Level:          h.Level,
		})
	}
	return &v1.InspectionReport{
		Id:                int64(r.ID),
		Title:             r.Title,
		Site:              r.Site,
		Period:            r.Period,
		HealthScore:       int32(r.HealthScore),
		Summary:           r.Summary,
		DevicesTotal:      r.DevicesTotal,
		DevicesOnline:     r.DevicesOnline,
		DevicesOffline:    r.DevicesOffline,
		EndpointsTotal:    r.EndpointsTotal,
		EndpointsOnline:   r.EndpointsOnline,
		OpenAlerts:        r.OpenAlerts,
		CriticalAlerts:    r.CriticalAlerts,
		IpConflicts:       r.IPConflicts,
		BindingViolations: r.BindingViolations,
		OpticalWarnings:   r.OpticalWarnings,
		BackupChanges_7D:  r.BackupChanges7d,
		Risks:             risks,
		TopInterfaces:     topIfs,
		ContentMarkdown:   r.ContentMarkdown,
		CreatedBy:         r.CreatedBy,
		CreatedAt:         r.CreatedAt.Unix(),
	}
}
