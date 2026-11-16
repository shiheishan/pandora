# 上下文与工程入口整理（2026-11-14）

## 已执行

- 根CLAUDE.md从13277字节降至4427字节（约67%），保留安全、权限、分层、金额、迁移、公开仓库、发布及验证边界；工程细节迁至engineering-reference.md按需读取。
- 删除常驻说明里的旧Mac/Homebrew假设及10月阶段叙述；明确Windows + Git Bash + WSL，不据旧文档判断软件是否存在。
- 明确STATUS当前事实、TASKS任务、账本历史三者分工；不再要求每次实现改动都扩写规则，只在契约变化时同步。
- 维护者私有release/README.md加入当前入口、真实退出码和四类验收状态说明；新增LEGACY-ENTRYPOINTS.md。历史脚本未删除、移动或修改。

## 发现但未重复处理

- 当前主目录原在deploy-manual-order-20261111旧分支，非main；本次新建chore/context-entry-cleanup-20261114，不改变main或其他工作区。
- 规则精简会话已有成果：00f8a06bd及此前规则提交、a809b441a决策文档，报告称规则198690字节；本次核实提交存在，但00f8a06bd不在当前main祖先链。另有docs/rules-on-main分支。不能把已有成果说成已在当前工作区生效；本批不覆盖或重复合并模块规则。
- 原有未提交文件.claude/rules/module-report-audit.md完整保留。
- memory-curation技能仍把zcode目录/Codex状态文件当唯一来源；应改为先识别当前宿主和项目入口。本批未改用户级技能：项目规定技能修改要走skill-creator，而本轮未提供该技能入口。

## 后续合入 main（用户确认后执行）

- 本批根说明与参考文档已合入本地 main：45628b243（源提交 f487f345f）。
- 复用基于main的规则路径拆分：2fb524c32、3c909c90d；防御HTTP规则冲突以main现行正文为准搬到新文件，未丢弃后来改动。未合入早期200KB全文压缩分支，避免覆盖新规则。
- 合入后77份规则，共1041604字节；这是路径拆分，不是总字节压缩，不能宣称规则已降到200KB。根说明4427字节。
- 验证：所有规则保留paths头、无冲突标记；git diff --check通过；相对合入前main，panel/pdnd/nodeapi产品文件零变化；提交钩子公开与私有gitleaks通过。
- main工作区原有未跟踪panel/pandora未动；原目录module-report-audit.md的未提交改动未动。主目录仍在整理分支，未强行切换到另一个工作区已检出的main。

## 未做及边界

- 没改settings.json、权限、模型、hooks、MCP连接或凭据；工具定义成本不是删项目文档能解决的。
- 没重建产品、发版、操作线上、修改STATUS线上版本或删除任何历史资源。
- 早期200KB全文精简与docs/decisions.md仍未合入；本次仅整合较新的路径拆分，未修改用户级技能，也未实测新窗口的token节省。
- 这批只减少以后常驻/按需加载成本，不能撤回当前会话已加载的历史，也未承诺具体token费用下降比例。
