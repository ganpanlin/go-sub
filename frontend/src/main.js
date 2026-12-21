/**
 * main.js — Vite 入口
 * Vue 2.7 + Element UI（全量引入，与原 CDN 版行为一致）
 */
import Vue from 'vue';
import ElementUI from 'element-ui';
import 'element-ui/lib/theme-chalk/index.css';

import './styles/index.css';

import App from './App.vue';
import { bindUI } from './http';
import { store } from './store';
import { Message } from 'element-ui';

Vue.use(ElementUI, { size: 'small' });

// http.js 的错误提示回调绑定 Element UI Message
bindUI({
    message: opts => {
        if (typeof opts === 'string') opts = { type: 'error', message: opts };
        Message(opts);
    },
    onUnauthorized: () => store.logout()
});

// 全局小组件（pf-badge / pf-empty / pf-stat / pf-copy）
import { registerGlobalComponents } from './components/ui';
registerGlobalComponents(Vue);

new Vue({
    render: h => h(App)
}).$mount('#app');
