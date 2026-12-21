<template>
  <div>
    <div class="pf-page-head">
      <div>
        <div class="pf-page-title"><i class="el-icon-tickets" /> 聚合订阅</div>
        <div class="pf-page-sub">按分流规则生成 Clash / Surge / Loon / sing-box 等客户端配置</div>
      </div>
      <el-button type="primary" size="small" icon="el-icon-plus" @click="openCreate">新建订阅</el-button>
    </div>

    <div v-if="profiles.length" class="pf-grid">
      <div v-for="p in profiles" :key="p.id" class="pf-card profile-card">
        <div class="profile-head">
          <div class="profile-name">
            <i class="el-icon-link" /> {{ p.name }}
            <pf-badge :type="p.enabled ? 'success' : 'info'">{{ p.enabled ? '启用' : '停用' }}</pf-badge>
          </div>
          <el-dropdown trigger="click" @command="cmd => onCommand(cmd, p)">
            <el-button size="mini" circle icon="el-icon-more" />
            <el-dropdown-menu slot="dropdown">
              <el-dropdown-item command="edit"><i class="el-icon-edit" /> 编辑</el-dropdown-item>
              <el-dropdown-item command="nodes"><i class="el-icon-view" /> 节点预览</el-dropdown-item>
              <el-dropdown-item command="health"><i class="el-icon-connection" /> 健康检测</el-dropdown-item>
              <el-dropdown-item command="stats"><i class="el-icon-data-line" /> 访问统计</el-dropdown-item>
              <el-dropdown-item command="delete" divided><i class="el-icon-delete" /> 删除</el-dropdown-item>
            </el-dropdown-menu>
          </el-dropdown>
        </div>
        <div class="profile-link">
          <pf-copy :text="subUrl(p)" :limit="46" />
        </div>
        <div class="profile-meta">
          <span class="pf-dot" :class="p.enabled ? 'green' : 'gray'" />
          <span>{{ sourceCount(p) }} 源</span>
          <el-divider direction="vertical" />
          <span class="dim">{{ formatTime(p.updated_at) }}</span>
        </div>
      </div>
    </div>
    <pf-empty v-else text="还没有聚合订阅，点击右上角「新建订阅」" />

    <!-- 编辑对话框 -->
    <el-dialog :title="form.id ? '编辑订阅' : '新建订阅'" :visible.sync="dlgVisible" width="680px" top="8vh">
      <el-form :model="form" label-width="110px" size="small">
        <el-form-item label="名称" required>
          <el-input v-model="form.name" placeholder="如：我的全部节点" maxlength="50" />
        </el-form-item>
        <el-form-item label="包含订阅源">
          <el-select
            v-model="form.sources"
            multiple
            filterable
            allow-create
            default-first-option
            style="width:100%"
            placeholder="选择或粘贴订阅 URL（留空 = 使用全部已启用源）"
          >
            <el-option v-for="s in sources" :key="s.id" :label="s.name" :value="s.url" />
          </el-select>
        </el-form-item>
        <el-form-item label="分流规则">
          <el-select v-model="form.routing_id" clearable style="width:100%" placeholder="选择分流规则集">
            <el-option v-for="r in routings" :key="r.id" :label="r.name" :value="r.id" />
          </el-select>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="包含节点">
              <el-input v-model="form.include" placeholder="正则，按名称保留" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="排除节点">
              <el-input v-model="form.exclude" placeholder="正则，按名称移除" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="节点类型">
              <el-input v-model="form.type_filter" placeholder="vmess|ss|troyan|…（可留空）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="排序">
              <el-select v-model="form.sort_by" style="width:100%">
                <el-option label="不排序" value="none" />
                <el-option label="按区域" value="region" />
                <el-option label="按名称" value="name" />
                <el-option label="按类型" value="type" />
                <el-option label="按延迟" value="latency" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button size="small" @click="dlgVisible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="save">保存</el-button>
      </div>
    </el-dialog>

    <!-- 节点预览抽屉（模拟运行） -->
    <el-drawer :visible.sync="drawerVisible" size="600px" :title="'节点预览 — ' + (current ? current.name : '')">
      <div style="padding:0 16px 16px">
        <div class="pf-toolbar">
          <el-input
            v-model="nodeQuery"
            size="small"
            clearable
            prefix-icon="el-icon-search"
            placeholder="搜索节点…"
            style="flex:1"
          />
          <span class="dim" style="font-size:12px; white-space:nowrap">
            {{ filteredNodes.length }}{{ nodesTotal ? ' / ' + nodesTotal : '' }} 节点
          </span>
        </div>
        <div v-if="summary" class="pf-summary">
          <span>原始 {{ summary.total_nodes }}</span>
          <span>过滤后 {{ summary.filtered_nodes }}</span>
          <span v-if="summary.health_dropped">健康剔除 {{ summary.health_dropped }}</span>
        </div>
        <div v-if="filteredNodes.length" class="pf-node-list">
          <div v-for="(n, i) in filteredNodes" :key="i" class="pf-node-item">
            <span class="pf-node-region">{{ n.flag }}</span>
            <span class="pf-node-name" :title="n.name">{{ n.name }}</span>
            <span v-if="n.checked" class="pf-node-latency" :class="latencyClass(n)">
              {{ n.alive ? n.latency + 'ms' : '超时' }}
            </span>
          </div>
        </div>
        <pf-empty v-else text="暂无节点数据" />
      </div>
    </el-drawer>

    <!-- 统计对话框 -->
    <el-dialog title="访问统计" :visible.sync="statsVisible" width="520px">
      <div v-if="stats">
        <div class="pf-kv"><span class="k">总访问次数</span><span class="v">{{ stats.access_count }}</span></div>
        <div class="pf-kv"><span class="k">最近访问</span>
          <span class="v">{{ stats.last_access ? formatTime(stats.last_access) : '从未' }}</span>
        </div>
        <div v-if="stats.recent_logs && stats.recent_logs.length" style="margin-top:12px">
          <div class="pf-kv-title">最近访问日志</div>
          <el-table :data="stats.recent_logs" size="mini" max-height="260">
            <el-table-column prop="ip" label="IP" width="140" />
            <el-table-column prop="client_type" label="客户端" width="100" />
            <el-table-column prop="node_count" label="节点数" width="80" />
            <el-table-column label="时间" width="160">
              <template slot-scope="{ row }">{{ formatTime(row.accessed_at) }}</template>
            </el-table-column>
          </el-table>
        </div>
      </div>
      <pf-empty v-else text="暂无统计数据" />
      <div slot="footer">
        <el-button size="small" @click="statsVisible = false">关闭</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { profileApi, simApi } from '../api';
