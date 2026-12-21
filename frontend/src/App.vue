<template>
  <div class="pf-app">
    <!-- 启动加载 -->
    <div v-if="store.state.appPhase === 'loading'" class="pf-boot">
      <i class="el-icon-loading" />
      <div class="pf-boot-text">正在加载…</div>
    </div>

    <!-- 未登录 / 首次设置 -->
    <login-panel v-else-if="store.state.appPhase === 'auth'" />

    <!-- 主应用 -->
    <template v-else>
      <header class="pf-titlebar">
        <div class="pf-titlebar-brand">
          <span class="pf-logo">⚡</span>
          <span class="pf-title">ProxyFilter</span>
          <span v-if="version" class="pf-version" :title="versionTip">{{ version }}</span>
        </div>

        <nav class="pf-tabs">
          <button
            v-for="t in tabs"
            :key="t.key"
            class="pf-tab"
            :class="{ active: store.state.activeTab === t.key }"
            @click="store.state.activeTab = t.key"
          >
            <i :class="t.icon" /> {{ t.label }}
          </button>
        </nav>

        <div class="pf-titlebar-actions">
          <el-tooltip content="刷新全部订阅源" placement="bottom">
            <button class="pf-icon-btn" :class="{ spinning: store.state.refreshing }" @click="refreshAll">
              <i class="el-icon-refresh" />
            </button>
          </el-tooltip>
          <el-tooltip :content="themeTip" placement="bottom">
            <button class="pf-icon-btn" @click="store.toggleTheme()">
              <i :class="themeIcon" />
            </button>
          </el-tooltip>
          <el-dropdown trigger="click" @command="onUserCommand">
            <button class="pf-user-chip">
              <span class="pf-avatar">{{ (store.state.username || 'A')[0].toUpperCase() }}</span>
              <span class="pf-username">{{ store.state.username || 'admin' }}</span>
              <i class="el-icon-arrow-down" />
            </button>
            <el-dropdown-menu slot="dropdown">
              <el-dropdown-item command="password"><i class="el-icon-key" /> 修改密码</el-dropdown-item>
              <el-dropdown-item command="logout" divided><i class="el-icon-switch-button" /> 退出登录</el-dropdown-item>
            </el-dropdown-menu>
          </el-dropdown>
        </div>
      </header>

      <main class="pf-main">
        <keep-alive>
          <component :is="activeComponent" />
        </keep-alive>
      </main>
    </template>

    <!-- 修改密码对话框 -->
    <el-dialog title="修改密码" :visible.sync="pwdDlg.visible" width="400px">
      <el-form label-width="90px" size="small" @submit.native.prevent>
        <el-form-item label="当前密码">
          <el-input v-model="pwdDlg.oldPassword" type="password" show-password />
        </el-form-item>
        <el-form-item label="新密码">
          <el-input v-model="pwdDlg.newPassword" type="password" show-password />
        </el-form-item>
        <el-form-item label="确认新密码">
          <el-input
            v-model="pwdDlg.confirm"
            type="password"
            show-password
            @keyup.enter.native="submitPassword"
          />
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button size="small" @click="pwdDlg.visible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="pwdDlg.busy" @click="submitPassword">确定</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { authApi, sysApi } from './api';
import { store } from './store';

import LoginPanel from './components/LoginPanel.vue';
import SourceList from './components/SourceList.vue';
import ProfileList from './components/ProfileList.vue';
import Routing from './components/Routing.vue';
import ConfigIo from './components/ConfigIo.vue';

export default {
  name: 'App',

  components: { LoginPanel, SourceList, ProfileList, Routing, ConfigIo },

  data() {
    return {
      store,
      version: '',
      versionTip: '',
      tabs: [
        { key: 'sources', label: '订阅源', icon: 'el-icon-collection' },
        { key: 'profiles', label: '聚合订阅', icon: 'el-icon-connection' },
        { key: 'routing', label: '分流规则', icon: 'el-icon-guide' },
        { key: 'config', label: '导入导出', icon: 'el-icon-sort' }
      ],
      pwdDlg: { visible: false, oldPassword: '', newPassword: '', confirm: '', busy: false }
    };
  },

  computed: {
    activeComponent() {
      const map = {
        sources: 'SourceList',
        profiles: 'ProfileList',
        routing: 'Routing',
        config: 'ConfigIo'
      };
      return map[store.state.activeTab] || 'SourceList';
    },
    themeIcon() {
      const t = store.state.theme;
      if (t === 'dark') return 'el-icon-sunny';
      if (t === 'light') return 'el-icon-moon';
      return 'el-icon-monitor';
    },
    themeTip() {
      const t = store.state.theme;
      if (t === 'dark') return '当前：深色（点击切浅色）';
      if (t === 'light') return '当前：浅色（点击切深色）';
      return '当前：跟随系统';
    }
  },

  created() {
    this.loadVersion();
    store.init();
  },

  methods: {
    async loadVersion() {
      try {
        const v = await sysApi.version();
        this.version = v?.version || '';
        if (v?.commit && v.commit !== 'unknown') {
          this.versionTip = `${v.version} (commit ${v.commit}, built ${v.build_time || '?'})`;
        }
      } catch { /* 静默 */ }
    },

    async refreshAll() {
      try {
        await store.refreshSources();
        this.$message.success('订阅源已刷新');
      } catch { /* http.js 已提示 */ }
    },

    onUserCommand(cmd) {
      if (cmd === 'password') {
        this.pwdDlg = { visible: true, oldPassword: '', newPassword: '', confirm: '', busy: false };
      } else if (cmd === 'logout') {
        store.logout();
      }
    },

    async submitPassword() {
      const { oldPassword, newPassword, confirm } = this.pwdDlg;
      if (!oldPassword || !newPassword) {
        this.$message.warning('请填写完整');
        return;
      }
      if (newPassword !== confirm) {
        this.$message.warning('两次输入的新密码不一致');
        return;
      }
      this.pwdDlg.busy = true;
      try {
        await authApi.changePassword({ old_password: oldPassword, new_password: newPassword });
        this.$message.success('密码已修改');
        this.pwdDlg.visible = false;
      } catch { /* http.js 已提示 */ } finally {
        this.pwdDlg.busy = false;
      }
    }
  }
};
</script>
