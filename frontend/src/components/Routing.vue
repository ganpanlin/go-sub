<template>
  <div>
    <div class="pf-page-head">
      <div>
        <div class="pf-page-title"><i class="el-icon-guide" /> 分流规则</div>
        <div class="pf-page-sub">为聚合订阅配置 proxy-groups 与分流 rules</div>
      </div>
      <div>
        <el-dropdown v-if="templates.length" trigger="click" @command="applyTemplate">
          <el-button size="small" icon="el-icon-magic-stick">应用模板</el-button>
          <el-dropdown-menu slot="dropdown">
            <el-dropdown-item v-for="t in templates" :key="t.key || t.name" :command="t">
              {{ t.name || t.key }}{{ t.description ? ' — ' + t.description : '' }}
            </el-dropdown-item>
          </el-dropdown-menu>
        </el-dropdown>
        <el-button size="small" type="primary" icon="el-icon-plus" @click="openCreate">新建规则集</el-button>
      </div>
    </div>

    <div v-if="routings.length" class="pf-grid">
      <div v-for="r in routings" :key="r.id" class="pf-card routing-card">
        <div class="profile-head">
          <div class="profile-name">
            <i class="el-icon-guide" /> {{ r.name }}
            <pf-badge type="info">{{ (r.rules || []).length }} 条</pf-badge>
          </div>
          <el-dropdown trigger="click" @command="cmd => onCommand(cmd, r)">
            <el-button size="mini" circle icon="el-icon-more" />
            <el-dropdown-menu slot="dropdown">
              <el-dropdown-item command="edit"><i class="el-icon-edit" /> 编辑</el-dropdown-item>
              <el-dropdown-item command="delete" divided><i class="el-icon-delete" /> 删除</el-dropdown-item>
            </el-dropdown-menu>
          </el-dropdown>
        </div>
        <div class="routing-rules-preview dim">
          <div v-for="(item, i) in (r.rules || []).slice(0, 4)" :key="i" class="rule-line">
            <i class="el-icon-right" /> {{ item.name }}
            <span v-if="item.gfw" class="pf-mini-badge">GFW</span>
          </div>
          <div v-if="(r.rules || []).length > 4" class="rule-line dim">… 共 {{ r.rules.length }} 条</div>
        </div>
      </div>
    </div>
    <pf-empty v-else text="还没有分流规则集，可从模板快速开始" />

    <!-- 编辑对话框 -->
    <el-dialog :title="form.id ? '编辑规则集' : '新建规则集'" :visible.sync="dlgVisible" width="720px" top="7vh">
      <el-form label-width="80px" size="small">
        <el-form-item label="名称" required>
          <el-input v-model="form.name" maxlength="50" />
        </el-form-item>
        <el-form-item label="规则条目">
          <el-button size="mini" icon="el-icon-plus" @click="addRule">添加条目</el-button>
          <el-button size="mini" icon="el-icon-folder-opened" @click="catalogVisible = true">从目录导入</el-button>
        </el-form-item>
      </el-form>
      <el-table :data="form.rules" size="mini" max-height="360">
        <el-table-column label="名称" min-width="140">
          <template slot-scope="{row}">
            <el-input v-model="row.name" size="mini" placeholder="如：OpenAI" />
          </template>
        </el-table-column>
        <el-table-column label="域名/URL 列表" min-width="220">
          <template slot-scope="{row}">
            <el-input
              v-model="row.urlsText"
              size="mini"
              type="textarea"
              :rows="2"
              placeholder="每行一个域名或 rule-provider URL"
            />
          </template>
        </el-table-column>
        <el-table-column label="IP/CIDR" min-width="160">
          <template slot-scope="{row}">
            <el-input v-model="row.payloadText" size="mini" type="textarea" :rows="2" placeholder="每行一个 IP 段" />
          </template>
        </el-table-column>
        <el-table-column label="GFW" width="60" align="center">
          <template slot-scope="{row}">
            <el-checkbox v-model="row.gfw" />
          </template>
        </el-table-column>
        <el-table-column label="" width="50" align="center">
          <template slot-scope="{row, $index}">
            <el-button type="text" size="mini" icon="el-icon-delete" class="danger-text" @click="form.rules.splice($index, 1)" />
          </template>
        </el-table-column>
      </el-table>
      <div slot="footer">
        <el-button size="small" @click="dlgVisible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="save">保存</el-button>
      </div>
    </el-dialog>

    <!-- 内置规则目录 -->
    <el-drawer :visible.sync="catalogVisible" size="480px" title="内置规则目录">
      <div style="padding:0 16px 16px">
        <div class="pf-toolbar">
          <el-input v-model="catalogQuery" size="small" clearable prefix-icon="el-icon-search" placeholder="搜索规则…" style="flex:1" />
        </div>
        <div class="pf-node-list">
          <div v-for="c in filteredCatalog" :key="c.name" class="pf-node-item">
            <span class="pf-node-name">{{ c.name }}</span>
            <el-button size="mini" type="text" icon="el-icon-plus" @click="addFromCatalog(c)">加入</el-button>
          </div>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script>