import { store } from '../store';
import { formatTime, flagOf } from '../utils';

export default {
  name: 'ProfileList',

  data() {
    return {
      store,
      dlgVisible: false,
      saving: false,
      drawerVisible: false,
      statsVisible: false,
      nodeQuery: '',
      current: null,
      nodes: [],
      nodesTotal: 0,
      summary: null,
      stats: null,
      hcJob: null,      // 健康检测 job_id
      hcTimer: null,    // 轮询定时器
      hcSince: 0,
      hcTesting: false,
      form: this.emptyForm()
    };
  },

  computed: {
    profiles() { return store.state.profiles; },
    sources() { return store.state.sources; },
    routings() { return store.state.routings; },
    filteredNodes() {
      const q = this.nodeQuery.trim().toLowerCase();
      if (!q) return this.nodes;
      return this.nodes.filter(n => String(n.name || '').toLowerCase().includes(q));
    }
  },

  beforeDestroy() {
    this.stopPolling();
  },

  methods: {
    formatTime,

    emptyForm() {
      return {
        id: null, name: '',
        sources: [], routing_id: '',
        include: '', exclude: '',
        type_filter: '', sort_by: 'none',
        enabled: true
      };
    },

    sourceCount(p) {
      const s = p.sources || [];
      return s.length ? s.length : '全部';
    },

    subUrl(p) {
      return `${location.origin}/sub/${p.token}`;
    },

    onCommand(cmd, p) {
      if (cmd === 'edit') this.openEdit(p);
      else if (cmd === 'nodes') this.viewNodes(p);
      else if (cmd === 'health') this.runHealthCheck(p);
      else if (cmd === 'stats') this.viewStats(p);
      else if (cmd === 'delete') this.removeProfile(p);
    },

    openCreate() {
      this.form = this.emptyForm();
      this.dlgVisible = true;
    },

    openEdit(p) {
      this.form = {
        id: p.id,
        name: p.name,
        sources: [...(p.sources || [])],
        routing_id: p.routing_id || '',
        include: p.include || '',
        exclude: p.exclude || '',
        type_filter: p.type_filter || '',
        sort_by: p.sort_by || 'none',
        enabled: p.enabled !== false
      };
      this.dlgVisible = true;
    },

    async save() {
      if (!this.form.name.trim()) {
        this.$message.warning('请填写订阅名称');
        return;
      }
      this.saving = true;
      try {
        const { id, ...payload } = this.form;
        if (id) await profileApi.update(id, payload);
        else await profileApi.create({ name: payload.name });
        this.$message.success('已保存');
        this.dlgVisible = false;
        await store.loadProfiles();
      } catch { /* http.js 已提示 */ } finally {
        this.saving = false;
      }
    },

    removeProfile(p) {
      this.$confirm(`确定删除订阅「${p.name}」？删除后其订阅链接立即失效。`, '删除确认', { type: 'warning' })
        .then(async () => {
          await profileApi.delete(p.id);
          this.$message.success('已删除');
          await store.loadProfiles();
        })
        .catch(() => {});
    },

    /** 模拟运行管线，展示过滤后节点 */
    async viewNodes(p) {
      this.current = p;
      this.drawerVisible = true;
      this.nodeQuery = '';
      this.nodes = [];
      this.summary = null;
      try {
        const data = await simApi.simulate({ id: p.id });
        this.summary = data.summary || null;
        // simulate 不返回节点名列表，从 yaml_preview 解析
        const yaml = data.yaml_preview || '';
        this.nodes = this.parseYamlNodes(yaml);
        this.nodesTotal = this.nodes.length;
      } catch { /* http.js 已提示 */ }
    },

    /** 极简 YAML proxies 段解析：取 "- name:" / "name:" 行 */
    parseYamlNodes(yamlStr) {
      const out = [];
      let inProxies = false;
      for (const line of String(yamlStr).split('\n')) {
        if (/^proxies:\s*$/.test(line)) { inProxies = true; continue; }
        if (inProxies && /^[a-zA-Z-]+:/.test(line)) break; // 下一顶层键
        if (!inProxies) continue;
        const m = line.match(/^\s*-?\s*name:\s*(.+)$/);
        if (m) out.push({ name: m[1].replace(/^['"]|['"]$/g, ''), flag: flagOf(m[1]) });
      }
      return out;
    },

    /** 健康检测：启动 job → 轮询 status → 更新节点行 */
    async runHealthCheck(p) {
      if (this.hcTesting) {
        this.$message.warning('已有检测在进行中');
        return;
      }
      // 打开预览抽屉承载进度
      await this.viewNodes(p);
      try {
        const job = await simApi.healthCheck({
          profile_id: p.id,
          mode: 'url',
          timeout: 5,
          max_conc: 16
        });
        this.hcJob = job.job_id;
        this.hcSince = 0;
        this.hcTesting = true;
        this.$message.info('健康检测已启动');
        this.startPolling();
      } catch { /* http.js 已提示 */ }
    },

    startPolling() {
      this.stopPolling();
      this.hcTimer = setInterval(async () => {
        try {
          const st = await simApi.healthStatus(this.hcJob, this.hcSince);
          for (const it of st.items || []) {
            const r = it.result || {};
            const node = this.nodes[it.index];
            if (node) {
              node.checked = true;
              node.alive = !!r.alive;
              node.latency = r.latency;
            }
          }
          this.hcSince += (st.items || []).length;
          if (st.done || st.cancelled) {
            this.stopPolling();
            this.hcTesting = false;
            const alive = this.nodes.filter(n => n.checked && n.alive).length;
            this.$message.success(`检测完成：${alive}/${this.nodesTotal} 可用`);
          }
          if (st.fail_err) {
            this.stopPolling();
            this.hcTesting = false;
            this.$message.error(`检测失败：${st.fail_err}`);
          }
        } catch { /* 轮询失败下次重试 */ }
      }, 1200);
    },

    stopPolling() {
      if (this.hcTimer) { clearInterval(this.hcTimer); this.hcTimer = null; }
    },

    latencyClass(n) {
      if (!n.alive) return 'lat-slow';
      if (n.latency < 200) return 'lat-good';
      if (n.latency < 500) return 'lat-mid';
      return 'lat-slow';
    },

    async viewStats(p) {
      this.current = p;
      this.statsVisible = true;
      this.stats = null;
      try {
        this.stats = await profileApi.stats(p.id);
      } catch { this.stats = null; }
    }
  }
};
</script>
