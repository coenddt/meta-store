'use strict';

/**
 * meta-store — 定义控制面服务（单 `(tenant, env)` 实例）
 *
 * 语义依据：../spec/00-protocol.md（端点 / 响应壳 / 错误映射唯一事实源）。
 * 本层零业务语义：只编排转发 `nodejs-store` 的 metadef 面（store.persistDef /
 * listDefs / loadDefs / rollbackTo）；不直接读写 DB 表。
 *
 * 零 Web 框架依赖：HTTP 用 `node:http`；首版只绑 127.0.0.1（外网暴露交部署层）。
 */

const http = require('node:http');
const { MongoClient } = require('mongodb');
const { init, store } = require('nodejs-store');
const { loadConfig } = require('./config');

/** 发送 JSON 响应（响应壳：成功 {data}，失败 {error:{code,message}}） */
function send(res, status, payload) {
  const body = JSON.stringify(payload);
  res.writeHead(status, { 'content-type': 'application/json; charset=utf-8' });
  res.end(body);
}

/** 读取请求体 → JSON 对象（空体/非法 JSON → null） */
function readJsonBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => {
      const raw = Buffer.concat(chunks).toString('utf8').trim();
      if (!raw) return resolve(null);
      try {
        resolve(JSON.parse(raw));
      } catch (e) {
        reject(Object.assign(new Error(`请求体非法 JSON: ${e.message}`), { code: 'INVALID_BODY' }));
      }
    });
    req.on('error', reject);
  });
}

/** defn 是否内嵌函数值（计算列 fn/asyncFn 等）：定义必须为可跨进程序列的纯 JSON */
function containsFunction(value, seen = new Set()) {
  if (typeof value === 'function') return true;
  if (!value || typeof value !== 'object' || seen.has(value)) return false;
  seen.add(value);
  return Object.values(value).some((v) => containsFunction(v, seen));
}

/** 错误 → {status, code, message}（spec/00 映射表；message 原样透传，不圆场） */
function mapError(err) {
  const message = err && err.message != null ? String(err.message) : null;
  const code = (err && (err.code || err.name)) || 'INTERNAL';
  if (message && message.startsWith('ERR_PERMISSION:')) {
    return { status: 403, code: 'PERMISSION', message };
  }
  // 权限类同档：NoContext（requireContext 开启且 ctx 缺失）—— host 以 machine code
  // `no_context` 承载（已剥前缀），字符串通道 host 保留 `ERR_NO_CONTEXT:` 前缀 ⇒ 403。
  if ((err && err.code === 'no_context') || (message && message.startsWith('ERR_NO_CONTEXT:'))) {
    return { status: 403, code: 'NO_CONTEXT', message };
  }
  if (code === 11000 || code === 'DUPLICATE_KEY' || /duplicate key|UNIQUE constraint failed/i.test(message || '')) {
    return { status: 409, code: 'CONFLICT', message };
  }
  if (code === 'INVALID_BODY') {
    return { status: 400, code: 'BAD_REQUEST', message };
  }
  // 定义层契约失败（defn.name 缺失 / 含回调不可持久化 / 版本内容非法）一律 400。
  // 用错误类型判定，不依赖 message 文案（文案随宿主措辞变化即失配）。
  // 「版本不存在」由 handler 在调用宿主前按「版本是否存在」预检，不落这里。
  if (err && err.name === 'MetaDefError') {
    return { status: 400, code: 'BAD_REQUEST', message };
  }
  return { status: 500, code, message };
}

/** 读取并校验 GET 的 name 查询参数：缺省 ⇒ undefined；出现但为空/空白 ⇒ 抛 400（spec/00 GET 400 分支） */
function readNameQuery(query) {
  const name = query.get('name');
  if (name === null) return undefined;
  if (!name.trim()) {
    const err = new Error('name 参数不得为空（缺省表示列出全部定义）');
    err.code = 'INVALID_BODY';
    throw err;
  }
  return name;
}

