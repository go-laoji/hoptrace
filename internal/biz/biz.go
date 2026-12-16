package biz

import (
	"hoptrace/internal/conf"

	"github.com/google/wire"
)

// ProviderSet is biz providers.
var ProviderSet = wire.NewSet(
	NewOptions,
	NewEventBus,
	NewTelemetry,
	NewCredentialUsecase,
	NewDeviceUsecase,
	NewTopologyUsecase,
	NewEndpointUsecase,
	NewPollUsecase,
	NewDiscoveryUsecase,
	NewDashboardUsecase,
	NewAuthUsecase,
	NewControlUsecaseWithSecurity,
	NewAlertUsecase,
	NewIpamUsecase,
	NewBackupUsecase,
	NewSiteUsecase,
	NewRackUsecase,
	NewOfficeUsecase,
	NewAgentUsecase,
	NewReportUsecase,
	NewVaultUsecase,
	NewAssetUsecase,
)

func NewControlUsecaseWithSecurity(repo ControlRepo, devices DeviceRepo, endpoints EndpointRepo, exec ControlExecutor, sec *conf.Security) *ControlUsecase {
	uc := NewControlUsecase(repo, devices, endpoints, exec)
	if sec != nil {
		uc.ForbidSelfApproval = sec.GetForbidSelfApproval()
		uc.BlockPrivateHook = sec.GetBlockPrivateWebhook()
	}
	return uc
}
func NewOptions(c *conf.Collector) Options {
	if c == nil {
		return Options{}.withDefaults()
	}
	var pollInterval = c.GetPollInterval().AsDuration()
	return Options{
		PollInterval:        pollInterval,
		Concurrency:         int(c.GetConcurrency()),
		SuspectMACThreshold: int(c.GetSuspectMacThreshold()),
		OfflineMissRounds:   int(c.GetOfflineMissRounds()),
		MoveConfirmRounds:   int(c.GetMoveConfirmRounds()),
		DisablePoller:       c.GetDisablePoller(),
		Simulate:            c.GetSimulate(),
	}.withDefaults()
}
