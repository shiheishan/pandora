-- +goose Up
-- 按服务器轮换 proxy_uuid 的双凭据重叠宽限表（属 subscription，配合 identity 的彻底清除函数）：
--   1. grace_node_uid 从 subscriptions.node_uid 同一序列（pg_get_serial_sequence('subscriptions', 'node_uid')）分配正整数，
--      保证与任何正式 subscriptions.node_uid 互不碰撞，且 > 0 不与链路服务账号（uid <= 0）冲突；
--      未升级的现网 pdnd 把 (grace_node_uid, grace_proxy_uuid) 当成独立用户行下发，normalizeUsers 不会按同 ID 去重，
--      宽限到期发 UsersDelta{RemovedUids: [grace_node_uid]} 时 DelUsers 只撤旧凭据会话，已切到新凭据的主 node_uid 在途连接不断流。
--   2. excluded_server_ids 记录触发本次轮换的涉事服务器：名单拼装时涉事服务器一律不下发宽限行（旧 UUID 在涉事机上立即失效），
--      其余未受影响的服务器在 expires_at 前同时放行新旧两套凭据。
--   3. 到期回收、单份换链（MyRotate / AdminRotate）、移入内鬼组、终止订阅或 grace_hours=0 再次轮换时，只把在途行的 ended_at 置为当前时刻
--      停掉名单下发，不物理删行：迟到的流量上报、在线设备、访问留证（access_daily）与分流审计（audit_daily）仍能按 grace_node_uid 归回原订阅。
--   4. user_purge_counts 与 purge_user_data 同步纳入 grace_node_uid（replica 模式下外键级联不跑，显式清掉 subscription_proxy_graces 与关联日志）。
-- 回滚兼容（只换回上一版程序、不退迁移）：
--   subscriptions 原表列与约束零改动；换回旧程序后旧程序不读 subscription_proxy_graces，下次推名单自然只发主 proxy_uuid。
-- 锁与耗时：新建空表并加对 subscriptions 的外键、替换两个函数定义，均为毫秒级目录操作。
--   预检：SELECT to_regclass('public.subscription_proxy_graces');（应为 NULL）
--   失败回滚：整个迁移在单事务内执行，任一步超时或失败整笔回滚，库保持在 00230。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

CREATE TABLE subscription_proxy_graces (
  grace_node_uid      bigint      PRIMARY KEY CHECK (grace_node_uid > 0),
  subscription_id     uuid        NOT NULL REFERENCES subscriptions (id) ON DELETE CASCADE,
  grace_proxy_uuid    uuid        NOT NULL,
  excluded_server_ids uuid[]      NOT NULL DEFAULT '{}',
  expires_at          timestamptz NOT NULL,
  ended_at            timestamptz,
  created_at          timestamptz NOT NULL DEFAULT now()
);

-- 每份订阅同一时刻至多 1 条仍在宽限下发中的旧凭据（ended_at IS NULL）
CREATE UNIQUE INDEX subscription_proxy_graces_active_sub_uidx
  ON subscription_proxy_graces (subscription_id)
  WHERE ended_at IS NULL;

CREATE INDEX subscription_proxy_graces_active_exp_idx
  ON subscription_proxy_graces (expires_at)
  WHERE ended_at IS NULL;

CREATE INDEX subscription_proxy_graces_sub_idx
  ON subscription_proxy_graces (subscription_id);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION user_purge_counts(p_user uuid) RETURNS jsonb
