-- +goose Up
-- 服务器组（2026-11-19 用户定）：几台入口机共用一个入口名，后台当一组显示。
-- 成员关系只有 servers.group_id 一列；在线状态沿用服务器心跳（节点端 pdnd 自己上报），组本身不存状态。
-- 属 node 模块，只有 node 的 repo 读写。

CREATE TABLE server_groups (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  name        text NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 64),
  -- 组共用的入口域名，只作显示，不参与下发
  domain      text CHECK (domain IS NULL OR (btrim(domain) <> '' AND char_length(domain) <= 253)),
  row_version bigint NOT NULL DEFAULT 1 CHECK (row_version > 0),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX server_groups_name_key ON server_groups (name);

ALTER TABLE servers
  ADD COLUMN group_id uuid REFERENCES server_groups(id) ON DELETE SET NULL;

CREATE INDEX servers_group_idx ON servers (group_id) WHERE group_id IS NOT NULL;

-- +goose Down

DROP INDEX servers_group_idx;
ALTER TABLE servers DROP COLUMN group_id;
DROP TABLE server_groups;
