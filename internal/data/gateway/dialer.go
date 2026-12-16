package gateway

import (
	"context"
	"fmt"
	"strings"

	"hoptrace/internal/biz"
)

// GatewayDialer 统一终端协议拨号器，按协议分发至 SSH / Telnet 实现。
type GatewayDialer struct{}

func NewGatewayDialer() biz.TerminalDialer {
	return &GatewayDialer{}
}

func (g *GatewayDialer) Dial(ctx context.Context, req *biz.DialRequest) (biz.TerminalStream, error) {
	switch strings.ToLower(strings.TrimSpace(req.Protocol)) {
	case biz.ProtocolSSH:
		return dialSSH(ctx, req)
	case biz.ProtocolTelnet:
		return dialTelnet(ctx, req)
	default:
		return nil, fmt.Errorf("unsupported terminal protocol: %s", req.Protocol)
	}
}
