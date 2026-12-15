<script setup lang="ts">
// 复制胶囊按钮（1:1 复刻 kokonutui-pro/motion-button/copy-button）：
// 点击触发文字底色高光扫掠（clip-path）+ 右侧圆形按钮转墨色并自绘路径对勾；secret 模式支持 15 秒临时明文窥视。
import { computed, onBeforeUnmount, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    value: string
    prefix?: string
    secret?: boolean
    revealFor?: number
    label?: string
    resetAfter?: number
    compact?: boolean
  }>(),
  {
    prefix: '',
    secret: false,
    revealFor: 15000,
    label: '内容',
    resetAfter: 1800,
    compact: false,
  },
)

const emit = defineEmits<{ copy: [ok: boolean] }>()

const phase = ref<'idle' | 'copied' | 'failed'>('idle')
const sweepSeq = ref(0)
const revealed = ref(false)
const revealSeq = ref(0)
let resetTimer: number | undefined
let hideTimer: number | undefined

const masked = computed(() => props.secret && !revealed.value)
const displayed = computed(() => {
  if (!masked.value) return props.value
  const v = props.value
  if (v.length <= 12) return '•'.repeat(Math.max(4, v.length))
  return v.slice(0, 8) + '•'.repeat(Math.min(10, v.length - 12)) + v.slice(-4)
})

watch(
  () => [props.value, props.secret],
  () => {
    revealed.value = false
  },
)

onBeforeUnmount(() => {
  clearTimeout(resetTimer)
  clearTimeout(hideTimer)
})

async function doCopy() {
  let ok = false
  try {
    await navigator.clipboard.writeText(props.value)
    ok = true
  } catch {
    ok = false
  }
  emit('copy', ok)
  phase.value = ok ? 'copied' : 'failed'
  if (ok) sweepSeq.value += 1
  clearTimeout(resetTimer)
  resetTimer = window.setTimeout(() => {
    phase.value = 'idle'
  }, props.resetAfter)
}

function toggleReveal() {
  clearTimeout(hideTimer)
  revealSeq.value += 1
  if (revealed.value) {
    revealed.value = false
  } else {
    revealed.value = true
    hideTimer = window.setTimeout(() => {
      revealed.value = false
      revealSeq.value += 1
    }, props.revealFor)
  }
}

function onKeydown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'c') {
    e.preventDefault()
    void doCopy()
  }
}
</script>

<template>
  <div class="cp" :class="{ 'is-compact': compact }">
    <button
      type="button"
      class="cp__main"
      :class="{ 'has-eye': secret }"
      :aria-label="`复制${label}`"
      @click="doCopy"
      @keydown="onKeydown"
    >
      <span v-if="prefix" class="cp__prefix" aria-hidden="true">{{ prefix }}</span>
      <span class="cp__text-wrap">
        <span :key="`sw-${sweepSeq}`" class="cp__sweep" :class="{ 'is-active': sweepSeq > 0 }" aria-hidden="true" />
        <span :key="`rv-${revealSeq}`" class="cp__text" :class="{ 'is-masked': masked, 'is-swap': revealSeq > 0 }">
          {{ displayed }}
        </span>
      </span>
      <span class="cp__btn" :class="`is-${phase}`" aria-hidden="true">
        <svg v-if="phase === 'idle'" width="13" height="13" viewBox="0 0 16 16" fill="none">
          <rect x="5.5" y="5.5" width="8" height="8" rx="1.75" stroke="currentColor" stroke-width="1.5" />
          <path d="M10.5 5.5V4a1.5 1.5 0 0 0-1.5-1.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
        </svg>
        <svg v-else width="13" height="13" viewBox="0 0 14 14" fill="none">
          <path
            class="cp__draw"
            :d="phase === 'copied' ? 'M2.5 7.5 5.5 10.5 11.5 3.5' : 'M3.5 3.5 10.5 10.5 M10.5 3.5 3.5 10.5'"
            stroke="currentColor"
            stroke-width="2.2"
            stroke-linecap="round"
            stroke-linejoin="round"
            pathLength="1"
          />
        </svg>
      </span>
    </button>

    <button
      v-if="secret"
      type="button"
      class="cp__eye"
      :aria-label="revealed ? '隐藏明文' : '显示明文'"
      :aria-pressed="revealed"
      @click="toggleReveal"
    >
      <svg v-if="revealed" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24" />
        <path d="M1 1l22 22" />
      </svg>
      <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
        <circle cx="12" cy="12" r="3" />
      </svg>
    </button>
  </div>
