package server

import (
	"testing"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"
)

func TestRBACMatrix(t *testing.T) {
	// operator 不能删除核心资产或篡改凭据/通知渠道/审批工单
	forbiddenForOperator := []string{
		v1.OperationDeviceServiceDeleteDevice,
		v1.OperationSiteServiceDeleteSite,
		v1.OperationRackServiceDeleteRack,
		v1.OperationCredentialServiceCreateCredential,
		v1.OperationCredentialServiceDeleteCredential,
		v1.OperationControlServiceSaveWriteCredential,
		v1.OperationControlServiceApproveControlAction,
		v1.OperationAlertServiceSaveChannel,
		v1.OperationAuthServiceListAuditLogs,
		v1.OperationAgentServiceCreateAgent,
	}
	for _, op := range forbiddenForOperator {
		if allowed(biz.UserRoleOperator, op) {
			t.Fatalf("expected operator to be forbidden on %s", op)
		}
		if !allowed(biz.UserRoleAdmin, op) {
			t.Fatalf("expected admin to be allowed on %s", op)
		}
	}

	// viewer 不能读取写凭据列表或通知渠道配置, 但可读取设备/拓扑/告警并换取 SSE 票据
	if allowed(biz.UserRoleViewer, v1.OperationControlServiceListWriteCredentials) {
		t.Fatal("viewer must not access write credentials list")
	}
	if allowed(biz.UserRoleViewer, v1.OperationAlertServiceListChannels) {
		t.Fatal("viewer must not access alert channels config")
	}
	if !allowed(biz.UserRoleViewer, v1.OperationAuthServiceIssueSSETicket) {
		t.Fatal("viewer should be allowed to issue SSE ticket")
	}
}