LANGUAGE sql STABLE
SET search_path = pg_catalog, public, pg_temp
AS $$
  WITH subs AS (SELECT id FROM subscriptions WHERE user_id = p_user),
       pinned AS (
         SELECT subscription_id AS id FROM orders WHERE user_id = p_user AND subscription_id IS NOT NULL
         UNION
         SELECT subscription_id FROM gift_card_redemptions WHERE user_id = p_user AND subscription_id IS NOT NULL
       ),
       tk AS (SELECT id FROM tickets WHERE user_id = p_user),
       uids AS (
         SELECT node_uid FROM subscriptions WHERE user_id = p_user
         UNION
         SELECT grace_node_uid AS node_uid FROM subscription_proxy_graces WHERE subscription_id IN (SELECT id FROM subs)
       ),
       toks AS (SELECT encode(token_hash, 'hex') AS h FROM subscription_credentials WHERE subscription_id IN (SELECT id FROM subs))
  SELECT jsonb_build_object(
    'tickets',                (SELECT count(*) FROM tk),
    'ticket_messages',        (SELECT count(*) FROM ticket_messages WHERE ticket_id IN (SELECT id FROM tk)),
    'subscriptions_deleted',  (SELECT count(*) FROM subs WHERE id NOT IN (SELECT id FROM pinned)),
    'subscriptions_kept',     (SELECT count(*) FROM subs WHERE id IN (SELECT id FROM pinned)),
    'subscription_events',    (SELECT count(*) FROM subscription_events WHERE subscription_id IN (SELECT id FROM subs)),
    'subscription_traffic',   (SELECT count(*) FROM node_user_traffic_hourly WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM node_usage_daily WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM subscription_usage_daily WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM quota_balances WHERE subscription_id IN (SELECT id FROM subs)),
    'subscription_logs',      (SELECT count(*) FROM subscription_fetch_log WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM node_alive_ips WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM traffic_reset_logs WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM access_daily WHERE node_uid IN (SELECT node_uid FROM uids))
                            + (SELECT count(*) FROM access_packed_daily WHERE node_uid IN (SELECT node_uid FROM uids))
                            + (SELECT count(*) FROM audit_daily WHERE node_uid IN (SELECT node_uid FROM uids)),
    'subscription_credentials', (SELECT count(*) FROM subscription_credentials WHERE subscription_id IN (SELECT id FROM subs)),
    'notifications',          (SELECT count(*) FROM notification_inbox WHERE user_id = p_user)
                            + (SELECT count(*) FROM notification_events WHERE user_id = p_user)
                            + (SELECT count(*) FROM notification_deliveries WHERE user_id = p_user),
    'guard_records',          (SELECT count(*) FROM guard_cases WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_verdicts WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_rule_hits WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_login_sources WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_pull_daily WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_gateway_history WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_sub_rule_hits WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM guard_sub_verdicts WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM guard_insider_account_events WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_watch_member_events WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_events WHERE token_hash <> '' AND token_hash IN (SELECT h FROM toks)),
    'orders_kept',            (SELECT count(*) FROM orders WHERE user_id = p_user),
    'ledger_accounts_kept',   (SELECT count(*) FROM ledger_accounts WHERE owner_user_id = p_user),
    'commission_kept',        (SELECT count(*) FROM commission_entries WHERE referrer_user_id = p_user OR referee_user_id = p_user),
    'withdrawals_kept',       (SELECT count(*) FROM withdrawals WHERE user_id = p_user)
  );
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION purge_user_data(p_user uuid) RETURNS jsonb
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET session_replication_role = replica
AS $$
DECLARE
  v_counts jsonb;
  v_subs   uuid[];
  v_pinned uuid[];
  v_drop   uuid[];
  v_tk     uuid[];
  v_msgs   uuid[];
  v_uids   bigint[];
  v_tokens text[];
  v_fk     record;
  v_hit    boolean;
