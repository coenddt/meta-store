/**
 * meta-store-node 类型声明（手写，与 src/index.js 的 module.exports 一一对应）。
 *
 * 口径：store 与 MongoClient 为宿主 / 驱动对象，用 any 承接；配置与错误映射
 * 结果按实现给出具体形状。
 */

/** 运行时配置（loadConfig 从环境变量解析并校验后产出） */
export interface MetaConfig {
  tenant: string
  env: string
  mongoUri: string
  dbName: string
  port: number
  reloadHook: string | null
}

/** 读取并校验环境变量（缺必填项 ⇒ ERR_META_CONFIG） */
export function loadConfig(env?: Record<string, string | undefined>): MetaConfig

/** 错误 → HTTP 出参（403 / 409 / 400 / 500 映射） */
export function mapError(err: any): { status: number; code: string; message: string }

/** 连接数据源 + 自举内建定义表 + 接线反馈落库（返回待关闭的 MongoClient） */
export function bootstrap(cfg: MetaConfig): Promise<any>

/** 装配控制面 HTTP 服务（publish / list / rollback） */
export function createServer(cfg: MetaConfig): import('node:http').Server
