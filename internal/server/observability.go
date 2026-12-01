package server

import (
	"context"
	"encoding/json"
	nethttp "net/http"
	"strings"
	"time"

	"hoptrace/internal/biz"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
)

func MetricsMiddleware(tel *biz.Telemetry) middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			reply, err := handler(ctx, req)
			if tel != nil {
				tel.RecordHTTP(err)
			}
			return reply, err
		}
	}
}

// AuditMiddleware 自动记录所有写操作/管控动作审计日志。
func AuditMiddleware(auth *biz.AuthUsecase) middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			reply, err := handler(ctx, req)
			if auth == nil || auth.AuditRepo() == nil {
				return reply, err
			}
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return reply, err
			}
			action, resource, shouldAudit := classifyAuditOperation(tr.Operation())
			if !shouldAudit {
				return reply, err
			}
			status := "ok"
			detail := tr.Operation()
			if err != nil {
				status = "failed"
				detail = err.Error()
			}
			biz.RecordAudit(ctx, auth.AuditRepo(), action, resource, "", status, detail)
			return reply, err
		}
	}
}

func classifyAuditOperation(op string) (string, string, bool) {
	if op == "" || isAgentChannelOperation(op) {
		return "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(op, "/"), "/")
	if len(parts) != 2 {
		return "", "", false
	}
	svc, method := parts[0], parts[1]
	// AuthService 已在业务层精细记录,查询类 List/Get/Current/Trace/Diff/Issue 跳过
	if strings.HasSuffix(svc, "AuthService") {
		return "", "", false
	}
	for _, roPrefix := range []string{"List", "Get", "Current", "Trace", "Diff"} {
		if strings.HasPrefix(method, roPrefix) {
			return "", "", false
		}
	}
	resource := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(svc, "hoptrace.v1."), "Service"))
	return method, resource, true
}

func healthzHandler() nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(nethttp.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
}

func readyzHandler(tel *biz.Telemetry) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if tel != nil {
			if err := tel.CheckReady(ctx); err != nil {
				w.WriteHeader(nethttp.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"status": "not_ready",
					"error":  err.Error(),
				})
				return
			}
		}
		w.WriteHeader(nethttp.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})
}

func metricsHandler(tel *biz.Telemetry) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(nethttp.StatusOK)
		if tel == nil {
			_, _ = w.Write([]byte("hoptrace_up 1\n"))
			return
		}
		_, _ = w.Write([]byte(tel.RenderPrometheus(ctx)))
	})
}
