package data

import (
	"fmt"
	stdlog "log"
	"os"
	"path/filepath"
	"time"

	"hoptrace/internal/conf"
	"hoptrace/internal/data/gateway"

	"github.com/glebarez/sqlite"
	"github.com/go-kratos/kratos/v3/log"
	"github.com/google/wire"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(
	NewData,
	NewSystemRepo,
	NewCredentialRepo,
	NewDeviceRepo,
	NewTopologyRepo,
	NewEndpointRepo,
	NewJobRepo,
	NewStatsRepo,
	NewUserRepo,
	NewAuditRepo,
	NewControlRepo,
	NewAlertRepo,
	NewAlertNotifier,
	NewBackupRepo,
	NewConfigFetcher,
	NewSiteRepo,
	NewRackRepo,
	NewOfficeRepo,
	NewAgentRepo,
	NewIpamRepo,
	NewReportRepo,
	NewCollector,
	NewControlExecutorWithCreds,
	NewVaultRepo,
	NewAssetRepo,
	NewSessionRepo,
	gateway.NewGatewayDialer,
	gateway.NewRecorderFactory,
)

// Data 持有长生命周期的 GORM 客户端与字段加密器。
type Data struct {
	db       *gorm.DB
	cipher   *Cipher
	envelope *EnvelopeCipher
}

// NewData 打开数据库(支持 sqlite / postgres)并按配置执行 AutoMigrate。
func NewData(c *conf.Data, sec *conf.Security) (*Data, func(), error) {
	dc := c.GetDatabase()
	driver := dc.GetDriver()
	source := dc.GetSource()
	if driver == "" {
		driver = "sqlite"
	}
	if source == "" {
		source = "data/hoptrace.db"
	}

	var dialector gorm.Dialector
	switch driver {
	case "sqlite":
		if source != ":memory:" {
			if dir := filepath.Dir(source); dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return nil, nil, err
				}
			}
		}
		dialector = sqlite.Open(source + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-20000)&_pragma=busy_timeout(10000)")
	case "postgres", "postgresql":
		dialector = postgres.Open(source)
	default:
		return nil, nil, fmt.Errorf("unsupported database driver: %s", driver)
	}

	logLevel := logger.Warn
	if dc.GetDebug() {
		logLevel = logger.Info
	}
	gormCfg := &gorm.Config{
		Logger: logger.New(stdlog.New(os.Stdout, "\r\n", stdlog.LstdFlags), logger.Config{
			SlowThreshold:             500 * time.Millisecond,
			LogLevel:                  logLevel,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		}),
	}
	db, err := gorm.Open(dialector, gormCfg)
	if err != nil {
		return nil, nil, err
	}
	if sqlDB, err := db.DB(); err == nil {
		if driver == "sqlite" {
			sqlDB.SetMaxOpenConns(1) // 配合批量事务缩短写锁驻留时间(<5ms),杜绝 SQLITE_BUSY
		} else {
			maxOpen := int(dc.GetMaxOpenConns())
			if maxOpen <= 0 {
				maxOpen = 25
			}
			maxIdle := int(dc.GetMaxIdleConns())
			if maxIdle <= 0 {
				maxIdle = 10
			}
			life := dc.GetConnMaxLifetime().AsDuration()
			if life <= 0 {
				life = 30 * time.Minute
			}
			sqlDB.SetMaxOpenConns(maxOpen)
			sqlDB.SetMaxIdleConns(maxIdle)
			sqlDB.SetConnMaxLifetime(life)
		}
	}

	if dc.GetAutoMigrate() {
		if err := db.AutoMigrate(
			&CredentialPO{},
			&DevicePO{},
			&InterfacePO{},
			&NeighborPO{},
			&FdbPO{},
			&ArpPO{},
			&LinkPO{},
			&SiteLayoutPO{},
			&TopologySnapshotPO{},
			&EndpointPO{},
			&EndpointLocationPO{},
			&EndpointEventPO{},
			&DiscoveryJobPO{},
			&UserPO{},
			&AuditLogPO{},
			&WriteCredentialPO{},
			&ControlActionPO{},
			&AlertPO{},
			&AlertChannelPO{},
			&MaintenanceWindowPO{},
			&SyslogPO{},
			&ConfigBackupPO{},
			&InterfaceMetricPO{},
			&DeviceMetricPO{},
			&RouteEntryPO{},
			&VrrpGroupPO{},
			&WirelessSTAPO{},
			&WirelessAPPO{},
			&SitePO{},
			&RackPO{},
			&OfficeZonePO{},
			&OfficeSeatPO{},
			&AgentPO{},
			&AgentTaskPO{},
			&ManagedSubnetPO{},
			&IPReservationPO{},
			&IPBindingPO{},
			&IPHistoryPO{},
			&InspectionReportPO{},
			&VaultSecretPO{},
			&AssetPO{},
			&AssetProtocolPO{},
			&AssetAccountPO{},
			&SSHKnownHostPO{},
			&BastionSessionPO{},
		); err != nil {
			return nil, nil, err
		}
	}

	requireExplicitKey := sec.GetRequireSecretKey()
	envelope, err := NewEnvelopeCipher(sec.GetSecretKey(), 1, requireExplicitKey)
	if err != nil {
		return nil, nil, err
	}
	cipher, err := NewCipher(sec.GetSecretKey())
	if err != nil {
		return nil, nil, err
	}

	cleanup := func() {
		log.Info("closing the data resources")
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	return &Data{db: db, cipher: cipher, envelope: envelope}, cleanup, nil
}