/**
 * 发布后触发协议重装配钩子（04 §4.2）。
 * - 未配置 META_RELOAD_HOOK：publish 仍成功，但以告警留痕（新定义对协议面不可见，禁静默）；
 * - 配置了但返回非 2xx：显式抛 `ERR_RELOAD_FAILED`（不吞、不重试）。
 */
async function afterPublish(cfg) {
  if (!cfg.reloadHook) {
    // eslint-disable-next-line no-console
    console.warn('meta-store: 未配置 META_RELOAD_HOOK，新定义对协议面不可见（需手动重装配）');
    return;
  }
  const r = await fetch(cfg.reloadHook, { method: 'POST' });
  if (!r.ok) {
    const err = new Error(`ERR_RELOAD_FAILED: ${r.status}`);
    err.code = 'ERR_RELOAD_FAILED';
    throw err;
  }
}

/** 端点表：method + 路径正则（捕获组为路径参数）→ 处理函数 */
function buildRoutes(cfg) {
  return [
    {
      method: 'GET',
      pattern: /^\/meta\/health$/,
      handler: async () => ({ status: 200, data: { ok: true, tenant: cfg.tenant, env: cfg.env } }),
    },
    {
      method: 'GET',
      pattern: /^\/meta\/defs$/,
      handler: async ({ query }) => {
        const name = readNameQuery(query);
        const rows = await store.listDefs({
          tenant: cfg.tenant,
          env: cfg.env,
          name,
        });
        return { status: 200, data: rows };
      },
    },
    {
      method: 'POST',
      pattern: /^\/meta\/defs$/,
      handler: async ({ body }) => {
        if (!body || typeof body !== 'object' || Array.isArray(body)) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: '请求体须为 JSON 对象 {defn, actor?}' } };
        }
        if (!body.defn || typeof body.defn !== 'object' || typeof body.defn.name !== 'string' || !body.defn.name) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: '缺 defn 或 defn.name（非空字符串）' } };
        }
        if (containsFunction(body.defn)) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: 'defn 含函数值，不可持久化（计算列/回调请写 fnRef 字符串，见 spec/00）' } };
        }
        const row = await store.persistDef(body.defn, {
          tenant: cfg.tenant,
          env: cfg.env,
          actor: body.actor,
        });
        await afterPublish(cfg);
        return { status: 200, data: row };
      },
    },
    {
      method: 'POST',
      pattern: /^\/meta\/defs\/([^/]+)\/rollback$/,
      handler: async ({ params, body }) => {
        if (!body || typeof body !== 'object' || Array.isArray(body) || body.version == null) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: '缺 version' } };
        }
        const version = Number(body.version);
        if (!Number.isInteger(version)) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: `version 须为整数，收到 ${body.version}` } };
        }
        const name = decodeURIComponent(params[0]);
        // 对外仍是 400 + 原错误文案；判据是「这个版本到底存不存在」，不靠宿主错误文案分档
        const history = await store.listDefs({ tenant: cfg.tenant, env: cfg.env, name });
        if (!history.some((r) => r.version === version)) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: `metadef: 版本不存在 ${name}@${version}` } };
        }
        const row = await store.rollbackTo({
          tenant: cfg.tenant,
          env: cfg.env,
          name,
          version,
          actor: body.actor,
        });
        await afterPublish(cfg);
        return { status: 200, data: row };
      },
    },
    {
      method: 'GET',
      pattern: /^\/meta\/workflowDefs$/,
      handler: async ({ query }) => {
        const name = readNameQuery(query);
        const rows = await store.listWorkflowDefs({
          tenant: cfg.tenant, env: cfg.env, name,
        });
        return { status: 200, data: rows };
      },
    },
    {
      method: 'POST',
      pattern: /^\/meta\/workflowDefs$/,
      handler: async ({ body }) => {
        if (!body || typeof body !== 'object' || Array.isArray(body)) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: '请求体须为 JSON 对象 {defn, actor?}' } };
        }
        if (!body.defn || typeof body.defn !== 'object' || typeof body.defn.name !== 'string' || !body.defn.name) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: '缺 defn 或 defn.name（非空字符串）' } };
        }
        if (containsFunction(body.defn)) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: 'defn 含函数值，不可持久化（计算列/回调请写 fnRef 字符串，见 spec/00）' } };
        }
        const row = await store.persistWorkflowDef(body.defn, {
          tenant: cfg.tenant, env: cfg.env, actor: body.actor,
        });
        await afterPublish(cfg);
        return { status: 200, data: row };
      },
    },
    {
      method: 'POST',
      pattern: /^\/meta\/workflowDefs\/([^/]+)\/rollback$/,
      handler: async ({ params, body }) => {
        if (!body || typeof body !== 'object' || Array.isArray(body) || body.version == null) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: '缺 version' } };
        }
        const version = Number(body.version);
        if (!Number.isInteger(version)) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: `version 须为整数，收到 ${body.version}` } };
        }
        const name = decodeURIComponent(params[0]);
        const history = await store.listWorkflowDefs({ tenant: cfg.tenant, env: cfg.env, name });
        if (!history.some((r) => r.version === version)) {
          return { status: 400, error: { code: 'BAD_REQUEST', message: `metadef: 版本不存在 ${name}@${version}` } };
        }
        const row = await store.rollbackWorkflowTo({
          tenant: cfg.tenant, env: cfg.env, name, version, actor: body.actor,
        });
        await afterPublish(cfg);
        return { status: 200, data: row };
      },
    },
  ];
}