</template>

<style scoped>
.cp {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  height: 40px;
  border-radius: 9999px;
  background: #ffffff;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, .1);
}
.cp.is-compact {
  height: 34px;
}
.cp__main {
  display: flex;
  flex: 1 1 auto;
  min-width: 0;
  height: 100%;
  align-items: center;
  gap: 8px;
  padding: 0 5px 0 14px;
  border-radius: 9999px;
  text-align: left;
  cursor: pointer;
}
.cp.is-compact .cp__main {
  padding-left: 12px;
}
.cp__main.has-eye {
  padding-right: 3px;
}
.cp__prefix {
  flex-shrink: 0;
  font-family: var(--font-mono);
  font-size: 12.5px;
  color: #a1a1aa;
  user-select: none;
}
.cp__text-wrap {
  position: relative;
  flex: 1 1 auto;
  min-width: 0;
  padding-right: 4px;
}
.cp__sweep {
  pointer-events: none;
  position: absolute;
  inset: -3px -4px;
  border-radius: 6px;
  background: rgba(91, 122, 74, .14);
  opacity: 0;
}
.cp__sweep.is-active {
  animation: cp-sweep 1.05s var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1));
}
@keyframes cp-sweep {
  0% { opacity: 1; clip-path: inset(0 100% 0 0); }
  30% { opacity: 1; clip-path: inset(0 0 0 0); }
  62% { opacity: 1; clip-path: inset(0 0 0 0); }
  100% { opacity: 0; clip-path: inset(0 0 0 0); }
}
.cp__text {
  position: relative;
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 20px;
  color: var(--color-ink);
  font-variant-numeric: tabular-nums;
}
.cp__text.is-masked {
  letter-spacing: .04em;
}
.cp__text.is-swap {
  animation: cp-in 160ms ease-out;
}
@keyframes cp-in {
  from { opacity: 0; }
}
.cp__btn {
  display: inline-grid;
  place-items: center;
  flex-shrink: 0;
  width: 30px;
  height: 30px;
  border-radius: 9999px;
  background: rgba(24, 24, 27, .06);
  color: #3f3f46;
  transition: background-color 150ms ease, color 150ms ease, transform 150ms var(--ease-kokonut);
}
.cp.is-compact .cp__btn {
  width: 26px;
  height: 26px;
}
.cp__main:hover .cp__btn.is-idle {
  background: rgba(24, 24, 27, .11);
  color: var(--color-ink);
}
.cp__main:active .cp__btn {
  transform: scale(.93);
}
.cp__btn.is-copied {
  background: var(--color-ink);
  color: #ffffff;
}
.cp__btn.is-failed {
  background: var(--color-danger);
  color: #ffffff;
}
.cp__draw {
  stroke-dasharray: 1;
  stroke-dashoffset: 1;
  animation: cp-draw 240ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)) 30ms forwards;
}
@keyframes cp-draw {
  to { stroke-dashoffset: 0; }
}
.cp__eye {
  display: inline-grid;
  place-items: center;
  flex-shrink: 0;
  width: 30px;
  height: 30px;
  margin-right: 5px;
  border-radius: 9999px;
  color: #71717a;
  transition: background-color 150ms ease, color 150ms ease;
}
.cp__eye:hover {
  background: rgba(24, 24, 27, .06);
  color: var(--color-ink);
}
@media (prefers-reduced-motion: reduce) {
  .cp__sweep.is-active { animation: none; }
  .cp__text.is-swap { animation: none; }
  .cp__draw { animation: none; stroke-dashoffset: 0; }
  .cp__btn, .cp__eye { transition: none; }
}
</style>
