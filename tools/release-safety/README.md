# 发版安全调研的复现脚本（研究分支，不合进 dev）

- `panel/deploy/upgrade_safety_mock_test.sh`：install 与 upgrade 出事时的 7 个场景（A–G），断言修好以后应有的样子。
  `UPGRADE_SH=<dev 上的 upgrade.sh> bash panel/deploy/upgrade_safety_mock_test.sh` 全红，对着本分支的 upgrade.sh 全绿（约 3.5 分钟）。
- `e1-down-blocked.sh <pandora>`：真 PG18 上，00220 之后出现一条退款先到的挂账案，`migrate down --to 219` 就退不动。
- `e2-data-dependent-migration.sh <最高 220 的 pandora> <加了 00221、00222 的 pandora>`：空库上 up→down→up 全过，
  有数据的库上第二条迁移失败、停在 221，新程序 `migrate down --to 220` 退回后表指纹与升级前相同。
  新程序这样编：在一个工作树里把本目录的两个 `.sql` 拷进 `panel/db/migrations/`，`cd panel && go build -o <路径> ./cmd/pandora`。

两个 PG 脚本用 orb 数据基座的 `pandora-dev-postgres` 容器（`sudo docker exec`），各自建一次性库、用完删掉。