BEGIN
  IF p_user IS NULL THEN
    RAISE EXCEPTION '用户 id 不能为空' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_user AND status = 'deleted') THEN
    RAISE EXCEPTION '只能清除已注销的用户' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  IF EXISTS (SELECT 1 FROM admins WHERE user_id = p_user) THEN
    RAISE EXCEPTION '管理员账号不能清除' USING ERRCODE = 'invalid_parameter_value';
  END IF;

  v_counts := user_purge_counts(p_user);

  SELECT coalesce(array_agg(id), '{}') INTO v_subs FROM subscriptions WHERE user_id = p_user;
  SELECT coalesce(array_agg(DISTINCT s), '{}') INTO v_pinned FROM (
    SELECT subscription_id AS s FROM orders WHERE user_id = p_user AND subscription_id IS NOT NULL
    UNION
    SELECT subscription_id FROM gift_card_redemptions WHERE user_id = p_user AND subscription_id IS NOT NULL
  ) x;
  SELECT coalesce(array_agg(id), '{}') INTO v_drop FROM unnest(v_subs) AS id WHERE NOT (id = ANY (v_pinned));
  SELECT coalesce(array_agg(id), '{}') INTO v_tk FROM tickets WHERE user_id = p_user;
  SELECT coalesce(array_agg(id), '{}') INTO v_msgs FROM ticket_messages WHERE ticket_id = ANY (v_tk);
  SELECT coalesce(array_agg(u), '{}') INTO v_uids FROM (
    SELECT node_uid AS u FROM subscriptions WHERE id = ANY (v_subs)
    UNION
    SELECT grace_node_uid AS u FROM subscription_proxy_graces WHERE subscription_id = ANY (v_subs)
  ) u_all;
  -- 拦截记录只存令牌哈希（十六进制），要在删凭据之前取出来
  SELECT coalesce(array_agg(encode(token_hash, 'hex')), '{}') INTO v_tokens FROM subscription_credentials WHERE subscription_id = ANY (v_subs);

  -- 订阅名下的明细（保留的订阅行也清空明细）
  DELETE FROM node_user_traffic_hourly  WHERE subscription_id = ANY (v_subs);
  DELETE FROM node_usage_daily          WHERE subscription_id = ANY (v_subs);
  DELETE FROM node_alive_ips            WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_usage_daily  WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_fetch_log    WHERE subscription_id = ANY (v_subs);
  DELETE FROM quota_balances            WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_events       WHERE subscription_id = ANY (v_subs);
  DELETE FROM traffic_reset_logs        WHERE subscription_id = ANY (v_subs);
  DELETE FROM guard_sub_rule_hits       WHERE subscription_id = ANY (v_subs);
  DELETE FROM guard_sub_verdicts        WHERE subscription_id = ANY (v_subs);
  DELETE FROM access_daily              WHERE node_uid = ANY (v_uids);
  DELETE FROM access_packed_daily       WHERE node_uid = ANY (v_uids);
  DELETE FROM audit_daily               WHERE node_uid = ANY (v_uids);
  DELETE FROM guard_events              WHERE token_hash <> '' AND token_hash = ANY (v_tokens);
  DELETE FROM subscription_proxy_graces WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_credentials  WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_trials       WHERE user_id = p_user;
  DELETE FROM subscriptions             WHERE id = ANY (v_drop);
  UPDATE subscriptions SET label = NULL WHERE id = ANY (v_pinned);
  UPDATE orders SET subscription_label = NULL WHERE user_id = p_user AND subscription_label IS NOT NULL;

  DELETE FROM node_grants WHERE user_id = p_user;

  -- 工单
  DELETE FROM ticket_attachment_blobs  WHERE attachment_id IN (SELECT id FROM ticket_attachments WHERE ticket_id = ANY (v_tk) OR user_id = p_user);
  DELETE FROM ticket_attachments       WHERE ticket_id = ANY (v_tk) OR user_id = p_user;
  DELETE FROM telegram_ticket_messages WHERE ticket_id = ANY (v_tk);
  DELETE FROM ticket_message_revisions WHERE message_id = ANY (v_msgs);
  DELETE FROM ticket_messages          WHERE ticket_id = ANY (v_tk);
  DELETE FROM tickets                  WHERE id = ANY (v_tk);

  -- 通知、Telegram、验证码
  DELETE FROM notification_deliveries  WHERE user_id = p_user;
  DELETE FROM notification_inbox       WHERE user_id = p_user;
  DELETE FROM notification_preferences WHERE user_id = p_user;
  DELETE FROM notification_events      WHERE user_id = p_user;
  DELETE FROM telegram_bind_codes      WHERE user_id = p_user;
  DELETE FROM telegram_bindings        WHERE user_id = p_user;
  DELETE FROM verification_codes       WHERE user_id = p_user;

  -- 网关历史包含用户来源与复核证据，彻底删除时同事务清除。
  DELETE FROM guard_gateway_history WHERE user_id = p_user;

  -- 防御
  DELETE FROM guard_case_snapshots WHERE case_id IN (SELECT id FROM guard_cases WHERE user_id = p_user);
  DELETE FROM guard_cases          WHERE user_id = p_user;
  DELETE FROM guard_verdicts       WHERE user_id = p_user;
  DELETE FROM guard_rule_hits      WHERE user_id = p_user;
  DELETE FROM guard_login_sources  WHERE user_id = p_user;
  DELETE FROM guard_pull_daily     WHERE user_id = p_user;
  DELETE FROM guard_insider_account_events WHERE user_id = p_user;
  DELETE FROM guard_watch_member_events WHERE user_id = p_user;

  -- 迁入时的旧口令哈希（00093 的清理触发器挂在 user_passwords 上，没有口令行的用户清不到）
  DELETE FROM user_legacy_passwords WHERE user_id = p_user;

  -- 分销（00147）：申请里有联系方式，分销商行有备注与品牌名
  DELETE FROM reseller_applications WHERE user_id = p_user;
  DELETE FROM resellers             WHERE user_id = p_user;


  -- 提现收款账号：只留占位（列有非空与长度检查）
  UPDATE withdrawals SET payout_sealed = '\x00'::bytea WHERE user_id = p_user;

  -- replica 期间外键不跑：核对没有任何外键还指着删掉的订阅、工单、工单消息
  FOR v_fk IN
    SELECT c.conrelid::regclass AS tbl, c.confrelid::regclass AS ref, a.attname AS col
      FROM pg_constraint c
      JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
     WHERE c.contype = 'f' AND cardinality(c.conkey) = 1
       AND c.confrelid IN ('subscriptions'::regclass, 'tickets'::regclass, 'ticket_messages'::regclass)
       AND c.conrelid NOT IN ('node_user_traffic_hourly'::regclass, 'node_usage_daily'::regclass, 'node_alive_ips'::regclass,
                              'subscription_usage_daily'::regclass, 'subscription_fetch_log'::regclass, 'quota_balances'::regclass,
                              'subscription_events'::regclass, 'traffic_reset_logs'::regclass, 'subscription_credentials'::regclass,
                              'subscription_proxy_graces'::regclass,
                              'guard_sub_rule_hits'::regclass, 'guard_sub_verdicts'::regclass,
                              'telegram_ticket_messages'::regclass, 'ticket_message_revisions'::regclass)
  LOOP
    IF v_fk.ref = 'subscriptions'::regclass THEN
      EXECUTE format('SELECT EXISTS (SELECT 1 FROM %s WHERE %I = ANY ($1))', v_fk.tbl, v_fk.col) INTO v_hit USING v_drop;
    ELSIF v_fk.ref = 'tickets'::regclass THEN
      EXECUTE format('SELECT EXISTS (SELECT 1 FROM %s WHERE %I = ANY ($1))', v_fk.tbl, v_fk.col) INTO v_hit USING v_tk;
    ELSE
      EXECUTE format('SELECT EXISTS (SELECT 1 FROM %s WHERE %I = ANY ($1))', v_fk.tbl, v_fk.col) INTO v_hit USING v_msgs;
    END IF;
    IF v_hit THEN
      RAISE EXCEPTION '清除后 % 仍指向已删除的行，已整笔回滚', v_fk.tbl USING ERRCODE = 'integrity_constraint_violation';
    END IF;
  END LOOP;
  IF EXISTS (SELECT 1 FROM ticket_attachments a WHERE a.user_id = p_user) THEN
    RAISE EXCEPTION '清除后仍有数据指向已删除的行，已整笔回滚' USING ERRCODE = 'integrity_constraint_violation';
  END IF;

  RETURN v_counts;
