package service

import "github.com/google/wire"

// ProviderSet is service providers.
var ProviderSet = wire.NewSet(
	NewDeviceService,
	NewCredentialService,
	NewDiscoveryService,
	NewTopologyService,
	NewEndpointService,
	NewDashboardService,
	NewAuthService,
	NewControlService,
	NewAlertService,
	NewIpamService,
	NewBackupService,
	NewSiteService,
	NewRackService,
	NewOfficeService,
	NewAgentService,
	NewReportService,
	NewVaultService,
	NewAssetService,
	NewSessionService,
)
