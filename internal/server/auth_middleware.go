package server

import (
	"context"
	"net"
	"strings"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

// AuthMiddleware 实现 JWT 鉴权、TokenVersion 实时吊销校验、客户端 IP 提取与基于 Operation 的 RBAC 拦截。
func AuthMiddleware(auth *biz.AuthUsecase) middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if tr, ok := transport.FromServerContext(ctx); ok {
				ctx = biz.WithClientIP(ctx, extractClientIP(ctx, tr))
			}

			// Agent 数据/控制通道使用独立的 X-Agent-Token 鉴权,跳过人类用户 JWT 拦截
			if tr, ok := transport.FromServerContext(ctx); ok {
				op := tr.Operation()
				if isAgentChannelOperation(op) {
					return handler(ctx, req)
				}
			}

			if !auth.Enabled() {
				return handler(biz.WithClaims(ctx, &biz.AuthClaims{
					Username: "local-admin", DisplayName: "网络运维", Role: biz.UserRoleAdmin,
				}), req)
			}

			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return handler(ctx, req)
			}
			op := tr.Operation()
			switch op {
			case v1.OperationAuthServiceLogin,
				v1.OperationAuthServiceGetOIDCConfig,
				v1.OperationAuthServiceOIDCCallback:
				return handler(ctx, req)
			}

			rawAuth := tr.RequestHeader().Get("Authorization")
			var claims *biz.AuthClaims
			if strings.HasPrefix(rawAuth, "Bearer ") {
				if c, err := auth.ValidateToken(ctx, strings.TrimPrefix(rawAuth, "Bearer ")); err == nil {
					claims = c
				}
			}

			// CurrentUser 允许未登录时探测 auth_enabled 状态
			if op == v1.OperationAuthServiceCurrentUser {
				if claims != nil {
					ctx = biz.WithClaims(ctx, claims)
				}
				return handler(ctx, req)
			}

			if claims == nil {
				return nil, biz.ErrUnauthorized
			}
			if !allowed(claims.Role, op) {
				return nil, biz.ErrForbidden
			}
			return handler(biz.WithClaims(ctx, claims), req)
		}
	}
}

func isAgentChannelOperation(op string) bool {
	switch op {
	case v1.OperationAgentServiceHeartbeat,
		v1.OperationAgentServicePullTasks,
		v1.OperationAgentServiceReportSnapshots,
		v1.OperationAgentServiceReportTaskResult,
		v1.OperationAgentServiceReportEvents:
		return true
	default:
		return false
	}
}

func extractClientIP(ctx context.Context, tr transport.Transporter) string {
	if xff := strings.TrimSpace(tr.RequestHeader().Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	if xrip := strings.TrimSpace(tr.RequestHeader().Get("X-Real-Ip")); xrip != "" {
		return xrip
	}
	if r, ok := khttp.RequestFromServerContext(ctx); ok && r != nil {
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			return host
		}
		return r.RemoteAddr
	}
	return ""
}