END $$;
-- +goose StatementEnd

-- +goose Down
-- 先把 user_purge_counts 与 purge_user_data 退回 00218 版，再删 subscription_proxy_graces 表。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION user_purge_counts(p_user uuid) RETURNS jsonb
LANGUAGE sql STABLE
SET search_path = pg_catalog, public, pg_temp
AS $$
  WITH subs AS (SELECT id FROM subscriptions WHERE user_id = p_user),
       pinned AS (
         SELECT subscription_id AS id FROM orders WHERE user_id = p_user AND subscription_id IS NOT NULL
         UNION
         SELECT subscription_id FROM gift_card_redemptions WHERE user_id = p_user AND subscription_id IS NOT NULL
       ),
       tk AS (SELECT id FROM tickets WHERE user_id = p_user),
       uids AS (SELECT node_uid FROM subscriptions WHERE user_id = p_user),
       toks AS (SELECT encode(token_hash, 'hex') AS h FROM subscription_credentials WHERE subscription_id IN (SELECT id FROM subs))
  SELECT jsonb_build_object(
    'tickets',                (SELECT count(*) FROM tk),
    'ticket_messages',        (SELECT count(*) FROM ticket_messages WHERE ticket_id IN (SELECT id FROM tk)),
    'subscriptions_deleted',  (SELECT count(*) FROM subs WHERE id NOT IN (SELECT id FROM pinned)),
    'subscriptions_kept',     (SELECT count(*) FROM subs WHERE id IN (SELECT id FROM pinned)),
    'subscription_events',    (SELECT count(*) FROM subscription_events WHERE subscription_id IN (SELECT id FROM subs)),
    'subscription_traffic',   (SELECT count(*) FROM node_user_traffic_hourly WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM node_usage_daily WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM subscription_usage_daily WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM quota_balances WHERE subscription_id IN (SELECT id FROM subs)),
    'subscription_logs',      (SELECT count(*) FROM subscription_fetch_log WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM node_alive_ips WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM traffic_reset_logs WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM access_daily WHERE node_uid IN (SELECT node_uid FROM uids))
                            + (SELECT count(*) FROM access_packed_daily WHERE node_uid IN (SELECT node_uid FROM uids))
                            + (SELECT count(*) FROM audit_daily WHERE node_uid IN (SELECT node_uid FROM uids)),
    'subscription_credentials', (SELECT count(*) FROM subscription_credentials WHERE subscription_id IN (SELECT id FROM subs)),
    'notifications',          (SELECT count(*) FROM notification_inbox WHERE user_id = p_user)
                            + (SELECT count(*) FROM notification_events WHERE user_id = p_user)
                            + (SELECT count(*) FROM notification_deliveries WHERE user_id = p_user),
    'guard_records',          (SELECT count(*) FROM guard_cases WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_verdicts WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_rule_hits WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_login_sources WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_pull_daily WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_gateway_history WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_sub_rule_hits WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM guard_sub_verdicts WHERE subscription_id IN (SELECT id FROM subs))
                            + (SELECT count(*) FROM guard_insider_account_events WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_watch_member_events WHERE user_id = p_user)
                            + (SELECT count(*) FROM guard_events WHERE token_hash <> '' AND token_hash IN (SELECT h FROM toks)),
    'orders_kept',            (SELECT count(*) FROM orders WHERE user_id = p_user),
    'ledger_accounts_kept',   (SELECT count(*) FROM ledger_accounts WHERE owner_user_id = p_user),
    'commission_kept',        (SELECT count(*) FROM commission_entries WHERE referrer_user_id = p_user OR referee_user_id = p_user),
    'withdrawals_kept',       (SELECT count(*) FROM withdrawals WHERE user_id = p_user)
  );
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION purge_user_data(p_user uuid) RETURNS jsonb
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET session_replication_role = replica
AS $$
DECLARE
  v_counts jsonb;
  v_subs   uuid[];
  v_pinned uuid[];
  v_drop   uuid[];
  v_tk     uuid[];
  v_msgs   uuid[];
  v_uids   bigint[];
  v_tokens text[];
  v_fk     record;
  v_hit    boolean;