import { routingApi } from '../api';
import { store } from '../store';

export default {
  name: 'Routing',

  data() {
    return {
      store,
      dlgVisible: false,
      saving: false,
      catalogVisible: false,
      catalogQuery: '',
      catalog: [],
      templates: [],
      form: { id: null, name: '', rules: [] }
    };
  },

  computed: {
    routings() { return store.state.routings; },
    filteredCatalog() {
      const q = this.catalogQuery.trim().toLowerCase();
      if (!q) return this.catalog;
      return this.catalog.filter(c => String(c.name || '').toLowerCase().includes(q));
    }
  },

  async created() {
    try {
      const cat = await routingApi.catalog();
      // catalog 可能是 {categories:[...]} 或数组
      this.catalog = Array.isArray(cat) ? cat : (cat?.items || cat?.categories || []);
    } catch { /* http.js 已提示 */ }
    try {
      const tpl = await routingApi.templates();
      this.templates = Array.isArray(tpl) ? tpl : (tpl?.items || tpl?.templates || []);
    } catch { this.templates = []; }
  },

  methods: {
    onCommand(cmd, r) {
      if (cmd === 'edit') this.openEdit(r);
      else if (cmd === 'delete') this.remove(r);
    },

    openCreate() {
      this.form = { id: null, name: '', rules: [this.newRule()] };
      this.dlgVisible = true;
    },

    openEdit(r) {
      this.form = {
        id: r.id,
        name: r.name,
        rules: (r.rules || []).map(x => this.toFormRule(x))
      };
      this.dlgVisible = true;
    },

    newRule() {
      return { name: '', urlsText: '', payloadText: '', gfw: false };
    },

    toFormRule(x) {
      return {
        name: x.name || '',
        urlsText: (x.urls || []).join('\n'),
        payloadText: (x.payload || []).join('\n'),
        gfw: !!x.gfw
      };
    },

    fromFormRule(row) {
      const out = { name: row.name, gfw: !!row.gfw };
      const urls = row.urlsText.split('\n').map(s => s.trim()).filter(Boolean);
      const payload = row.payloadText.split('\n').map(s => s.trim()).filter(Boolean);
      if (urls.length) out.urls = urls;
      if (payload.length) out.payload = payload;
      return out;
    },

    addRule() { this.form.rules.push(this.newRule()); },

    addFromCatalog(c) {
      // 目录条目转成 RuleItem（urls/payload 按 catalog 字段形态自适应）
      const item = {
        name: c.name,
        gfw: !!c.gfw,
        urls: c.urls || (c.url ? [c.url] : undefined),
        payload: c.payload || (c.payloads ? [].concat(c.payloads) : undefined)
      };
      this.form.rules.push({
        name: item.name,
        urlsText: (item.urls || []).join('\n'),
        payloadText: (item.payload || []).join('\n'),
        gfw: !!item.gfw
      });
      this.$message.success(`已加入 ${c.name}`);
    },

    async applyTemplate(t) {
      try {
        await routingApi.applyTemplate({ template: t.key || t.name, name: t.name });
        this.$message.success(`已应用模板「${t.name || t.key}」`);
        await store.loadRoutings();
      } catch { /* http.js 已提示 */ }
    },

    async save() {
      if (!this.form.name.trim()) {
        this.$message.warning('请填写规则集名称');
        return;
      }
      const rules = this.form.rules
        .map(r => this.fromFormRule(r))
        .filter(r => r.name || r.urls?.length || r.payload?.length);
      this.saving = true;
      try {
        if (this.form.id) await routingApi.update(this.form.id, { name: this.form.name, rules });
        else await routingApi.create({ name: this.form.name, rules });
        this.$message.success('已保存');
        this.dlgVisible = false;
        await store.loadRoutings();
      } catch { /* http.js 已提示 */ } finally {
        this.saving = false;
      }
    },

    remove(r) {
      this.$confirm(`确定删除规则集「${r.name}」？`, '删除确认', { type: 'warning' })
        .then(async () => {
          await routingApi.delete(r.id);
          this.$message.success('已删除');
          await store.loadRoutings();
        })
        .catch(() => {});
    }
  }
};
</script>
