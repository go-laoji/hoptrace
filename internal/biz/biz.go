package biz

import (
	"time"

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
	NewBastionOptions,
	NewSessionUsecase,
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

func NewBastionOptions(c *conf.Bastion) BastionOptions {
	if c == nil {
		return BastionOptions{}.withDefaults()
	}
	return BastionOptions{
		RecordingsDir:          c.GetRecordingsDir(),
		MaxSessions:            int(c.GetMaxSessions()),
		IdleTimeout:            c.GetIdleTimeout().AsDuration(),
		MaxDuration:            c.GetMaxDuration().AsDuration(),
		TicketTTL:              time.Duration(c.GetTicketTtlSec()) * time.Second,
		RecordingRetentionDays: int(c.GetRecordingRetentionDays()),
	}.withDefaults()
}
