<template>
  <div class="pf-empty">
    <i :class="icon" />
    <p>{{ text }}</p>
    <slot />
  </div>
</template>

<script>
export default {
  name: 'PfEmpty',
  props: {
    icon: { type: String, default: 'el-icon-box' },
    text: { type: String, default: '暂无数据' }
  }
};
</script>
