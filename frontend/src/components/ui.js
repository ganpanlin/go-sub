import Vue from 'vue';
import PfBadge from './PfBadge.vue';
import PfEmpty from './PfEmpty.vue';
import PfStat from './PfStat.vue';
import PfCopy from './PfCopy.vue';

/** 注册全局小组件（main.js 调用一次） */
export function registerGlobalComponents(Vue) {
    Vue.component('pf-badge', PfBadge);
    Vue.component('pf-empty', PfEmpty);
    Vue.component('pf-stat', PfStat);
    Vue.component('pf-copy', PfCopy);
}
