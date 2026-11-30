-- +goose Up
-- 朋友版合并 P3.6（用户 2026-11-30 定）：会留下用户行踪或主动拦人的功能，装好以后缺省都不工作，管理员在后台打开才算数。
-- 属 settings（feature_switches 的三行）与 security（node_defense_settings 的缺省值）；编号是临时的，与别的 P3 步骤撞号时后合的一方改号。
--
-- 一、三个降级开关种成关闭（先例 00167；开关缺行按开启，所以必须种行）：
--   security.access_evidence  访问留证：面板收不收、存不存节点上报的「哪个账号从哪个来源连了哪个目标」。
--                             关着时面板不向节点声明 access_v1（节点不上传），已经连着的节点发来的也丢弃。
--   security.ip_intel_fetch   外部 IP 情报：面板去不去公网下载 ASN 表、Tor 出口名单、云厂商地址段。关着时定时任务直接返回，
--                             已经下载过的数据继续用，不删。
--   security.device_probe     设备特征上报：用户端登录后上报的浏览器与设备特征收不收。关着时接口回 503，不落库。
--
-- 二、节点防御缺省关：node_defense_settings.mode 的列缺省值 enforce → off；全局那一行只在从没被人改过（revision = 1）时改成 off。
--   revision 只有后台保存全局开关时才加一（节点池覆盖动的是 group_revision 与 push_revision），所以 revision = 1 就是「装好以后没人碰过」。
--   改过的部署（revision > 1）保持管理员选的值不动。改成 off 的同时取一个新的 push_revision：节点只接受更大的下发修订号。
--   节点池覆盖（node_defense_group_settings）不动：全局与覆盖逐级取最保守的一档，全局 off 时覆盖写什么都是 off。
--
-- 锁与耗时：feature_switches 只有个位数行；node_defense_settings 是单行表，改列缺省值只动系统表，不重写。瞬间完成。
-- 预检：无需。想知道这次升级会不会把节点防御关掉，先查 SELECT mode, revision FROM node_defense_settings;
-- 失败回滚：整个迁移一个事务，失败即全部回滚，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

INSERT INTO feature_switches (code, enabled, reason) VALUES
  ('security.access_evidence', false, '缺省关闭：要留证时在后台打开'),
  ('security.device_probe', false, '缺省关闭：要收设备特征时在后台打开'),
  ('security.ip_intel_fetch', false, '缺省关闭：要下载外部 IP 情报时在后台打开');

ALTER TABLE node_defense_settings ALTER COLUMN mode SET DEFAULT 'off';

UPDATE node_defense_settings
   SET mode = 'off',
       push_revision = nextval('node_defense_settings_push_seq')
 WHERE id AND revision = 1 AND mode <> 'off';

-- +goose Down
-- 退回上一版的缺省：列缺省值回 enforce；没被人改过（revision = 1）又是 off 的那一行，只可能是本迁移改的或新装时按新缺省写的，
-- 退回 enforce 就是上一版在同一个部署上的样子。管理员自己保存过的值不动。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

UPDATE node_defense_settings
   SET mode = 'enforce',
       push_revision = nextval('node_defense_settings_push_seq')
 WHERE id AND revision = 1 AND mode = 'off';

ALTER TABLE node_defense_settings ALTER COLUMN mode SET DEFAULT 'enforce';

DELETE FROM feature_switches
 WHERE code IN ('security.access_evidence', 'security.device_probe', 'security.ip_intel_fetch');
