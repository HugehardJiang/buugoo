<script setup lang="ts">
// 思考强度阶梯信号柱（1:1 复刻 kokonutui/ai-model-selector EffortGlyph）：
// 随档位从低到高逐柱点亮（每柱延迟 30ms），降低档位时自顶向下熄灭。
defineProps<{
  count: number
  level: number
}>()
</script>

<template>
  <span aria-hidden="true" class="eg">
    <span
      v-for="(_, i) in Math.max(1, count)"
      :key="i"
      class="eg__bar"
      :class="{ 'is-on': i <= level }"
      :style="{
        height: `${((i + 1) / Math.max(1, count)) * 100}%`,
        transitionDelay: `${(i <= level ? i : Math.max(1, count) - 1 - i) * 30}ms`,
      }"
    />
  </span>
</template>

<style scoped>
.eg {
  display: inline-flex;
  align-items: flex-end;
  gap: 2px;
  height: 12px;
  flex-shrink: 0;
}
.eg__bar {
  width: 3px;
  border-radius: 1px;
  background: #d4d4d8;
  transition: background-color 200ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1));
}
.eg__bar.is-on {
  background: var(--color-accent, #5b7a4a);
}
@media (prefers-reduced-motion: reduce) {
  .eg__bar { transition: none; }
}
</style>
