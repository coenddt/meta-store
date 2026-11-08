'use strict';

/**
 * 映射矩阵：每档错误语义 → 控制面 /meta 响应壳 {status, code}（A3「可程序化区分」验收）。
 * 直接调纯函数 mapError（无需真实 Mongo），meta-store 仅 node 端。
 * 规范依据：spec/00-protocol.md（NoContext ⇒ 403/NO_CONTEXT；权限类同档 ⇒ 403/PERMISSION）。
 */

const { test } = require('node:test');
const assert = require('node:assert');

const { mapError } = require('../src/index');

test('映射矩阵：NoContext 档（machine code no_context）→ 403/NO_CONTEXT', () => {
  const e = new Error('上下文缺失');
  e.code = 'no_context';
  const r = mapError(e);
  assert.equal(r.status, 403);
  assert.equal(r.code, 'NO_CONTEXT');
  assert.equal(r.message, '上下文缺失');
});

test('映射矩阵：NoContext 档（字符串通道前缀 ERR_NO_CONTEXT:）→ 403/NO_CONTEXT', () => {
  const r = mapError(new Error('ERR_NO_CONTEXT:上下文缺失'));
  assert.equal(r.status, 403);
  assert.equal(r.code, 'NO_CONTEXT');
});

test('映射矩阵：Permission 档（前缀 ERR_PERMISSION:）→ 403/PERMISSION', () => {
  const r = mapError(new Error('ERR_PERMISSION:无访问权限'));
  assert.equal(r.status, 403);
  assert.equal(r.code, 'PERMISSION');
});

test('映射矩阵：MetaDefError（宿主拒绝含回调 defn）→ 400/BAD_REQUEST（按类型分档，不依赖文案）', () => {
  const raw = 'defn 含函数值，不可持久化（computes.age.fn）';
  const err = Object.assign(new Error(raw), { name: 'MetaDefError' });
  const r = mapError(err);
  assert.equal(r.status, 400);
  assert.equal(r.code, 'BAD_REQUEST');
  assert.equal(r.message, raw);
});

test('映射矩阵：MetaDefError 文案含「版本不存在」也落 400（判据是版本是否存在，不靠文案分档）', () => {
  const err = Object.assign(new Error('metadef: 版本不存在 Order@9'), { name: 'MetaDefError' });
  const r = mapError(err);
  assert.equal(r.status, 400);
  assert.equal(r.code, 'BAD_REQUEST');
});

test('映射矩阵：宿主文案改成英文后仍按错误类型判 400（文案变化不失配）', () => {
  const err = Object.assign(new Error('version 9 not found'), { name: 'MetaDefError' });
  const r = mapError(err);
  assert.equal(r.status, 400);
  assert.equal(r.code, 'BAD_REQUEST');
  assert.equal(r.message, 'version 9 not found');
});

test('映射矩阵：版本唯一键冲突（Mongo E11000）→ 409/CONFLICT', () => {
  const err = new Error('E11000 duplicate key error collection: db.__schemaDef');
  err.code = 11000;
  const r = mapError(err);
  assert.equal(r.status, 409);
  assert.equal(r.code, 'CONFLICT');
});

test('映射矩阵：Other 档 → 500 透传原文（禁静默）', () => {
  const e = new Error('内部错误');
  e.code = 'INTERNAL';
  const r = mapError(e);
  assert.equal(r.status, 500);
  assert.equal(r.code, 'INTERNAL');
  assert.equal(r.message, '内部错误');
});