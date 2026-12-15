<script setup lang="ts">
// 自动保存状态胶囊（1:1 复刻 kokonutui/save-status Pill）：
// 四态流转（编辑中 / 保存中旋转环 / 刚刚保存翡翠绿路径自绘对勾 / 已保存相对时间 / 失败红标），切换带 blur(2px) 垂直滑入滑出。
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const props = withDefaults(
  defineProps<{
    state: 'saved' | 'editing' | 'saving' | 'error'
    savedAt?: number
    fresh?: boolean
    errorText?: string
  }>(),
  {
    savedAt: 0,
    fresh: false,
    errorText: '保存失败',
  },
)

const now = ref(Date.now())
let timer: number | undefined
onMounted(() => {
  timer = window.setInterval(() => {
    now.value = Date.now()
  }, 5000)
})
onBeforeUnmount(() => clearInterval(timer))

const agoLabel = computed(() => {
  if (!props.savedAt) return '已保存'
  const s = Math.max(0, Math.round((now.value - props.savedAt) / 1000))
  if (s < 10) return '刚刚已保存'
  if (s < 60) return `${Math.floor(s / 5) * 5} 秒前保存`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m} 分钟前保存`
  return '已保存'
})

const viewKey = computed(() => {
  if (props.state === 'saved' && props.fresh) return 'fresh'
  return props.state
})
</script>

<template>
  <div class="ssp" :class="`is-${viewKey}`" role="status" aria-live="polite">
    <Transition name="ssp-swap" mode="out-in">
      <span :key="viewKey" class="ssp__inner">
        <span v-if="state === 'editing'" class="ssp__dot" aria-hidden="true" />
        <svg v-else-if="state === 'saving'" class="ssp__spin" width="13" height="13" viewBox="0 0 14 14" fill="none" aria-hidden="true">
          <circle cx="7" cy="7" r="5.5" stroke="currentColor" stroke-opacity=".25" stroke-width="2" />
          <path d="M7 1.5A5.5 5.5 0 0 1 12.5 7" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
        </svg>
        <svg v-else-if="state === 'saved'" class="ssp__check" width="13" height="13" viewBox="0 0 14 14" fill="none" aria-hidden="true">
          <path
            :class="{ 'is-fresh': fresh }"
            d="M2.8 7.3l2.7 2.6 5.7-5.8"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            pathLength="1"
          />
        </svg>
        <span v-else class="ssp__errdot" aria-hidden="true" />

        <span class="ssp__text">
          <template v-if="state === 'editing'">正在输入</template>
          <template v-else-if="state === 'saving'">正在保存</template>
          <template v-else-if="state === 'error'">{{ errorText }}</template>
          <template v-else>{{ fresh ? '已保存' : agoLabel }}</template>
        </span>
      </span>
    </Transition>
  </div>
</template>

<style scoped>
.ssp {
  display: inline-flex;
  align-items: center;
  height: 30px;
  padding: 0 11px;
  overflow: hidden;
  border-radius: 9999px;
  background: #f4f4f5;
  color: #52525b;
  font-size: 12px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  transition: background-color 280ms ease, color 280ms ease;
}
.ssp.is-saving {
  background: rgba(14, 165, 233, .11);
  color: #0369a1;
}
.ssp.is-fresh {
  background: rgba(16, 185, 129, .12);
  color: #047857;
}
.ssp.is-error {
  background: #fff1f2;
  color: var(--color-danger);
}
.ssp__inner {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}
.ssp__dot {
  width: 6px;
  height: 6px;
  border-radius: 9999px;
  background: currentColor;
  opacity: .65;
}
.ssp__errdot {
  width: 6px;
  height: 6px;
  border-radius: 9999px;
  background: currentColor;
}
.ssp__spin {
  animation: ssp-spin .9s linear infinite;
}
@keyframes ssp-spin {
  to { transform: rotate(360deg); }
}
.ssp__check {
  color: #10b981;
}
.ssp.is-saved .ssp__check {
  color: #71717a;
}
.ssp__check path.is-fresh {
  stroke-dasharray: 1;
  stroke-dashoffset: 1;
  animation: ssp-draw 250ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)) 80ms forwards;
}
@keyframes ssp-draw {
  to { stroke-dashoffset: 0; }
}
.ssp-swap-enter-active,
.ssp-swap-leave-active {
  transition: opacity 180ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)), transform 180ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)), filter 180ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1));
}
.ssp-swap-enter-from {
  opacity: 0;
  transform: translateY(7px);
  filter: blur(2px);
}
.ssp-swap-leave-to {
  opacity: 0;
  transform: translateY(-7px);
  filter: blur(2px);
}
@media (prefers-reduced-motion: reduce) {
  .ssp, .ssp-swap-enter-active, .ssp-swap-leave-active { transition: none; }
  .ssp__spin, .ssp__check path.is-fresh { animation: none; stroke-dashoffset: 0; }
}
</style>
