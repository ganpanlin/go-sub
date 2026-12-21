<template>
  <div>
    <div class="pf-page-head">
      <div>
        <div class="pf-page-title"><i class="el-icon-sort" /> 配置导入 / 导出</div>
        <div class="pf-page-sub">备份或迁移全部订阅源、聚合订阅、分流规则与设置</div>
      </div>
    </div>

    <div class="pf-io-grid">
      <div class="pf-card pf-io-card">
        <div class="pf-io-icon"><i class="el-icon-download" /></div>
        <div class="pf-io-title">导出配置</div>
        <div class="pf-io-desc dim">下载包含订阅源（不含内容）、聚合订阅、分流规则与设置的 JSON 文件。</div>
        <el-button type="primary" size="small" icon="el-icon-download" :loading="exporting" @click="doExport">导出 JSON</el-button>
      </div>

      <div class="pf-card pf-io-card">
        <div class="pf-io-icon warn"><i class="el-icon-upload2" /></div>
        <div class="pf-io-title">导入配置</div>
        <div class="pf-io-desc dim">选择之前导出的 JSON 文件。导入会覆盖当前同 ID 配置。</div>
        <el-upload action="" :auto-upload="false" :show-file-list="false" accept=".json" :on-change="onFilePick">
          <el-button size="small" icon="el-icon-folder-opened" :loading="importing">选择文件…</el-button>
        </el-upload>
        <div v-if="pickedFile" class="pf-io-file dim">
          <i class="el-icon-document" /> {{ pickedFile.name }}（{{ pickedSize }}）
        </div>
      </div>
    </div>
  </div>
</template>

<script>
import { configApi } from '../api';
import { store } from '../store';
import { downloadText } from '../utils';

export default {
  name: 'ConfigIo',

  data() {
    return {
      exporting: false,
      importing: false,
      pickedFile: null,
      pickedRaw: ''
    };
  },

  computed: {
    pickedSize() {
      const kb = this.pickedRaw.length / 1024;
      return kb > 1024 ? `${(kb / 1024).toFixed(1)} MB` : `${kb.toFixed(1)} KB`;
    }
  },

  watch: {
    pickedRaw(v) {
      if (v) this.doImport();
    }
  },

  methods: {
    async doExport() {
      this.exporting = true;
      try {
        const data = await configApi.export();
        const stamp = new Date().toISOString().slice(0, 10);
        downloadText(`proxyfilter-config-${stamp}.json`, JSON.stringify(data, null, 2));
        this.$message.success('已导出');
      } catch { /* http.js 已提示 */ } finally {
        this.exporting = false;
      }
    },

    onFilePick(file) {
      this.pickedFile = file.raw ? { name: file.name } : file;
      const reader = new FileReader();
      reader.onload = () => { this.pickedRaw = String(reader.result || ''); };
      reader.readAsText(file.raw || file);
    },

    async doImport() {
      if (!this.pickedRaw) return;
      let payload;
      try {
        payload = JSON.parse(this.pickedRaw);
      } catch {
        this.$message.error('文件不是有效的 JSON');
        return;
      }
      this.$confirm('导入将覆盖当前同 ID 的配置，确定继续？', '导入确认', { type: 'warning' })
        .then(async () => {
          this.importing = true;
          try {
            await configApi.import(payload);
            this.$message.success('导入成功');
            await store.loadAll();
          } catch { /* http.js 已提示 */ } finally {
            this.importing = false;
          }
        })
        .catch(() => {});
    }
  }
};
</script>