func allowed(role, op string) bool {
	if role == biz.UserRoleAdmin {
		return true
	}
	// 仅限 admin 执行的高危/管理操作(用户与审计、核心资产删除、凭据/渠道/Agent 修改、管控审批与执行)
	switch op {
	case v1.OperationAuthServiceListUsers,
		v1.OperationAuthServiceCreateUser,
		v1.OperationAuthServiceUpdateUser,
		v1.OperationAuthServiceResetUserPassword,
		v1.OperationAuthServiceDeleteUser,
		v1.OperationAuthServiceListAuditLogs,
		v1.OperationDeviceServiceDeleteDevice,
		v1.OperationSiteServiceDeleteSite,
		v1.OperationRackServiceDeleteRack,
		v1.OperationOfficeServiceDeleteOfficeZone,
		v1.OperationIpamServiceDeleteSubnet,
		v1.OperationCredentialServiceCreateCredential,
		v1.OperationCredentialServiceUpdateCredential,
		v1.OperationCredentialServiceDeleteCredential,
		v1.OperationControlServiceApproveControlAction,
		v1.OperationControlServiceRejectControlAction,
		v1.OperationControlServiceExecuteControlAction,
		v1.OperationControlServiceRollbackControlAction,
		v1.OperationControlServiceSaveWriteCredential,
		v1.OperationControlServiceDeleteWriteCredential,
		v1.OperationAlertServiceSaveChannel,
		v1.OperationAlertServiceDeleteChannel,
		v1.OperationAgentServiceCreateAgent,
		v1.OperationAgentServiceUpdateAgent,
		v1.OperationAgentServiceRotateAgentToken,
		v1.OperationAgentServiceDeleteAgent,
		v1.OperationVaultServiceCreateSecret,
		v1.OperationVaultServiceUpdateSecret,
		v1.OperationVaultServiceDeleteSecret,
		v1.OperationVaultServiceRevealSecret,
		v1.OperationVaultServiceRotateSecret,
		v1.OperationVaultServiceMigrateSNMPCredentials,
		v1.OperationAssetServiceDeleteAsset,
		v1.OperationAssetServiceResetKnownHost,
		v1.OperationSessionServiceTerminateSession:
		return false
	}
	if role == biz.UserRoleOperator {
		return true
	}
	// viewer 仅允许只读非敏感查询、获取 SSE 票据与修改自己密码(禁止查看写凭据列表与通知渠道详情)
	switch op {
	case v1.OperationAuthServiceChangePassword,
		v1.OperationAuthServiceIssueSSETicket,
		v1.OperationDashboardServiceGetDashboard,
		v1.OperationTopologyServiceGetTopology,
		v1.OperationTopologyServiceTracePath,
		v1.OperationTopologyServiceListTopologySnapshots,
		v1.OperationTopologyServiceDiffTopologySnapshots,
		v1.OperationDeviceServiceListDevices,
		v1.OperationDeviceServiceGetDevice,
		v1.OperationDeviceServiceListInterfaces,
		v1.OperationDeviceServiceListInterfaceMetrics,
		v1.OperationDeviceServiceListDeviceMetrics,
		v1.OperationDeviceServiceListDeviceRoutes,
		v1.OperationDeviceServiceListWirelessAPs,
		v1.OperationEndpointServiceListEndpoints,
		v1.OperationEndpointServiceGetEndpoint,
		v1.OperationEndpointServiceListEvents,
		v1.OperationDiscoveryServiceListJobs,
		v1.OperationDiscoveryServiceGetJob,
		v1.OperationCredentialServiceListCredentials,
		v1.OperationControlServiceListControlActions,
		v1.OperationAlertServiceListAlerts,
		v1.OperationAlertServiceListSyslogs,
		v1.OperationAlertServiceListMaintenanceWindows,
		v1.OperationSiteServiceListSites,
		v1.OperationSiteServiceGetSite,
		v1.OperationRackServiceListRacks,
		v1.OperationRackServiceGetRack,
		v1.OperationRackServiceGetRackScene,
		v1.OperationOfficeServiceListOfficeZones,
		v1.OperationOfficeServiceGetOfficeScene,
		v1.OperationIpamServiceListSubnets,
		v1.OperationIpamServiceGetSubnetDetail,
		v1.OperationIpamServiceListAnomalies,
		v1.OperationIpamServiceListIpReservations,
		v1.OperationIpamServiceListIpBindings,
		v1.OperationIpamServiceGetIpHistory,
		v1.OperationBackupServiceListBackups,
		v1.OperationBackupServiceGetBackup,
		v1.OperationBackupServiceDiffBackups,
		v1.OperationAgentServiceListAgents,
		v1.OperationReportServiceListReports,
		v1.OperationReportServiceGetReport,
		v1.OperationAssetServiceListAssets,
		v1.OperationAssetServiceGetAsset,
		v1.OperationSessionServiceListSessions,
		v1.OperationSessionServiceGetSession:
		return true
	default:
		return false
	}
}
