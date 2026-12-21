/**
 * store.js — 全局状态（Vue 2 响应式，无需 Vuex）
 * Vue.observable 单例 + 明确的 action 函数
 */

import Vue from 'vue';
import { authApi, sourceApi, profileApi, routingApi } from './api';

// auth.status → {enabled, needs_setup, authenticated}
import { getToken, setToken } from './http';

const THEME_KEY = 'pf_theme';

const state = Vue.observable({
    /** 'loading' | 'auth' | 'app' */
    appPhase: 'loading',
    /** 用户名 */
    username: '',
    /** 当前 tab */
    activeTab: 'sources',
    /** 主题 'light' | 'dark' | null(跟随系统) */
    theme: localStorage.getItem(THEME_KEY) || null,
    /** 首次需设置管理员 */
    needsSetup: false,
    /** 订阅源列表 */
    sources: [],
    /** 聚合订阅列表 */
    profiles: [],
    /** 分流规则 */
    routings: [],
    /** 全局加载标志 */
    refreshing: false,
    /** 健康检测进行中 */
    healthChecking: false
});

export const store = {
    state,

    // ---------- 主题 ----------
    applyTheme() {
        const root = document.documentElement;
        root.classList.toggle('dark', state.theme === 'dark');
        root.removeAttribute('data-theme');
        localStorage.setItem(THEME_KEY, state.theme == null ? '' : state.theme);
    },
    setTheme(t) {
        state.theme = t;
        this.applyTheme();
    },
    toggleTheme() {
        const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
        // null → 跟随系统反色 → 显式值
        state.theme = state.theme == null
            ? (prefersDark ? 'light' : 'dark')
            : (state.theme === 'dark' ? 'light' : 'dark');
        this.applyTheme();
    },
    initTheme() {
        if (state.theme === '') state.theme = null;
        if (state.theme == null) {
            // 跟随系统
            document.documentElement.classList.toggle(
                'dark',
                window.matchMedia('(prefers-color-scheme: dark)').matches
            );
        } else {
            this.applyTheme();
        }
        // 系统主题变化时同步（仅在跟随系统时）
        window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', e => {
            if (state.theme == null) {
                document.documentElement.classList.toggle('dark', e.matches);
            }
        });
    },

    // ---------- 鉴权 ----------
    async init() {
        this.initTheme();
        try {
            const data = await authApi.status();
            state.needsSetup = !!data.needs_setup;
            if (getToken()) {
                try {
                    // 用一个轻量接口验证 token 有效性
                    await profileApi.list();
                    this.enterApp();
                    return;
                } catch { /* token 失效 */ }
            }
            state.appPhase = 'auth';
        } catch {
            state.appPhase = 'auth';
        }
    },
    /** 首次设置管理员账户（/api/auth/setup） */
    async setup(username, password) {
        const data = await authApi.setup({ username, password });
        if (data?.token) setToken(data.token);
        state.username = username;
        state.needsSetup = false;
        this.enterApp();
    },
    async login(username, password) {
        const data = await authApi.login({ username, password });
        setToken(data.token);
        state.username = username;
        this.enterApp();
    },

    enterApp() {
        state.appPhase = 'app';
        this.loadAll();
    },
    logout() {
        setToken('');
        state.username = '';
        state.appPhase = 'auth';
        state.sources = [];
        state.profiles = [];
        state.routings = [];
    },

    // ---------- 数据加载 ----------
    async loadAll() {
        await Promise.allSettled([
            this.loadSources(),
            this.loadProfiles(),
            this.loadRoutings()
        ]);
    },
    async loadSources() {
        const data = await sourceApi.list();
        state.sources = data || [];
    },
    async loadProfiles() {
        const data = await profileApi.list();
        state.profiles = data || [];
    },
    async loadRoutings() {
        const data = await routingApi.list();
        state.routings = data || [];
    },

    // ---------- 全局刷新 ----------
    async refreshSources() {
        state.refreshing = true;
        try {
            await sourceApi.refresh();
            await this.loadSources();
        } finally {
            state.refreshing = false;
        }
    }
};
