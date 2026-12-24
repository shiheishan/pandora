package repo

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// RecordInstanceAddr 记这台机器现在用的来源地址。换了地址时，先把上一个地址的 seen_at 补到最后一次心跳：
// 一条流能连很多天，只看建流时刻会把刚停用的地址当成早就不用的。须在写这次建流的心跳之前调。
// 早于 dropBefore 的旧地址顺手删掉（这次的地址不删）。
func (r *Repo) RecordInstanceAddr(ctx context.Context, instanceID uuid.UUID, addr string, at, dropBefore time.Time) error {
	conn := r.d.Conn(ctx)
	if err := conn.Exec(`
		UPDATE server_instance_addrs a
		   SET seen_at = i.last_heartbeat_at
		  FROM server_instances i
		 WHERE i.id = a.instance_id AND a.instance_id = ? AND a.addr <> ?::inet
		   AND i.last_heartbeat_at > a.seen_at
		   AND a.addr = (SELECT addr FROM server_instance_addrs WHERE instance_id = a.instance_id ORDER BY seen_at DESC, addr LIMIT 1)`,
		instanceID, addr).Error; err != nil {
		return err
	}
	if err := conn.Exec(`
		INSERT INTO server_instance_addrs (instance_id, addr, seen_at) VALUES (?, ?::inet, ?)
		ON CONFLICT (instance_id, addr) DO UPDATE SET seen_at = GREATEST(server_instance_addrs.seen_at, EXCLUDED.seen_at)`,
		instanceID, addr, at).Error; err != nil {
		return err
	}
	return conn.Exec(`DELETE FROM server_instance_addrs WHERE instance_id = ? AND addr <> ?::inet AND seen_at < ?`,
		instanceID, addr, dropBefore).Error
}

// RecentInstanceAddrs 列出节点机在 since 之后用过的来源地址。正在用的那个（每台机器最新一条）按心跳算，不按建流时刻。
// 还没有记录的机器退回接入时的地址（经代理接入的不算，那是 CDN 边缘）。
// 已退役、已删除的服务器也列：节点还记得它们认证过，封了照样整包拒收；since 过了自然不再列。
func (r *Repo) RecentInstanceAddrs(ctx context.Context, since time.Time) ([]string, error) {
	var out []string
	err := r.d.Conn(ctx).Raw(`
		SELECT host(a.addr) FROM server_instance_addrs a WHERE a.seen_at >= ?
		UNION
		SELECT host(l.addr) FROM server_instances i
		  CROSS JOIN LATERAL (SELECT addr FROM server_instance_addrs WHERE instance_id = i.id ORDER BY seen_at DESC, addr LIMIT 1) l
		 WHERE i.last_heartbeat_at >= ?
		UNION
		SELECT host(i.remote_ip) FROM server_instances i
		 WHERE i.last_heartbeat_at >= ? AND i.remote_ip IS NOT NULL AND NOT i.remote_via_proxy
		   AND NOT EXISTS (SELECT 1 FROM server_instance_addrs a WHERE a.instance_id = i.id)`,
		since, since, since).Scan(&out).Error
	return out, err
}

// CurrentInstanceAddrs 列出 since 之后还有心跳的节点机现在用的来源地址（每台机器最新一条，未删除、未退役的服务器）。
func (r *Repo) CurrentInstanceAddrs(ctx context.Context, since time.Time) ([]string, error) {
	var out []string
	err := r.d.Conn(ctx).Raw(`
		SELECT DISTINCT host(l.addr) FROM server_instances i
		  JOIN servers s ON s.id = i.server_id AND s.deleted_at IS NULL AND s.retired_at IS NULL
		  CROSS JOIN LATERAL (SELECT addr FROM server_instance_addrs WHERE instance_id = i.id ORDER BY seen_at DESC, addr LIMIT 1) l
		 WHERE i.last_heartbeat_at >= ?`, since).Scan(&out).Error
	return out, err
}
