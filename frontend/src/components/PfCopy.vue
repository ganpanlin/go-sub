<template>
  <span class="pf-copy" :title="text" @click.stop="copy">
    <span class="pf-copy-text">{{ display }}</span>
    <i :class="copied ? 'el-icon-check success' : 'el-icon-document-copy'" />
  </span>
</template>

<script>
import { copyText } from '../utils';

export default {
  name: 'PfCopy',
  props: {
    text: { type: String, required: true },
    limit: { type: Number, default: 0 }
  },
  data() {
    return { copied: false };
  },
  computed: {
    display() {
      if (this.limit > 0 && this.text.length > this.limit) {
        return this.text.slice(0, this.limit) + '…';
      }
      return this.text;
    }
  },
  methods: {
    async copy() {
      const ok = await copyText(this.text);
      if (ok) {
        this.copied = true;
        setTimeout(() => { this.copied = false; }, 1500);
      }
    }
  }
};
</script>
