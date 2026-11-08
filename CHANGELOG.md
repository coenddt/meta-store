# Changelog

## 0.3.0 (2026-11-08)

目标版本 **0.3.0**（本版唯一破坏项是 GET 空 `name` 回 400；rollback 预检与错误分档均为非破坏）。

### Breaking

- **GET `/meta/defs` 与 `GET /meta/workflowDefs`：`name` 参数出现但为空或空白 → `400 BAD_REQUEST`。**
  `v0.2.5` 对 `?name=` 不做校验，原样透传给 `listDefs`，返回 200 + 空数组，调用方容易把它当作「列全部」。
  - **下游要动的地方**：把「空 name 表示列全部」改为**省略 name 参数**——`GET /meta/defs`，
    而不是 `GET /meta/defs?name=`；
  - 直接透传用户输入的调用方需先做非空校验（如 `name.trim()` 非空），否则会收到 400。

### Changed

- **rollback 目标版本预检**：`rollback` / `rollbackWorkflow` 改为控制面先 `listDefs` / `listWorkflowDefs`
  查「这个版本到底存不存在」。对外仍是 **404 `NOT_FOUND` + 原错误文案 `metadef: 版本不存在 <name>@<version>`**，
  状态码与 message 都不变，下游无需改动。原先靠宿主错误文案正则分档（文案一改就误判）已移除；
  版本不存在时不再调用宿主 `rollbackTo`。
- **错误按类型分档**：`MetaDefError` / `INVALID_BODY` → 400；Mongo `11000` / `DUPLICATE_KEY` → 409；
  权限 → 403。删除按 `message` 文案匹配「不可持久化」「版本不存在」的分支，宿主措辞变化不再影响映射。
- **rollback 支持可选 `actor`**：`rollbackTo` / `rollbackWorkflowTo` 透传 `actor` 到新版本行 `createdBy`；
  不传时行为与旧版一致（`createdBy` 为空串）。
- `nodejs-store` 依赖 `^3.3.0 → ^5.1.3`（3.3.0 无法命中 5.x 宿主的 metadef 契约）。

### Added

- `node/test/contract.test.js`：真实 MongoDB 契约用例 —— GET 空白 name → 400（两个端点）、
  rollback 版本不存在 → 404 + 原文案、版本存在但内容有问题 → 400 + 原文案原样透传、
  宿主文案变化（模拟英文 `version not found`）仍由预检正确判定且不调用宿主、rollback `actor` → 新行 `createdBy`、
  同 `_id` 重复插入触发 E11000 → 409。
- `.github/workflows/ci.yml`：push / PR 触发，`mongo:7` service，跑 `npm test`（三个真实库测试文件不再 skip）。