/** 组装未监听的 http.Server（配置注入 tenant/env；store 由 bootstrap 预先 init） */
function createServer(cfg) {
  const routes = buildRoutes(cfg);
  return http.createServer(async (req, res) => {
    try {
      const url = new URL(req.url, `http://${req.headers.host || '127.0.0.1'}`);
      const route = routes.find((r) => r.method === req.method && r.pattern.test(url.pathname));
      if (!route) {
        return send(res, 404, { error: { code: 'NOT_FOUND', message: `未命中端点: ${req.method} ${url.pathname}` } });
      }
      const body = req.method === 'POST' ? await readJsonBody(req) : null;
      const out = await route.handler({ req, res, url, params: url.pathname.match(route.pattern).slice(1), query: url.searchParams, body });
      if (out.error) return send(res, out.status, { error: out.error });
      return send(res, out.status, { data: out.data });
    } catch (err) {
      const mapped = mapError(err);
      return send(res, mapped.status, { error: { code: mapped.code, message: mapped.message } });
    }
  });
}

/** 连接数据源 + 自举内建定义表 + 接线反馈落库（返回待关闭的 MongoClient） */
async function bootstrap(cfg) {
  const client = new MongoClient(cfg.mongoUri);
  await client.connect();
  await init(client.db(cfg.dbName));
  store.ensureBuiltins();
  // A6：降级/拦截事件落内建 __feedback（带本实例 (tenant, env) 标签），不再只落 stderr
  store.setFeedbackMeta({ tenant: cfg.tenant, env: cfg.env });
  store.enableFeedbackTable();
  return client;
}

async function main() {
  const cfg = loadConfig();
  const client = await bootstrap(cfg);
  const server = createServer(cfg);
  await new Promise((resolve) => server.listen(cfg.port, '127.0.0.1', resolve));
  const { port } = server.address();
  // eslint-disable-next-line no-console
  console.log(`meta-store listening on http://127.0.0.1:${port} (tenant=${cfg.tenant} env=${cfg.env})`);
  const shutdown = async () => {
    await new Promise((r) => server.close(r));
    await store.flushFeedback();   // 退出前收口在途反馈落库（A3残留 / D8）
    await client.close();
  };
  process.on('SIGINT', shutdown);
  process.on('SIGTERM', shutdown);
  return { server, client };
}

if (require.main === module) {
  main().catch((err) => {
    // eslint-disable-next-line no-console
    console.error(err);
    process.exit(1);
  });
}

module.exports = { createServer, bootstrap, mapError, loadConfig };
