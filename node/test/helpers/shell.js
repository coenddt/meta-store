'use strict';

/**
 * meta-store 测试共享壳：node:test 断言 re-export + Mongo 可达试探 + 控制面起停样板。
 * 收编 contract / hot-reload / smoke / workflow-defs 四文件的重复样板
 * （canConnect / post / 启动收尾 / rollbackTo 桩）；语义零改动：各段逐字参数化，
 * 调用时机与断言不变。
 */

const { MongoClient } = require('mongodb');
const { init, store, metadef } = require('nodejs-store');
const { createServer, mapError } = require('../../src/index');

/** Mongo 可达试探（不可达 ⇒ false，调用方 t.skip） */
async function mongoReachable(uri, dbName) {
  const c = new MongoClient(uri, { serverSelectionTimeoutMS: 1500 });
  try {
    await c.connect();
    await c.db(dbName).command({ ping: 1 });
    return true;
  } catch {
    return false;
  } finally {
    await c.close().catch(() => {});
  }
}

/** POST JSON → {status, json}（fetch 等价封装，base 显式传入） */
async function postJson(base, path, payload) {
  const r = await fetch(base + path, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(payload),
  });
  return { status: r.status, json: await r.json() };
}

/**
 * 控制面起停样板：独立库 drop → init → ensureBuiltins →（可选 setup 钩子，仍
 * 在 createServer 之前执行）→ createServer → listen → fn({base, call, db})
 * → finally close +（可选 flushFeedback）+ drop + close。
 * call 支持 GET/POST；payload === undefined 时不带 body。
 */
async function withControlPlane(opts, fn) {
  const client = new MongoClient(opts.uri);
  await client.connect();
  const db = client.db(opts.dbName);
  await db.dropDatabase();
  await init(db);
  store.ensureBuiltins();
  if (opts.setup) await opts.setup(db);
  const server = createServer(opts.cfg);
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
    if (opts.flushFeedback && typeof store.flushFeedback === 'function') await store.flushFeedback();
    await db.dropDatabase();
    await client.close();
  }
}

/** 临时替换 store.rollbackTo 抛 MetaDefError（宿主文案变化鲁棒性）；返回恢复函数 */
function stubRollbackError(message, onCall) {
  const original = store.rollbackTo;
  store.rollbackTo = async () => {
    if (onCall) onCall();
    throw Object.assign(new Error(message), { name: 'MetaDefError' });
  };
  return () => {
    store.rollbackTo = original;
  };
}

module.exports = {
  test: require('node:test'),
  assert: require('node:assert'),
  MongoClient,
  init, store, metadef, createServer, mapError,
  mongoReachable, postJson, withControlPlane, stubRollbackError,
};
