<template>
  <div class="pf-stat-card">
    <div class="pf-stat-icon" :class="color"><i :class="icon" /></div>
    <div class="pf-stat-info">
      <div class="pf-stat-value">{{ value }}</div>
      <div class="pf-stat-label">{{ label }}</div>
    </div>
  </div>
</template>

<script>
export default {
  name: 'PfStat',
  props: {
    icon: String,
    color: { type: String, default: 'blue' },
    value: [String, Number],
    label: String
  }
};
</script>
