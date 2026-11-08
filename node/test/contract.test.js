'use strict';

/**
 * meta-store 契约测试（真实 Mongo）：GET 400 / rollback 404 / rollback actor / 409 冲突链路。
 *
 * 需本地 Mongo（默认 mongodb://127.0.0.1:27017；可用 MONGO_URI 覆盖）；
 * 不可达时跳过（不误报失败）。独立库 `meta_store_contract`，跑完 dropDatabase。
 * 规范依据：spec/00-protocol.md「端点契约 / 错误 → 状态码映射」。
 */

const test = require('node:test');
const assert = require('node:assert');
const { MongoClient } = require('mongodb');
const { init, store, metadef } = require('nodejs-store');
const { createServer, mapError } = require('../src/index');

const URI = process.env.MONGO_URI || 'mongodb://127.0.0.1:27017';
const DB = 'meta_store_contract';
const CFG = { tenant: 't-contract', env: 'dev', dbName: DB, mongoUri: URI, reloadHook: null };

async function canConnect() {
  const c = new MongoClient(URI, { serverSelectionTimeoutMS: 1500 });
  try {
    await c.connect();
    await c.db(DB).command({ ping: 1 });
    return true;
  } catch {
    return false;
  } finally {
    await c.close().catch(() => {});
  }
}

/** 起一个真实控制面（真实 Mongo + 宿主 store），跑完关停并清库 */
async function withServer(fn) {
  const client = new MongoClient(URI);
  await client.connect();
  const db = client.db(DB);
  await db.dropDatabase();
  await init(db);
  store.ensureBuiltins();
  const server = createServer(CFG);
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  const base = `http://127.0.0.1:${server.address().port}`;
  const call = async (method, path, payload) => {
    const r = await fetch(base + path, {
      method,
      headers: payload === undefined ? {} : { 'content-type': 'application/json' },
      body: payload === undefined ? undefined : JSON.stringify(payload),
    });
    return { status: r.status, json: await r.json() };
  };
  try {
    await fn({ base, call, db });
  } finally {
    await new Promise((r) => server.close(r));
    if (typeof store.flushFeedback === 'function') await store.flushFeedback();
    await db.dropDatabase();
    await client.close();
  }
}

test('GET 端点 name 为空 ⇒ 400（spec/00 GET 400 分支，不再静默返回空列表）', async (t) => {
  if (!(await canConnect())) return t.skip('本地 Mongo 不可达，跳过');
  await withServer(async ({ call }) => {
    const a = await call('GET', '/meta/defs?name=');
    assert.equal(a.status, 400);
    assert.equal(a.json.error.code, 'BAD_REQUEST');
    const b = await call('GET', '/meta/workflowDefs?name=%20');
    assert.equal(b.status, 400);
    assert.equal(b.json.error.code, 'BAD_REQUEST');
  });
});

test('rollback 版本不存在 ⇒ 400 + 原错误文案（对外契约不变，判据是版本是否存在）', async (t) => {
  if (!(await canConnect())) return t.skip('本地 Mongo 不可达，跳过');
  await withServer(async ({ call }) => {
    const r = await call('POST', '/meta/defs/Order/rollback', { version: 99 });
    assert.equal(r.status, 400);
    assert.equal(r.json.error.code, 'BAD_REQUEST');
    assert.equal(r.json.error.message, 'metadef: 版本不存在 Order@99');
  });
});

test('宿主文案变化不影响判定：版本不存在时不调 rollbackTo，仍回原文案', async (t) => {
  if (!(await canConnect())) return t.skip('本地 Mongo 不可达，跳过');
  await withServer(async ({ call }) => {
    const original = store.rollbackTo;
    let calls = 0;
    // 模拟宿主把文案改成英文：靠文案分档的实现会误判；预检实现不受影响
    store.rollbackTo = async () => {
      calls += 1;
      throw Object.assign(new Error('version 99 not found (host wording changed)'), { name: 'MetaDefError' });
    };
    try {
      const r = await call('POST', '/meta/defs/Order/rollback', { version: 99 });
      assert.equal(r.status, 400);
      assert.equal(r.json.error.message, 'metadef: 版本不存在 Order@99');
      assert.equal(calls, 0, '版本不存在必须由预检判定，不得调用宿主');
    } finally {
      store.rollbackTo = original;
    }
  });
});

test('版本存在但内容有问题 ⇒ 400 且原错误文案原样透传', async (t) => {
  if (!(await canConnect())) return t.skip('本地 Mongo 不可达，跳过');
  await withServer(async ({ call }) => {
    const v1 = await call('POST', '/meta/defs', {
      defn: { name: 'Order', fields: { title: { type: 'string' } } },
    });
    assert.equal(v1.status, 200);
    const original = store.rollbackTo;
    store.rollbackTo = async () => {
      throw Object.assign(new Error('defn 内容非法：字段类型不合法'), { name: 'MetaDefError' });
    };
    try {
      const r = await call('POST', '/meta/defs/Order/rollback', { version: 1 });
      assert.equal(r.status, 400);
      assert.equal(r.json.error.code, 'BAD_REQUEST');
      assert.equal(r.json.error.message, 'defn 内容非法：字段类型不合法');
    } finally {
      store.rollbackTo = original;
    }
  });
});

test('rollback 透传 actor ⇒ 新版本行 createdBy = actor', async (t) => {
  if (!(await canConnect())) return t.skip('本地 Mongo 不可达，跳过');
  await withServer(async ({ call }) => {
    const v1 = await call('POST', '/meta/defs', {
      defn: { name: 'Order', fields: { title: { type: 'string' } } },
      actor: 'alice',
    });
    assert.equal(v1.status, 200);
    assert.equal(v1.json.data.version, 1);
    assert.equal(v1.json.data.createdBy, 'alice');

    const v2 = await call('POST', '/meta/defs', {
      defn: { name: 'Order', fields: { title: { type: 'string' }, amount: { type: 'float' } } },
      actor: 'bob',
    });
    assert.equal(v2.status, 200);
    assert.equal(v2.json.data.version, 2);

    const rb = await call('POST', '/meta/defs/Order/rollback', { version: 1, actor: 'carol' });
    assert.equal(rb.status, 200);
    assert.equal(rb.json.data.version, 3, '回滚为追加式新版本');
    assert.equal(rb.json.data.createdBy, 'carol', 'rollback 必须透传 actor');
  });
});

test('409 冲突链路：同 (tenant,env,name,version) 二次写入 → E11000 → mapError 409/CONFLICT', async (t) => {
  if (!(await canConnect())) return t.skip('本地 Mongo 不可达，跳过');
  await withServer(async () => {
    const row = {
      _id: metadef.defId(CFG.tenant, CFG.env, 'Race', 1),
      tenant: CFG.tenant,
      env: CFG.env,
      name: 'Race',
      version: 1,
      defn: { name: 'Race', fields: { a: { type: 'string' } } },
      status: 'active',
      createdBy: '',
    };
    await store.insert('__schemaDef', row);
    let err = null;
    try {
      // 等价于并发写同版本时后到者的 insert：自然键冲突由存储层收口
      await store.insert('__schemaDef', { ...row });
    } catch (e) {
      err = e;
    }
    assert.ok(err, '同版本二次写入必须冲突，不得静默覆盖');
    const mapped = mapError(err);
    assert.equal(mapped.status, 409);
    assert.equal(mapped.code, 'CONFLICT');
  });
});
