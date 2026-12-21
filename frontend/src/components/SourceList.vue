<template>
  <div>
    <div class="pf-page-head">
      <div>
        <div class="pf-page-title"><i class="el-icon-connection" /> 订阅源管理</div>
        <div class="pf-page-sub">聚合上游订阅，自动去重、过滤、重命名后输出到各客户端配置</div>
      </div>
      <div>
        <el-button size="small" icon="el-icon-refresh" :loading="refreshing" @click="onRefreshAll">全量刷新</el-button>
        <el-button size="small" type="primary" icon="el-icon-plus" @click="openCreate">新增源</el-button>
      </div>
    </div>

    <!-- 统计条 -->
    <div class="pf-stats">
      <div v-for="s in statCards" :key="s.label" class="pf-stat-card">
        <div class="pf-stat-icon" :class="s.color"><i :class="s.icon" /></div>
        <div class="pf-stat-info">
          <div class="pf-stat-value">{{ s.value }}</div>
          <div class="pf-stat-label">{{ s.label }}</div>
        </div>
      </div>
    </div>

    <!-- 工具栏 -->
    <div class="pf-toolbar">
      <el-input v-model="query" placeholder="搜索名称 / 域名…" size="small" clearable prefix-icon="el-icon-search" style="width:240px" />
      <el-select v-model="filterStatus" size="small" style="width:120px" placeholder="状态">
        <el-option label="全部状态" value="" />
        <el-option label="正常" value="ok" />
        <el-option label="出错" value="error" />
        <el-option label="未拉取" value="unknown" />
      </el-select>
      <el-select v-model="filterType" size="small" style="width:130px" placeholder="类型">
        <el-option label="全部类型" value="" />
        <el-option v-for="t in typeOptions" :key="t" :label="typeLabel(t)" :value="t" />
      </el-select>
      <div class="spacer" />
      <el-button size="small" icon="el-icon-refresh" circle :loading="loading" title="刷新列表" @click="load" />
    </div>

    <!-- 列表 -->
    <div class="pf-card">
      <el-table
        :data="filtered"
        v-loading="loading"
        size="small"
        :default-sort="{prop: 'name', order: 'ascending'}"
        empty-text="还没有订阅源，点击右上角「新增源」添加"
      >
        <el-table-column prop="name" label="名称" min-width="150" show-overflow-tooltip>
          <template slot-scope="{row}">
            <span class="src-name">{{ row.name }}</span>
            <pf-badge v-if="!row.enabled" type="info">停用</pf-badge>
          </template>
        </el-table-column>
        <el-table-column label="地址" min-width="200">
          <template slot-scope="{row}">
            <pf-copy :text="row.url" :limit="36" />
          </template>
        </el-table-column>
        <el-table-column label="类型" width="100" align="center">
          <template slot-scope="{row}"><pf-badge :type="typeBadgeType(row.type)">{{ typeLabel(row.type) }}</pf-badge></template>
        </el-table-column>
        <el-table-column label="节点" width="80" align="center" prop="node_count" sortable>
          <template slot-scope="{row}">{{ row.node_count || '-' }}</template>
        </el-table-column>
        <el-table-column label="延迟" width="90" align="center">
          <template slot-scope="{row}">
            <span v-if="row.latency > 0" :class="latencyClass(row.latency)">{{ row.latency }}ms</span>
            <span v-else class="dim">-</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="110" align="center">
          <template slot-scope="{row}">
            <span class="status-cell">
              <span class="pf-dot" :class="statusDot(row)" />{{ statusText(row) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" align="center" fixed="right">
          <template slot-scope="{row}">
            <el-button type="text" size="mini" icon="el-icon-view" @click="viewNodes(row)">节点</el-button>
            <el-button type="text" size="mini" icon="el-icon-position" @click="testSource(row)">测试</el-button>
            <el-button type="text" size="mini" icon="el-icon-edit" @click="openEdit(row)">编辑</el-button>
            <el-button type="text" size="mini" icon="el-icon-delete" class="danger-text" @click="removeSource(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- 新增/编辑对话框 -->
    <el-dialog :title="form.id ? '编辑订阅源' : '新增订阅源'" :visible.sync="dlgVisible" width="560px" top="8vh">
      <el-form :model="form" label-width="90px" size="small">
        <el-form-item label="名称" required>
          <el-input v-model="form.name" placeholder="如：某某机场（留空自动取域名）" maxlength="50" />
        </el-form-item>
        <el-form-item label="订阅内容" required>
          <el-input
            v-model="form.url"
            type="textarea"
            :rows="2"
            placeholder="订阅链接 https://… 或粘贴 base64/YAML 内容（自动识别）"
          />
        </el-form-item>
        <el-form-item label="自定义 UA">
          <el-input v-model="form.ua" placeholder="可选，部分机场需特定 UA" />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button size="small" @click="dlgVisible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="save">保存</el-button>
      </div>
    </el-dialog>

    <!-- 节点抽屉 -->
    <el-drawer :visible.sync="drawerVisible" size="520px" :title="'节点 — ' + (current ? current.name : '')">
      <div style="padding: 0 16px 16px">
        <div class="pf-toolbar">
          <el-input v-model="nodeQuery" size="small" clearable prefix-icon="el-icon-search" placeholder="搜索节点…" style="flex:1" />
          <span class="dim" style="font-size:12px">{{ filteredNodes.length }} 个节点</span>
        </div>
        <div v-if="filteredNodes.length" class="pf-node-list">
          <div v-for="(n, i) in filteredNodes" :key="i" class="pf-node-item">
            <span class="pf-node-region">{{ n.flag }}</span>
            <span class="pf-node-name" :title="n.name">{{ n.name }}</span>
          </div>
        </div>
        <pf-empty v-else text="没有匹配的节点" />
      </div>
    </el-drawer>
  </div>
</template>

<script>
import { sourceApi } from '../api';
import { store } from '../store';
import { flagOf } from '../utils';

export default {
  name: 'SourceList',

  data() {
    return {
      store,
      loading: false,
      refreshing: false,
      query: '',
      filterStatus: '',
      filterType: '',
      dlgVisible: false,
      saving: false,
      drawerVisible: false,
      nodeQuery: '',
      current: null,
      nodes: [],
      form: this.emptyForm(),
      typeOptions: ['remote_url', 'local_uri', 'local_yaml']
    };
  },

  computed: {
    statCards() {
      const list = store.state.sources;
      const ok = list.filter(s => s.status >= 200 && s.status < 300).length;
      const err = list.filter(s => s.status !== 0 && !(s.status >= 200 && s.status < 300)).length;
      const nodes = list.reduce((a, s) => a + (s.node_count || 0), 0);
      return [
        { label: '订阅源', value: list.length, icon: 'el-icon-collection', color: 'blue' },
        { label: '正常', value: ok, icon: 'el-icon-success', color: 'green' },
        { label: '异常', value: err, icon: 'el-icon-warning', color: 'orange' },
        { label: '节点总数', value: nodes, icon: 'el-icon-share', color: 'purple' }
      ];
    },
    filtered() {
      const q = this.query.trim().toLowerCase();
      return store.state.sources.filter(s => {
        if (this.filterType && s.type !== this.filterType) return false;
        if (this.filterStatus === 'ok' && !(s.status >= 200 && s.status < 300)) return false;
        if (this.filterStatus === 'error' && !(s.status !== 0 && !(s.status >= 200 && s.status < 300))) return false;
        if (this.filterStatus === 'unknown' && s.status !== 0) return false;
        if (!q) return true;
        return [s.name, s.url].some(v => String(v || '').toLowerCase().includes(q));
      });
    },
    filteredNodes() {
      const q = this.nodeQuery.trim().toLowerCase();
      if (!q) return this.nodes;
      return this.nodes.filter(n => String(n.name || '').toLowerCase().includes(q));
    }
  },

  methods: {
    emptyForm() {
      return { id: null, name: '', url: '', ua: '', enabled: true };
    },

    typeLabel(t) {
      return { remote_url: '远程订阅', local_uri: '本地内容', local_yaml: '本地 YAML' }[t] || t;
    },

    typeBadgeType(t) {
      return { remote_url: 'primary', local_uri: 'success', local_yaml: 'warning' }[t] || 'info';
    },

    statusOk(s) { return s.status >= 200 && s.status < 300; },

    statusDot(s) {
      if (s.status === 0) return 'gray';
      return this.statusOk(s) ? 'green' : 'red';
    },
    statusText(s) {
      if (s.status === 0) return s.is_cached ? '缓存' : '未拉取';
      return this.statusOk(s) ? '正常' : (s.error || `HTTP ${s.status}`);
    },

    latencyClass(v) {
      if (v < 200) return 'lat-good';
      if (v < 500) return 'lat-mid';
      return 'lat-slow';
    },

    async load() {
      this.loading = true;
      try {
        await store.loadSources();
      } finally {
        this.loading = false;
      }
    },

    async onRefreshAll() {
      this.refreshing = true;
      try {
        await store.refreshSources();
        this.$message.success('全量刷新完成');
      } catch { /* http.js 已提示 */ } finally {
        this.refreshing = false;
      }
    },

    openCreate() {
      this.form = this.emptyForm();
      this.dlgVisible = true;
    },
    openEdit(row) {
      this.form = {
        id: row.id,
        name: row.name,
        url: row.type === 'remote_url' ? row.url : '',
        ua: row.ua || '',
        enabled: row.enabled !== false
      };
      this.dlgVisible = true;
    },

    async save() {
      if (!this.form.url.trim()) {
        this.$message.warning('请填写订阅链接或内容');
        return;
      }
      this.saving = true;
      try {
        if (this.form.id) await sourceApi.update(this.form);
        else await sourceApi.create(this.form);
        this.$message.success('已保存');
        this.dlgVisible = false;
        this.load();
      } catch { /* http.js 已提示 */ } finally {
        this.saving = false;
      }
    },

    async testSource(row) {
      const tip = this.$message({
        type: 'info',
        message: `正在测试 ${row.name} …`,
        duration: 0
      });
      try {
        await sourceApi.test({ id: row.id });
        tip.close();
        this.$message.success(`${row.name} 测试通过`);
        this.load();
      } catch {
        tip.close();
      }
    },

    removeSource(row) {
      this.$confirm(`确定删除订阅源「${row.name}」？`, '删除确认', { type: 'warning' })
        .then(async () => {
          await sourceApi.delete({ id: row.id });
          this.$message.success('已删除');
          this.load();
        })
        .catch(() => {});
    },

    async viewNodes(row) {
      this.current = row;
      this.drawerVisible = true;
      this.nodeQuery = '';
      this.nodes = [];
      try {
        const data = await sourceApi.data(row.id);
        const list = Array.isArray(data) ? data : (data?.nodes || data?.proxies || []);
        this.nodes = list.map(n => {
          const name = typeof n === 'string' ? n : (n.name || n.Name || '');
          return { name, flag: flagOf(name) };
        });
      } catch { /* http.js 已提示 */ }
    }
  }
};
</script>
