<script setup lang="ts">
// AI 开场建议胶囊组（1:1 复刻 kokonutui/ai-suggestions）：
// 错峰柔焦浮现 + 鼠标悬停向外发射幽灵预览文案（由父级输入框 clip-path 擦除展开）+ 聚焦时展露 Alt+1..N 快捷键角标。
import { onMounted, ref } from 'vue'
import Icon from '../Icon.vue'

export interface SuggestionChip {
  text: string
  label?: string
  icon: 'sparkle' | 'book' | 'code' | 'clock' | 'note' | 'search' | 'globe' | 'message'
  tint: 'accent' | 'sky' | 'orange' | 'violet'
}

defineProps<{
  items: SuggestionChip[]
  composerFocused?: boolean
  disabled?: boolean
}>()

const emit = defineEmits<{
  hover: [item: SuggestionChip | null]
  pick: [item: SuggestionChip]
}>()

const isMac = ref(false)
onMounted(() => {
  isMac.value = /Mac|iPhone|iPad/.test(navigator.userAgent)
})
</script>

<template>
  <ul class="sugg" aria-label="对话建议" @pointerleave="emit('hover', null)">
    <li
      v-for="(item, i) in items"
      :key="item.text"
      class="sugg__item"
      :style="{ '--chip-i': i }"
    >
      <button
        type="button"
        class="sugg__chip"
        :disabled="disabled"
        @mouseenter="emit('hover', item)"
        @focus="emit('hover', item)"
        @blur="emit('hover', null)"
        @click="emit('pick', item)"
      >
        <span class="sugg__ico" :class="`is-${item.tint}`" aria-hidden="true">
          <Icon :name="item.icon" :size="14" />
        </span>
        <span class="sugg__label">{{ item.label ?? item.text }}</span>
        <span
          v-if="i < 9"
          aria-hidden="true"
          class="sugg__kbd-wrap"
          :class="{ 'is-open': composerFocused }"
        >
          <span class="sugg__kbd-inner">
            <span class="sugg__kbd">{{ isMac ? `⌥${i + 1}` : `Alt+${i + 1}` }}</span>
          </span>
        </span>
      </button>
    </li>
  </ul>
</template>

<style scoped>
.sugg {
  display: flex; flex-wrap: wrap; justify-content: center; gap: 8px;
  max-width: 680px; margin: 22px auto 0; padding: 0; list-style: none;
}
.sugg__item {
  animation: sugg-in 300ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)) both;
  animation-delay: calc(var(--chip-i, 0) * 50ms);
}
@keyframes sugg-in {
  from { opacity: 0; transform: translate3d(0, 6px, 0); filter: blur(2px); }
  to { opacity: 1; transform: translate3d(0, 0, 0); filter: blur(0); }
}
.sugg__chip {
  display: inline-flex; align-items: center; gap: 6px; min-height: 34px; max-width: 100%; padding: 6px 13px;
  border-radius: 9999px; background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .05), 0 0 0 1px rgba(0, 0, 0, .08);
  color: #3f3f46; font-size: 13px; font-weight: 500; white-space: nowrap;
  transition: background-color 150ms ease, color 150ms ease, box-shadow 150ms ease, transform 160ms var(--ease-kokonut);
}
.sugg__label { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sugg__chip:hover:not(:disabled) {
  color: #141413; background: #fafafa;
  box-shadow: 0 2px 6px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .15);
  transform: translate3d(0, -1px, 0);
}
.sugg__chip:active:not(:disabled) { transform: scale(.97); }
.sugg__chip:disabled { opacity: .5; cursor: not-allowed; }
.sugg__ico { display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; }
.sugg__ico.is-accent { color: #5b7a4a; }
.sugg__ico.is-sky { color: #0284c7; }
.sugg__ico.is-orange { color: #ea580c; }
.sugg__ico.is-violet { color: #7c3aed; }

.sugg__kbd-wrap {
  display: grid; grid-template-columns: 0fr; margin-right: -3px;
  transition: grid-template-columns 200ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1));
}
.sugg__kbd-wrap.is-open { grid-template-columns: 1fr; }
.sugg__kbd-inner { overflow: hidden; }
.sugg__kbd {
  display: inline-flex; align-items: center; justify-content: center;
  height: 18px; min-width: 18px; margin-left: 4px; padding: 0 4px;
  border-radius: 5px; background: #fafafa; color: #a1a1aa;
  font-size: 10.5px; font-variant-numeric: tabular-nums;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, .07), 0 1px 0 rgba(0, 0, 0, .06);
}
@media (hover: none) and (pointer: coarse) {
  .sugg__kbd-wrap { display: none; }
}
@media (prefers-reduced-motion: reduce) {
  .sugg__item { animation: none; }
  .sugg__chip, .sugg__kbd-wrap { transition: none; }
}
</style>
