<template>
  <el-tag :type="type" size="mini" effect="plain" disable-transitions><slot /></el-tag>
</template>

<script>
export default {
  name: 'PfBadge',
  props: { type: { type: String, default: 'info' } }
};
</script>
