/**
 * http.js — axios 实例 + JWT + 统一错误处理
 * 自动解包 {code,msg,data} 响应；401 跳登录；节流重复错误提示
 */
import axios from 'axios';

let messageFn = null;   // 由 app.js 注入 Element UI 的 Message
let logoutFn = null;    // 由 app.js 注入登出回调

const TOKEN_KEY = 'pf_token';

export function getToken() {
    return localStorage.getItem(TOKEN_KEY) || '';
}

export function setToken(token) {
    if (token) localStorage.setItem(TOKEN_KEY, token);
    else localStorage.removeItem(TOKEN_KEY);
}

/** 注入 UI 回调（避免 utils 与 Element UI 循环依赖） */
export function bindUI({ message, onUnauthorized }) {
    messageFn = message;
    logoutFn = onUnauthorized;
}

function notifyError(msg) {
    if (messageFn) messageFn({ type: 'error', message: msg });
    else console.error(msg);
}

function createInstance() {
    const inst = axios.create({
        timeout: 30000,
        headers: { 'Content-Type': 'application/json' }
    });

    inst.interceptors.request.use(config => {
        const token = getToken();
        if (token) config.headers.Authorization = `Bearer ${token}`;
        return config;
    });

    inst.interceptors.response.use(
        // HTTP 2xx
        res => {
            const body = res.data;
            // /api/* 统一包装：{code, msg, data}
            if (body && typeof body === 'object' && 'code' in body) {
                if (body.code === 0) return body.data;
                if (body.code === 401) {
                    setToken('');
                    if (logoutFn) logoutFn();
                    notifyError(body.msg || '登录已过期，请重新登录');
                    return Promise.reject(body);
                }
                notifyError(body.msg || `请求失败 (${body.code})`);
                return Promise.reject(body);
            }
            // 非包装响应（下载、原始文本等）直接返回
            return body;
        },
        // HTTP 非 2xx
        err => {
            const status = err.response?.status;
            const msg = err.response?.data?.msg;
            if (status === 401) {
                setToken('');
                if (logoutFn) logoutFn();
                notifyError(msg || '登录已过期，请重新登录');
            } else {
                notifyError(msg || friendlyNetError(err));
            }
            return Promise.reject(err);
        }
    );

    return inst;
}

/** 网络层错误转可读文案 */
function friendlyNetError(err) {
    if (err.code === 'ECONNABORTED') return '请求超时，请稍后重试';
    if (!err.response) return '网络异常，无法连接服务器';
    const s = err.response.status;
    if (s === 429) return '请求过于频繁，请稍后再试';
    if (s >= 500) return `服务器错误 (${s})`;
    return `请求失败 (${s})`;
}

export const http = createInstance();
