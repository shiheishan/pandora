---
paths:
  - "panel/internal/module/settings/**"
  - "panel/db/migrations/**"
---

# 发布开关（2026-11-12 二次升级批 1）

合进 main 但还不想开的功能，用现有 `feature_switches` 关着发，不留分支等发布。不另造开关机制。

- code 写成 `release.<板块>.<功能>`；迁移种一行 `enabled=false`，`reason` 写「上线验收后打开」；加进 `SeedSwitches`。
- `SwitchEnabled` 缺行按开，所以必须由迁移种行；读开关出错时新功能按关处理。
- 在后台「安全 → 开关」打开；验收稳定后删掉开关和关闭分支，迁移删行，不留死代码。
