package server

import (
	nethttp "net/http"
	"os"
	"path/filepath"
	"strings"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
	"hoptrace/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/gorilla/handlers"
)

// NewHTTPServer new an HTTP server.
func NewHTTPServer(
	c *conf.Server,
	authUC *biz.AuthUsecase,
	sessionUC *biz.SessionUsecase,
	termDialer biz.TerminalDialer,
	recFactory biz.RecorderFactory,
	bus *biz.EventBus,
	tel *biz.Telemetry,
	dev *service.DeviceService,
	cred *service.CredentialService,
	disc *service.DiscoveryService,
	topo *service.TopologyService,
	ep *service.EndpointService,
	dash *service.DashboardService,
	auth *service.AuthService,
	ctrl *service.ControlService,
	alert *service.AlertService,
	ipam *service.IpamService,
	backup *service.BackupService,
	site *service.SiteService,
	rack *service.RackService,
	office *service.OfficeService,
	agent *service.AgentService,
	report *service.ReportService,
	vault *service.VaultService,
	asset *service.AssetService,
	sess *service.SessionService,
) *http.Server {
	corsOrigins := c.GetCorsOrigins()
	if len(corsOrigins) == 0 {
		corsOrigins = []string{"*"}
	}
	opts := []http.ServerOption{
		http.Middleware(
			recovery.Recovery(),
			MetricsMiddleware(tel),
			AuthMiddleware(authUC),
			AuditMiddleware(authUC),
		),
		http.Filter(handlers.CORS(
			handlers.AllowedOrigins(corsOrigins),
			handlers.AllowedMethods([]string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}),
			handlers.AllowedHeaders([]string{"Content-Type", "Authorization", "X-Agent-Token"}),
		)),
	}
	if c.GetHttp().GetNetwork() != "" {
		opts = append(opts, http.Network(c.Http.Network))
	}
	if c.GetHttp().GetAddr() != "" {
		opts = append(opts, http.Address(c.Http.Addr))
	}
	if c.GetHttp().GetTimeout() != nil {
		opts = append(opts, http.Timeout(c.Http.Timeout.AsDuration()))
	}
	srv := http.NewServer(opts...)
	v1.RegisterDeviceServiceHTTPServer(srv, dev)
	v1.RegisterCredentialServiceHTTPServer(srv, cred)
	v1.RegisterDiscoveryServiceHTTPServer(srv, disc)
	v1.RegisterTopologyServiceHTTPServer(srv, topo)
	v1.RegisterEndpointServiceHTTPServer(srv, ep)
	v1.RegisterDashboardServiceHTTPServer(srv, dash)
	v1.RegisterAuthServiceHTTPServer(srv, auth)
	v1.RegisterControlServiceHTTPServer(srv, ctrl)
	v1.RegisterAlertServiceHTTPServer(srv, alert)
	v1.RegisterIpamServiceHTTPServer(srv, ipam)
	v1.RegisterBackupServiceHTTPServer(srv, backup)
	v1.RegisterSiteServiceHTTPServer(srv, site)
	v1.RegisterRackServiceHTTPServer(srv, rack)
	v1.RegisterOfficeServiceHTTPServer(srv, office)
	v1.RegisterAgentServiceHTTPServer(srv, agent)
	v1.RegisterReportServiceHTTPServer(srv, report)
	v1.RegisterVaultServiceHTTPServer(srv, vault)
	v1.RegisterAssetServiceHTTPServer(srv, asset)
	v1.RegisterSessionServiceHTTPServer(srv, sess)

	// 生产健康探针与 Prometheus 自监控端点(必须在 SPA 静态兜底之前注册)
	srv.Handle("/healthz", healthzHandler())
	srv.Handle("/readyz", readyzHandler(tel))
	srv.Handle("/metrics", metricsHandler(tel))

	// SSE 实时推送(拓扑/Trap 增量变更)
	srv.Handle("/api/v1/events/stream", sseHandler(bus, authUC))

	// 堡垒机 WebSocket 终端网关与 asciicast 录像下载
	srv.HandlePrefix("/api/v1/ws/term/", wsTermHandler(sessionUC, termDialer, recFactory, corsOrigins))
	srv.HandleFunc("/api/v1/sessions/{id}/recording", sessionRecordingHandler(sessionUC, authUC).ServeHTTP)

	// 若配置了前端构建目录(如 web/dist),由后端直接托管 SPA
	if dir := strings.TrimSpace(c.GetStaticDir()); dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			srv.HandlePrefix("/", spaHandler(dir))
		}
	}
	return srv
}

func spaHandler(dir string) nethttp.Handler {
	fs := nethttp.FileServer(nethttp.Dir(dir))
	index := filepath.Join(dir, "index.html")
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") || p == "/healthz" || p == "/readyz" || p == "/metrics" {
			nethttp.NotFound(w, r)
			return
		}
		target := filepath.Join(dir, filepath.Clean(p))
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		nethttp.ServeFile(w, r, index)
	})
}
