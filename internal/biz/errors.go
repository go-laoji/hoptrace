package biz

import (
	v1 "hoptrace/api/hoptrace/v1"

	"github.com/go-kratos/kratos/v3/errors"
)

var (
	ErrDeviceNotFound         = errors.NotFound(v1.ErrorReason_DEVICE_NOT_FOUND.String(), "device not found")
	ErrDeviceInvalidArgument  = errors.BadRequest(v1.ErrorReason_DEVICE_INVALID_ARGUMENT.String(), "invalid device argument")
	ErrDeviceAlreadyExists    = errors.Conflict(v1.ErrorReason_DEVICE_ALREADY_EXISTS.String(), "device already exists")
	ErrCredentialNotFound     = errors.NotFound(v1.ErrorReason_CREDENTIAL_NOT_FOUND.String(), "credential not found")
	ErrCredentialInvalid      = errors.BadRequest(v1.ErrorReason_CREDENTIAL_INVALID_ARGUMENT.String(), "invalid credential argument")
	ErrCredentialInUse        = errors.Conflict(v1.ErrorReason_CREDENTIAL_IN_USE.String(), "credential is in use by devices")
	ErrEndpointNotFound       = errors.NotFound(v1.ErrorReason_ENDPOINT_NOT_FOUND.String(), "endpoint not found")
	ErrEndpointInvalid        = errors.BadRequest(v1.ErrorReason_ENDPOINT_INVALID_ARGUMENT.String(), "invalid endpoint argument")
	ErrDiscoveryNotFound      = errors.NotFound(v1.ErrorReason_DISCOVERY_NOT_FOUND.String(), "discovery job not found")
	ErrDiscoveryInvalid       = errors.BadRequest(v1.ErrorReason_DISCOVERY_INVALID_ARGUMENT.String(), "invalid discovery argument")
	ErrSiteNotFound           = errors.NotFound(v1.ErrorReason_SITE_NOT_FOUND.String(), "site not found")
	ErrSiteInvalid            = errors.BadRequest(v1.ErrorReason_SITE_INVALID_ARGUMENT.String(), "invalid site argument")
	ErrSiteAlreadyExists      = errors.Conflict(v1.ErrorReason_SITE_ALREADY_EXISTS.String(), "site name already exists")
	ErrSiteInUse              = errors.Conflict(v1.ErrorReason_SITE_IN_USE.String(), "site still has assigned devices")
	ErrRackNotFound           = errors.NotFound(v1.ErrorReason_RACK_NOT_FOUND.String(), "rack not found")
	ErrRackInvalid            = errors.BadRequest(v1.ErrorReason_RACK_INVALID_ARGUMENT.String(), "invalid rack argument")
	ErrRackAlreadyExists      = errors.Conflict(v1.ErrorReason_RACK_ALREADY_EXISTS.String(), "rack name or code already exists")
	ErrRackInUse              = errors.Conflict(v1.ErrorReason_RACK_IN_USE.String(), "rack still has mounted devices")
	ErrRackUConflict          = errors.Conflict(v1.ErrorReason_RACK_U_CONFLICT.String(), "rack U position conflict")
	ErrRateLimited            = errors.New(429, v1.ErrorReason_RATE_LIMITED.String(), "too many failed attempts, please retry later")
	ErrAgentNotFound          = errors.NotFound(v1.ErrorReason_AGENT_NOT_FOUND.String(), "agent not found")
	ErrAgentInvalid           = errors.BadRequest(v1.ErrorReason_AGENT_INVALID_ARGUMENT.String(), "invalid agent argument")
	ErrAgentUnauthorized      = errors.Unauthorized(v1.ErrorReason_AGENT_UNAUTHORIZED.String(), "invalid or disabled agent token")
	ErrSubnetNotFound         = errors.NotFound(v1.ErrorReason_SUBNET_NOT_FOUND.String(), "subnet not found")
	ErrSubnetInvalid          = errors.BadRequest(v1.ErrorReason_SUBNET_INVALID_ARGUMENT.String(), "invalid subnet argument")
	ErrSubnetAlreadyExists    = errors.Conflict(v1.ErrorReason_SUBNET_ALREADY_EXISTS.String(), "subnet CIDR already exists")
	ErrLinkNotFound           = errors.NotFound(v1.ErrorReason_LINK_NOT_FOUND.String(), "topology link not found")
	ErrLinkInvalid            = errors.BadRequest(v1.ErrorReason_LINK_INVALID_ARGUMENT.String(), "invalid topology link argument")
	ErrSnapshotNotFound       = errors.NotFound(v1.ErrorReason_SNAPSHOT_NOT_FOUND.String(), "topology snapshot not found")
	ErrReportNotFound         = errors.NotFound(v1.ErrorReason_REPORT_NOT_FOUND.String(), "inspection report not found")
	ErrOIDCDisabled           = errors.BadRequest(v1.ErrorReason_OIDC_DISABLED.String(), "OIDC SSO is not enabled")
	ErrOIDCExchangeFailed     = errors.Unauthorized(v1.ErrorReason_OIDC_EXCHANGE_FAILED.String(), "OIDC authentication exchange failed")
)

// ErrCollectFailed 采集失败(设备不可达、凭据错误等)。
func ErrCollectFailed(msg string) error {
	return errors.New(502, v1.ErrorReason_COLLECT_FAILED.String(), msg)
}
