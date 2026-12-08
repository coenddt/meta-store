# meta-store-go

定义控制面的 Go HTTP 库，覆盖 `/meta/health`、schema 与 workflow 定义的列表/发布/回滚共 7 个端点。

## 接入

```go
server, err := metastore.NewServer(metastore.Config{
    Tenant: "t1", Env: "dev", ReloadHook: "http://127.0.0.1:3000/-/reload",
}, schemaStore, workflowStore)
listener, err := metastore.Listen(server, 8600)
defer listener.Close(context.Background())
```

`DefinitionStore` 与 `WorkflowDefinitionStore` 是宿主持久化端口。Go 宿主目前没有内建 `__schemaDef` / `__workflowDef` 的 `persist/list/rollback` 实现，因此本库只完成控制面编排，不直接操作 SQLite 表；未注入某一族存储时，该族请求返回明确的 `*_NOT_CONFIGURED` 500 错误。

## 已验证

- 单 `(tenant, env)` 配置 fail-fast；健康检查、成功 `{data}` 壳与无 error 字段。
- 发布 body/defn.name/纯 JSON 校验；空白 `name` 查询参数 400；version 必须为整数。
- 回滚先列历史并预检目标版本，不存在返回 404 `NOT_FOUND` 与 `metadef: 版本不存在 <name>@<v>`；存在时调用宿主追加式回滚。
- `ERR_PERMISSION`/`no_context` → 403，唯一键冲突 → 409，`MetaDefError`/`INVALID_BODY` → 400，其余错误保留宿主 code。
- 未配置 reload hook 时显式告警（可注入 `Warn`），配置后非 2xx 返回 `ERR_RELOAD_FAILED`，不重试、不吞错。
- workflow 族复用同一校验与错误链，并有独立路由测试。

## 待核实 / 未实现

- 未实现 MongoDB bootstrap、`ensureBuiltins` 与真实定义表存储；需要新增 Go 宿主的 metadef 持久化适配器后才能端到端发布/恢复。
- `ContainsFunction` 在 Go 中只能拒绝非 JSON 的宿主值；JavaScript 函数无法跨 JSON 进入本库，`fnRef` 约定由宿主注册时解释。
- 未实现进程环境变量读取与 `main` 命令；当前作为库嵌入部署，`LoadConfig` 只接收已解析值。
- 真实并发同版本冲突、Mongo 11000 与 SQLite UNIQUE 映射需在存储适配器集成测试中复核。

测试：`go test ./... -count=1 -cover`，无需外部数据库。