BEGIN
  IF p_user IS NULL THEN
    RAISE EXCEPTION '用户 id 不能为空' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_user AND status = 'deleted') THEN
    RAISE EXCEPTION '只能清除已注销的用户' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  IF EXISTS (SELECT 1 FROM admins WHERE user_id = p_user) THEN
    RAISE EXCEPTION '管理员账号不能清除' USING ERRCODE = 'invalid_parameter_value';
  END IF;

  v_counts := user_purge_counts(p_user);

  SELECT coalesce(array_agg(id), '{}') INTO v_subs FROM subscriptions WHERE user_id = p_user;
  SELECT coalesce(array_agg(DISTINCT s), '{}') INTO v_pinned FROM (
    SELECT subscription_id AS s FROM orders WHERE user_id = p_user AND subscription_id IS NOT NULL
    UNION
    SELECT subscription_id FROM gift_card_redemptions WHERE user_id = p_user AND subscription_id IS NOT NULL
  ) x;
  SELECT coalesce(array_agg(id), '{}') INTO v_drop FROM unnest(v_subs) AS id WHERE NOT (id = ANY (v_pinned));
  SELECT coalesce(array_agg(id), '{}') INTO v_tk FROM tickets WHERE user_id = p_user;
  SELECT coalesce(array_agg(id), '{}') INTO v_msgs FROM ticket_messages WHERE ticket_id = ANY (v_tk);
  SELECT coalesce(array_agg(node_uid), '{}') INTO v_uids FROM subscriptions WHERE id = ANY (v_subs);
  -- 拦截记录只存令牌哈希（十六进制），要在删凭据之前取出来
  SELECT coalesce(array_agg(encode(token_hash, 'hex')), '{}') INTO v_tokens FROM subscription_credentials WHERE subscription_id = ANY (v_subs);

  -- 订阅名下的明细（保留的订阅行也清空明细）
  DELETE FROM node_user_traffic_hourly WHERE subscription_id = ANY (v_subs);
  DELETE FROM node_usage_daily         WHERE subscription_id = ANY (v_subs);
  DELETE FROM node_alive_ips           WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_usage_daily WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_fetch_log   WHERE subscription_id = ANY (v_subs);
  DELETE FROM quota_balances           WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_events      WHERE subscription_id = ANY (v_subs);
  DELETE FROM traffic_reset_logs       WHERE subscription_id = ANY (v_subs);
  DELETE FROM guard_sub_rule_hits      WHERE subscription_id = ANY (v_subs);
  DELETE FROM guard_sub_verdicts       WHERE subscription_id = ANY (v_subs);
  DELETE FROM access_daily             WHERE node_uid = ANY (v_uids);
  DELETE FROM access_packed_daily      WHERE node_uid = ANY (v_uids);
  DELETE FROM audit_daily              WHERE node_uid = ANY (v_uids);
  DELETE FROM guard_events             WHERE token_hash <> '' AND token_hash = ANY (v_tokens);
  DELETE FROM subscription_credentials WHERE subscription_id = ANY (v_subs);
  DELETE FROM subscription_trials      WHERE user_id = p_user;
  DELETE FROM subscriptions            WHERE id = ANY (v_drop);
  UPDATE subscriptions SET label = NULL WHERE id = ANY (v_pinned);
  UPDATE orders SET subscription_label = NULL WHERE user_id = p_user AND subscription_label IS NOT NULL;

  DELETE FROM node_grants WHERE user_id = p_user;

  -- 工单
  DELETE FROM ticket_attachment_blobs  WHERE attachment_id IN (SELECT id FROM ticket_attachments WHERE ticket_id = ANY (v_tk) OR user_id = p_user);
  DELETE FROM ticket_attachments       WHERE ticket_id = ANY (v_tk) OR user_id = p_user;
  DELETE FROM telegram_ticket_messages WHERE ticket_id = ANY (v_tk);
  DELETE FROM ticket_message_revisions WHERE message_id = ANY (v_msgs);
  DELETE FROM ticket_messages          WHERE ticket_id = ANY (v_tk);
  DELETE FROM tickets                  WHERE id = ANY (v_tk);

  -- 通知、Telegram、验证码
  DELETE FROM notification_deliveries  WHERE user_id = p_user;
  DELETE FROM notification_inbox       WHERE user_id = p_user;
  DELETE FROM notification_preferences WHERE user_id = p_user;
  DELETE FROM notification_events      WHERE user_id = p_user;
  DELETE FROM telegram_bind_codes      WHERE user_id = p_user;
  DELETE FROM telegram_bindings        WHERE user_id = p_user;
  DELETE FROM verification_codes       WHERE user_id = p_user;

  -- 网关历史包含用户来源与复核证据，彻底删除时同事务清除。
  DELETE FROM guard_gateway_history WHERE user_id = p_user;

  -- 防御
  DELETE FROM guard_case_snapshots WHERE case_id IN (SELECT id FROM guard_cases WHERE user_id = p_user);
  DELETE FROM guard_cases          WHERE user_id = p_user;
  DELETE FROM guard_verdicts       WHERE user_id = p_user;
  DELETE FROM guard_rule_hits      WHERE user_id = p_user;
  DELETE FROM guard_login_sources  WHERE user_id = p_user;
  DELETE FROM guard_pull_daily     WHERE user_id = p_user;
  DELETE FROM guard_insider_account_events WHERE user_id = p_user;
  DELETE FROM guard_watch_member_events WHERE user_id = p_user;

  -- 迁入时的旧口令哈希（00093 的清理触发器挂在 user_passwords 上，没有口令行的用户清不到）
  DELETE FROM user_legacy_passwords WHERE user_id = p_user;

  -- 分销（00147）：申请里有联系方式，分销商行有备注与品牌名
  DELETE FROM reseller_applications WHERE user_id = p_user;
  DELETE FROM resellers             WHERE user_id = p_user;


  -- 提现收款账号：只留占位（列有非空与长度检查）
  UPDATE withdrawals SET payout_sealed = '\x00'::bytea WHERE user_id = p_user;

  -- replica 期间外键不跑：核对没有任何外键还指着删掉的订阅、工单、工单消息
  FOR v_fk IN
    SELECT c.conrelid::regclass AS tbl, c.confrelid::regclass AS ref, a.attname AS col
      FROM pg_constraint c
      JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
     WHERE c.contype = 'f' AND cardinality(c.conkey) = 1
       AND c.confrelid IN ('subscriptions'::regclass, 'tickets'::regclass, 'ticket_messages'::regclass)
       AND c.conrelid NOT IN ('node_user_traffic_hourly'::regclass, 'node_usage_daily'::regclass, 'node_alive_ips'::regclass,
                              'subscription_usage_daily'::regclass, 'subscription_fetch_log'::regclass, 'quota_balances'::regclass,
                              'subscription_events'::regclass, 'traffic_reset_logs'::regclass, 'subscription_credentials'::regclass,
                              'guard_sub_rule_hits'::regclass, 'guard_sub_verdicts'::regclass,
                              'telegram_ticket_messages'::regclass, 'ticket_message_revisions'::regclass)
  LOOP
    IF v_fk.ref = 'subscriptions'::regclass THEN
      EXECUTE format('SELECT EXISTS (SELECT 1 FROM %s WHERE %I = ANY ($1))', v_fk.tbl, v_fk.col) INTO v_hit USING v_drop;
    ELSIF v_fk.ref = 'tickets'::regclass THEN
      EXECUTE format('SELECT EXISTS (SELECT 1 FROM %s WHERE %I = ANY ($1))', v_fk.tbl, v_fk.col) INTO v_hit USING v_tk;
    ELSE
      EXECUTE format('SELECT EXISTS (SELECT 1 FROM %s WHERE %I = ANY ($1))', v_fk.tbl, v_fk.col) INTO v_hit USING v_msgs;
    END IF;
    IF v_hit THEN
      RAISE EXCEPTION '清除后 % 仍指向已删除的行，已整笔回滚', v_fk.tbl USING ERRCODE = 'integrity_constraint_violation';
    END IF;
  END LOOP;
  IF EXISTS (SELECT 1 FROM ticket_attachments a WHERE a.user_id = p_user) THEN
    RAISE EXCEPTION '清除后仍有数据指向已删除的行，已整笔回滚' USING ERRCODE = 'integrity_constraint_violation';
  END IF;

  RETURN v_counts;
END $$;
-- +goose StatementEnd

DROP TABLE IF EXISTS subscription_proxy_graces;
