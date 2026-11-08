# Changelog

## Unreleased

### Breaking（GET 校验落地：空白 name → 400）

- **GET `/meta/defs` 与 `/meta/workflowDefs`**：`name` 查询参数**出现但为空白**（`?name=` / `?name=%20`）→
  `400 BAD_REQUEST`。此前 spec 标注了 400 但实现从不校验，静默退化为返回全量列表。

### Changed（非破坏：rollback 预检 / actor 透传 / 错误按类型分档）

- **rollback 目标版本预检**：控制面先查 `store.listDefs` / `listWorkflowDefs`，按「版本是否存在」判定；
  对外仍是 **400 `BAD_REQUEST` + 原错误文案 `metadef: 版本不存在 <name>@<version>`**，状态码与 message 均不变。
  本次只把判据从「宿主错误文案」换成「版本是否存在」——文案一改就误判才是真毛病。
- **rollback 透传 `actor`**：`rollbackTo` / `rollbackWorkflowTo` 收到 `actor` 后落到新版本行 `createdBy`；
  此前请求体里的 `actor` 被丢弃（回滚行 createdBy 恒为空）。纯新增行为，旧调用不受影响。
- **错误分档改为按类型**：`err.name === 'MetaDefError'` → 400；`11000 / DUPLICATE_KEY` → 409；
  删除按 `message` 字符串匹配「不可持久化」「版本不存在」的分支（文案一变映射就失效）。
  状态码与消息透传行为与旧版一致。

### Changed

- `nodejs-store` 依赖 `^3.3.0 → ^5.1.3`（与自检结论一致：3.3.0 无法命中 5.x 宿主的 metadef 契约）。

### Added

- `node/test/contract.test.js`：真实 MongoDB 契约测试 —— GET 空白 name 400（两个端点）、
  rollback 版本 99 → 400 + 原文案、rollback `actor: 'carol'` → 新版本行 `createdBy = 'carol'`、
  同 `_id` 重复插入触发 E11000 → 409。
- `node/test/contract.test.js`：宿主文案变化（模拟英文 `version not found`）时版本不存在仍由预检判定、不调宿主；
  版本存在但内容有问题时 400 且原错误文案原样透传。
- `.github/workflows/ci.yml`：push / PR 触发，`mongo:7` service，跑 `npm test`（三个真实库测试文件不再 skip）。
