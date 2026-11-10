package handler

import (
	"time"

	"github.com/aegispanel/aegis/internal/module/node/service"
)

type bootstrapTokenRequest struct {
	TTLMinutes int `json:"ttl_minutes"` // 0 或省略 = 缺省 20 分钟
	// Join 为真是「加一台机器」：新机器作为这台服务器的新实例接入，不顶替已有机器；省略 = 重新接入
	Join bool `json:"join"`
}

type bootstrapTokenResponse struct {
	Token          string    `json:"token"`
	ExpiresAt      time.Time `json:"expires_at"`
	InstallCommand string    `json:"install_command"`
}

type nodeIdentityResponse struct {
	Identity               *identityResponse `json:"identity"` // null = 从未接入
	BootstrapTokensPending int64             `json:"bootstrap_tokens_pending"`
}

type identityResponse struct {
	Serial            int64      `json:"serial"` // 这台服务器第几次签发
	Status            string     `json:"status"`
	SPIFFEID          string     `json:"spiffe_id"`
	FingerprintSHA256 string     `json:"fingerprint_sha256"`
	IssuedAt          time.Time  `json:"issued_at"`
	ExpiresAt         time.Time  `json:"expires_at"`
	RevokedAt         *time.Time `json:"revoked_at,omitempty"`
	RevokedReason     *string    `json:"revoked_reason,omitempty"`
}

type identityOKResponse struct {
	OK bool `json:"ok"`
}

func bootstrapTokenResponseFrom(r service.BootstrapTokenIssued) bootstrapTokenResponse {
	return bootstrapTokenResponse{
		Token:          r.Token,
		ExpiresAt:      r.ExpiresAt.UTC(),
		InstallCommand: r.InstallCommand,
	}
}

func nodeIdentityResponseFrom(v service.NodeIdentityView) nodeIdentityResponse {
	out := nodeIdentityResponse{
		BootstrapTokensPending: v.PendingTokens,
	}
	if v.Identity != nil {
		id := v.Identity
		revokedAt := id.RevokedAt
		if revokedAt != nil {
			t := revokedAt.UTC()
			revokedAt = &t
		}
		out.Identity = &identityResponse{
			Serial:            int64(id.Seq),
			Status:            id.Status,
			SPIFFEID:          id.SPIFFEID,
			FingerprintSHA256: id.FingerprintSHA256,
			IssuedAt:          id.IssuedAt.UTC(),
			ExpiresAt:         id.ExpiresAt.UTC(),
			RevokedAt:         revokedAt,
			RevokedReason:     id.RevokedReason,
		}
	}
	return out
}

// instanceResponse 是服务器详情里「机器」列表的一行。
type instanceResponse struct {
	ID              string     `json:"id"`
	Main            bool       `json:"main"`
	RemoteIP        string     `json:"remote_ip"`
	Hostname        string     `json:"hostname"`
	OS              string     `json:"os"`
	Arch            string     `json:"arch"`
	Version         string     `json:"version"`
	Online          bool       `json:"online"`
	LastHeartbeatAt *time.Time `json:"last_heartbeat_at"`
	// Transport：这台机器在途会话走的通道 grpc / websocket / https；没有在途会话为空
	Transport string `json:"transport"`
	// ConfiguredTransports：在线机器自报已配置的通道；旧节点或离线为空
	ConfiguredTransports []string `json:"configured_transports"`
	// IdentityStatus：active、revoked、superseded；空 = 还没接入成功
	IdentityStatus string     `json:"identity_status"`
	IdentityExpiry *time.Time `json:"identity_expires_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

type instancesResponse struct {
	Instances []instanceResponse `json:"instances"`
}

func instancesResponseFrom(in []service.InstanceView) instancesResponse {
	out := instancesResponse{Instances: make([]instanceResponse, len(in))}
	for i, v := range in {
		out.Instances[i] = instanceResponse{
			ID: v.ID.String(), Main: v.Main, RemoteIP: v.RemoteIP, Hostname: v.Hostname, OS: v.OS, Arch: v.Arch,
			Version: v.Version, Online: v.Online, LastHeartbeatAt: utcPtr(v.LastHeartbeatAt), Transport: v.Transport,
			ConfiguredTransports: append([]string{}, v.ConfiguredTransports...),
			IdentityStatus:       v.IdentityStatus, IdentityExpiry: utcPtr(v.IdentityExpiry), CreatedAt: v.CreatedAt.UTC(),
		}
	}
	return out
}
