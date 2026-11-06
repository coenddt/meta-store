# Changelog

## Unreleased

### Breaking（GET 校验落地 / 回滚预检与 actor / 错误按类型分档）

- **GET `/meta/defs` 与 `/meta/workflowDefs`**：`name` 查询参数**出现但为空白**（`?name=` / `?name=%20`）→
  `400 BAD_REQUEST`。此前 spec 标注了 400 但实现从不校验，静默退化为返回全量列表。
- **`POST /meta/defs/:name/rollback` 与 `/meta/workflowDefs/:name/rollback`**：控制面**先预检**目标版本
  （`store.listDefs` / `listWorkflowDefs`），不存在 → `404 NOT_FOUND`；此前依赖宿主错误文案 `版本不存在` 分档为 400。
- **rollback 透传 `actor`**：`rollbackTo` / `rollbackWorkflowTo` 收到 `actor` 后落到新版本行 `createdBy`；
  此前请求体里的 `actor` 被丢弃（回滚行 createdBy 恒为空）。
- **错误分档改为按类型**：`err.name === 'MetaDefError'` → 400；`11000 / DUPLICATE_KEY` → 409；
  删除按 `message` 字符串匹配「不可持久化」「版本不存在」的分支（文案一变映射就失效）。

### Changed

- `nodejs-store` 依赖 `^3.3.0 → ^5.1.3`（与自检结论一致：3.3.0 无法命中 5.x 宿主的 metadef 契约）。

### Added

- `node/test/contract.test.js`：真实 MongoDB 契约测试 —— GET 空白 name 400（两个端点）、rollback 版本 99 → 404、
  rollback `actor: 'carol'` → 新版本行 `createdBy = 'carol'`、同 `_id` 重复插入触发 E11000 → 409。
- `.github/workflows/ci.yml`：push / PR 触发，`mongo:7` service，跑 `npm test`（三个真实库测试文件不再 skip）。
