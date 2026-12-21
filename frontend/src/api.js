/**
 * api.js — 后端 API 端点封装
 * 全部走 http.js 实例（自动 JWT、自动解包、统一错误提示）
 *
 * 端点形状（与 internal/router/router.go 对齐）：
 * - 源 CRUD 全部 POST/PUT/DELETE /api/sources，id 在 body 里
 * - Profile/Routing/RuleSet 的 id 走 query 参数 ?id=
 * - 健康检测为异步 job：POST /api/health-check → {job_id}，轮询 status?job_id&since=N
 */
import { http } from './http';

// ---------- 认证 ----------
export const authApi = {
    status: () => http.get('/api/auth/status'),
    login: d => http.post('/api/auth/login', d),
    setup: d => http.post('/api/auth/setup', d),
    changePassword: d => http.post('/api/auth/change-password', d),
    logout: () => http.post('/api/auth/logout')
};

// ---------- 订阅源 ----------
export const sourceApi = {
    list: () => http.get('/api/sources'),
    create: d => http.post('/api/sources', d),
    update: d => http.put('/api/sources', d),
    delete: d => http.delete('/api/sources', { data: d }),
    refresh: () => http.post('/api/sources/refresh'),
    test: d => http.post('/api/sources/test', d),
    data: id => http.get(`/api/sources/data?id=${encodeURIComponent(id)}`)
};

// ---------- 聚合订阅 Profile ----------
export const profileApi = {
    list: () => http.get('/api/profiles'),
    get: id => http.get(`/api/profiles?id=${encodeURIComponent(id)}`),
    create: d => http.post('/api/profiles', d),
    update: (id, d) => http.put(`/api/profiles?id=${encodeURIComponent(id)}`, d),
    delete: id => http.delete(`/api/profiles?id=${encodeURIComponent(id)}`),
    testScript: d => http.post('/api/profiles/test-script', d),
    stats: id => http.get(`/api/profiles/stats?id=${encodeURIComponent(id)}`)
};

// ---------- 分流规则 ----------
export const routingApi = {
    catalog: () => http.get('/api/routing/catalog'),
    templates: () => http.get('/api/routing/templates'),
    list: () => http.get('/api/routing'),
    create: d => http.post('/api/routing', d),
    update: (id, d) => http.put(`/api/routing?id=${encodeURIComponent(id)}`, d),
    delete: id => http.delete(`/api/routing?id=${encodeURIComponent(id)}`),
    applyTemplate: d => http.post('/api/routing/apply-template', d)
};

// ---------- 自定义规则集 ----------
export const rulesetApi = {
    list: () => http.get('/api/rulesets'),
    create: d => http.post('/api/rulesets', d),
    update: (id, d) => http.put(`/api/rulesets?id=${encodeURIComponent(id)}`, d),
    delete: id => http.delete(`/api/rulesets?id=${encodeURIComponent(id)}`),
    types: () => http.get('/api/rulesets/types')
};

// ---------- 模拟 / 预览 / 健康检测 ----------
export const simApi = {
    simulate: d => http.post('/api/simulate', d),
    preview: id => http.get(`/api/preview?id=${encodeURIComponent(id)}`, { timeout: 60000 }),
    healthCheck: d => http.post('/api/health-check', d),
    healthStatus: (jobId, since) =>
        http.get(`/api/health-check/status?job_id=${encodeURIComponent(jobId)}&since=${since}`),
    healthNodes: jobId => http.get(`/api/health-check/nodes?job_id=${encodeURIComponent(jobId)}`),
    healthCancel: jobId => http.post('/api/health-check/cancel', { job_id: jobId }),
    healthEvents: jobId => `/api/health-check/events?job_id=${encodeURIComponent(jobId)}`
};

// ---------- 统计 / 调度 ----------
export const statsApi = {
    all: () => http.get('/api/profiles/stats'),
    schedulerStatus: () => http.get('/api/scheduler/status')
};

// ---------- 配置导入/导出 ----------
export const configApi = {
    export: () => http.get('/api/config/export'),
    import: d => http.post('/api/config/import', d)
};

// ---------- 系统 ----------
export const sysApi = {
    health: () => http.get('/api/health'),
    version: () => http.get('/api/version'),
    geoip: ip => http.get(`/api/geoip?ip=${encodeURIComponent(ip)}`)
};
