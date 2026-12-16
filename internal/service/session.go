package service

import (
	"context"
	"fmt"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type SessionService struct {
	v1.UnimplementedSessionServiceServer
	uc *biz.SessionUsecase
}

func NewSessionService(uc *biz.SessionUsecase) *SessionService {
	return &SessionService{uc: uc}
}

func (s *SessionService) CreateSession(ctx context.Context, req *v1.CreateSessionRequest) (*v1.CreateSessionReply, error) {
	t, err := s.uc.CreateSession(ctx, biz.CreateSessionInput{
		AssetID:   uint(req.GetAssetId()),
		Protocol:  req.GetProtocol(),
		Port:      int(req.GetPort()),
		AccountID: uint(req.GetAccountId()),
		Username:  req.GetUsername(),
		Password:  req.GetPassword(),
		Cols:      int(req.GetCols()),
		Rows:      int(req.GetRows()),
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateSessionReply{
		SessionId: t.SessionID,
		Ticket:    t.Ticket,
		WsPath:    fmt.Sprintf("/api/v1/ws/term/%s", t.Ticket),
		ExpiresAt: t.ExpiresAt.Unix(),
	}, nil
}

func (s *SessionService) ListSessions(ctx context.Context, req *v1.ListSessionsRequest) (*v1.ListSessionsReply, error) {
	items, total, err := s.uc.List(ctx, biz.SessionFilter{
		Status:   req.GetStatus(),
		AssetID:  uint(req.GetAssetId()),
		Username: req.GetUsername(),
		Protocol: req.GetProtocol(),
	}, int(req.GetPage()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListSessionsReply{
		Items:       make([]*v1.BastionSession, 0, len(items)),
		Total:       total,
		ActiveCount: int32(s.uc.ActiveCount()),
	}
	for _, it := range items {
		out.Items = append(out.Items, toProtoSession(it))
	}
	return out, nil
}

func (s *SessionService) GetSession(ctx context.Context, req *v1.GetSessionRequest) (*v1.BastionSession, error) {
	it, err := s.uc.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return toProtoSession(it), nil
}

func (s *SessionService) TerminateSession(ctx context.Context, req *v1.TerminateSessionRequest) (*emptypb.Empty, error) {
	if err := s.uc.Terminate(ctx, req.GetId(), req.GetReason()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func toProtoSession(s *biz.BastionSession) *v1.BastionSession {
	var endedAt int64
	if s.EndedAt != nil {
		endedAt = s.EndedAt.Unix()
	}
	return &v1.BastionSession{
		Id:              s.ID,
		Username:        s.Username,
		Role:            s.Role,
		AssetId:         int64(s.AssetID),
		AssetName:       s.AssetName,
		AssetAddress:    s.AssetAddress,
		AccountName:     s.AccountName,
		RemoteUsername:  s.RemoteUsername,
		Protocol:        s.Protocol,
		Port:            int32(s.Port),
		ClientIp:        s.ClientIP,
		Status:          s.Status,
		CloseReason:     s.CloseReason,
		HasRecording:    s.RecordingPath != "" && s.RecordingSize > 0,
		RecordingSize:   s.RecordingSize,
		RecordingSha256: s.RecordingSHA256,
		StartedAt:       s.StartedAt.Unix(),
		EndedAt:         endedAt,
	}
}
