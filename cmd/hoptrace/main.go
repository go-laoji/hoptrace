package main

import (
	"flag"
	"log/slog"
	nethttp "net/http"
	"os"
	"strings"
	"time"

	"hoptrace/internal/conf"
	"hoptrace/internal/server"

	"github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/log"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"

	_ "go.uber.org/automaxprocs"
)

var (
	Name        = "hoptrace"
	Version     = "0.1.0"
	flagconf    string
	healthcheck string

	id, _ = os.Hostname()
)

func init() {
	flag.StringVar(&flagconf, "conf", "configs/config.yaml", "config path, eg: -conf configs/config.yaml")
	flag.StringVar(&healthcheck, "healthcheck", "", "probe HTTP health endpoint and exit, eg: -healthcheck http://127.0.0.1:8000/healthz")
}

func newApp(logger *slog.Logger, gs *grpc.Server, hs *http.Server, poller *server.Poller, trap *server.TrapServer, syslog *server.SyslogServer) *kratos.App {
	return kratos.New(
		kratos.ID(id),
		kratos.Name(Name),
		kratos.Version(Version),
		kratos.Metadata(map[string]string{}),
		kratos.Logger(logger),
		kratos.Server(
			gs,
			hs,
			poller,
			trap,
			syslog,
		),
	)
}

func main() {
	flag.Parse()
	if strings.TrimSpace(healthcheck) != "" {
		cli := &nethttp.Client{Timeout: 3 * time.Second}
		resp, err := cli.Get(strings.TrimSpace(healthcheck))
		if err != nil || resp.StatusCode >= 400 {
			os.Exit(1)
		}
		_ = resp.Body.Close()
		os.Exit(0)
	}

	c := config.New(
		config.WithSource(
			file.NewSource(flagconf),
			env.NewSource("HOPTRACE"),
		),
	)
	defer c.Close()

	if err := c.Load(); err != nil {
		panic(err)
	}

	var bc conf.Bootstrap
	if err := c.Scan(&bc); err != nil {
		panic(err)
	}

	handlerOpts := &slog.HandlerOptions{
		AddSource: true,
		Level:     slog.LevelInfo,
	}
	var logHandler slog.Handler
	if strings.EqualFold(bc.GetServer().GetLogFormat(), "json") {
		logHandler = slog.NewJSONHandler(os.Stdout, handlerOpts)
	} else {
		logHandler = slog.NewTextHandler(os.Stdout, handlerOpts)
	}
	logger := log.NewLogger(
		logHandler,
		log.WithExtractor(tracing.TraceAttrs),
	).With(
		slog.String("service.id", id),
		slog.String("service.name", Name),
		slog.String("service.version", Version),
	)
	log.SetDefault(logger)

	app, cleanup, err := wireApp(bc.Server, bc.Data, bc.Collector, bc.Security, bc.Bastion, logger)
	if err != nil {
		panic(err)
	}
	defer cleanup()

	if err := app.Run(); err != nil {
		panic(err)
	}
}
