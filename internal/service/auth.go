package service

import (
	"context"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"google.golang.org/protobuf/types/known/emptypb"
)

type AuthService struct {
	v1.UnimplementedAuthServiceServer
	uc *biz.AuthUsecase
}

func NewAuthService(uc *biz.AuthUsecase) *AuthService {
	return &AuthService{uc: uc}
}

func (s *AuthService) Login(ctx context.Context, req *v1.LoginRequest) (*v1.LoginReply, error) {
	tok, exp, u, err := s.uc.Login(ctx, req.GetUsername(), req.GetPassword())
	if err != nil {
		return nil, err
	}
	return &v1.LoginReply{Token: tok, ExpiresAt: exp, User: toProtoUser(u)}, nil
}

func (s *AuthService) CurrentUser(ctx context.Context, _ *emptypb.Empty) (*v1.CurrentUserReply, error) {
	u, enabled, err := s.uc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	reply := &v1.CurrentUserReply{AuthEnabled: enabled}
	if u != nil {
		reply.User = toProtoUser(u)
	}
	return reply, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, req *v1.ChangePasswordRequest) (*emptypb.Empty, error) {
	if err := s.uc.ChangePassword(ctx, req.GetOldPassword(), req.GetNewPassword()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *AuthService) ListUsers(ctx context.Context, _ *emptypb.Empty) (*v1.ListUsersReply, error) {
	users, err := s.uc.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	reply := &v1.ListUsersReply{Items: make([]*v1.User, 0, len(users))}
	for _, u := range users {
		reply.Items = append(reply.Items, toProtoUser(u))
	}
	return reply, nil
}

func (s *AuthService) CreateUser(ctx context.Context, req *v1.CreateUserRequest) (*v1.User, error) {
	u, err := s.uc.CreateUser(ctx, req.GetUsername(), req.GetPassword(), req.GetDisplayName(), req.GetRole(), req.GetAllowedSites())
	if err != nil {
		return nil, err
	}
	return toProtoUser(u), nil
}

func (s *AuthService) UpdateUser(ctx context.Context, req *v1.UpdateUserRequest) (*v1.User, error) {
	u, err := s.uc.UpdateUser(ctx, uint(req.GetId()), req.GetDisplayName(), req.GetRole(), req.GetAllowedSites(), req.GetAllowedSitesSpecified())
	if err != nil {
		return nil, err
	}
	return toProtoUser(u), nil
}

func (s *AuthService) ResetUserPassword(ctx context.Context, req *v1.ResetUserPasswordRequest) (*emptypb.Empty, error) {
	if err := s.uc.ResetUserPassword(ctx, uint(req.GetId()), req.GetNewPassword()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *AuthService) DeleteUser(ctx context.Context, req *v1.DeleteUserRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteUser(ctx, uint(req.GetId())); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *AuthService) IssueSSETicket(ctx context.Context, _ *emptypb.Empty) (*v1.IssueSSETicketReply, error) {
	ticket, exp, err := s.uc.IssueSSETicket(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.IssueSSETicketReply{Ticket: ticket, ExpiresAt: exp}, nil
}

func (s *AuthService) ListAuditLogs(ctx context.Context, req *v1.ListAuditLogsRequest) (*v1.ListAuditLogsReply, error) {
	items, total, err := s.uc.ListAuditLogs(ctx, biz.AuditFilter{
		Username: req.GetUsername(),
		Action:   req.GetAction(),
		Resource: req.GetResource(),
		Keyword:  req.GetKeyword(),
	}, int(req.GetPage()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	reply := &v1.ListAuditLogsReply{
		Total: total,
		Items: make([]*v1.AuditLog, 0, len(items)),
	}
	for _, x := range items {
		reply.Items = append(reply.Items, &v1.AuditLog{
			Id:        int64(x.ID),
			Username:  x.Username,
			Role:      x.Role,
			Action:    x.Action,
			Resource:  x.Resource,
			TargetId:  x.TargetID,
			Detail:    x.Detail,
			ClientIp:  x.ClientIP,
			Status:    x.Status,
			CreatedAt: x.CreatedAt.Unix(),
		})
	}
	return reply, nil
}

func (s *AuthService) GetOIDCConfig(ctx context.Context, _ *emptypb.Empty) (*v1.OIDCConfigReply, error) {
	info, err := s.uc.GetOIDCConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.OIDCConfigReply{
		Enabled:      info.Enabled,
		ProviderName: info.ProviderName,
		AuthorizeUrl: info.AuthorizeURL,
		State:        info.State,
		MockMode:     info.MockMode,
	}, nil
}

func (s *AuthService) OIDCCallback(ctx context.Context, req *v1.OIDCCallbackRequest) (*v1.LoginReply, error) {
	tok, exp, u, err := s.uc.OIDCCallback(ctx, req.GetCode(), req.GetState(), req.GetMockUsername(), req.GetMockDisplayName())
	if err != nil {
		return nil, err
	}
	return &v1.LoginReply{Token: tok, ExpiresAt: exp, User: toProtoUser(u)}, nil
}

func toProtoUser(u *biz.User) *v1.User {
	src := u.AuthSource
	if src == "" {
		src = "local"
	}
	return &v1.User{
		Id:           int64(u.ID),
		Username:     u.Username,
		DisplayName:  u.DisplayName,
		Role:         u.Role,
		CreatedAt:    u.CreatedAt.Unix(),
		AllowedSites: u.AllowedSites,
		AuthSource:   src,
	}
}
