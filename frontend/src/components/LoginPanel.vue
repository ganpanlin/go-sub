<template>
  <div class="login-wrap">
    <div class="login-card">
      <div class="login-brand">
        <div class="login-logo">⚡</div>
        <div class="login-title">{{ needsSetup ? '欢迎使用 ProxyFilter' : 'ProxyFilter' }}</div>
        <div class="login-sub">{{ needsSetup ? '首次使用，请创建管理员账户' : '代理订阅聚合管理台' }}</div>
      </div>

      <el-form v-if="needsSetup" label-width="90px" size="small" @submit.native.prevent>
        <el-form-item label="用户名">
          <el-input v-model="form.username" placeholder="默认 admin" prefix-icon="el-icon-user" />
        </el-form-item>
        <el-form-item label="密码" required>
          <el-input
            v-model="form.password"
            type="password"
            placeholder="至少6位"
            show-password
            prefix-icon="el-icon-lock"
            @keyup.enter.native="submit"
          />
        </el-form-item>
        <el-form-item label="确认密码" required>
          <el-input
            v-model="form.password2"
            type="password"
            placeholder="再次输入"
            show-password
            prefix-icon="el-icon-lock"
            @keyup.enter.native="submit"
          />
        </el-form-item>
        <el-button type="primary" style="width:100%" :loading="busy" @click="submit">创建并登录</el-button>
      </el-form>

      <el-form v-else label-width="70px" size="small" @submit.native.prevent>
        <el-form-item label="用户名">
          <el-input v-model="form.username" autocomplete="username" prefix-icon="el-icon-user" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input
            v-model="form.password"
            type="password"
            autocomplete="current-password"
            show-password
            prefix-icon="el-icon-lock"
            @keyup.enter.native="submit"
          />
        </el-form-item>
        <el-button type="primary" style="width:100%" :loading="busy" @click="submit">登 录</el-button>
      </el-form>
    </div>
  </div>
</template>

<script>
import { store } from '../store';

export default {
  name: 'LoginPanel',

  data() {
    return {
      store,
      form: { username: '', password: '', password2: '' },
      busy: false
    };
  },

  computed: {
    needsSetup() { return store.state.needsSetup; }
  },

  methods: {
    async submit() {
      const { username, password, password2 } = this.form;
      if (!password || password.length < 6) {
        this.$message.warning('密码至少 6 位');
        return;
      }
      this.busy = true;
      try {
        if (this.needsSetup) {
          if (password !== password2) {
            this.$message.warning('两次输入的密码不一致');
            return;
          }
          await store.setup(username, password);
        } else {
          await store.login(username, password);
        }
      } catch { /* http.js 已提示 */ } finally {
        this.busy = false;
      }
    }
  }
};
</script>
