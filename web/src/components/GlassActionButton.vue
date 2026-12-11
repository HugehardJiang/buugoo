<script setup lang="ts">
// 液态玻璃异步动作按钮（忠实移植自 bilalgursen/liquid-glass glass-action-button.tsx，MIT）：
// 闲置时右侧箭头独立悬浮为玻璃液滴；点击后液滴融并回主体、逐字清晰显影、切换加载与自绘对勾，并在成功时触发波纹转场。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { GlassLayerControl, GlassMaterial } from '../liquid-glass/mountLayer'
import type { SweepFrom } from '../liquid-glass/glass-sweep'

export type GlassActionState = 'idle' | 'pending' | 'success'

export type GlassActionSweep = {
  change?: () => unknown
  from?: SweepFrom
  colors?: readonly string[] | null
  tune?: Record<string, unknown>
}

const props = withDefaults(
  defineProps<{
    label: string
    pendingLabel?: string
    successLabel?: string
    errorLabel?: string
    onAction: () => unknown
    onActionError?: (error: unknown) => void
    resetAfter?: number
    resetKey?: unknown
    sweep?: boolean | GlassActionSweep
    material?: GlassMaterial
    size?: 'sm' | 'md' | 'lg'
    tint?: number
    disabled?: boolean
    type?: 'button' | 'submit'
  }>(),
  {
    pendingLabel: undefined,
    successLabel: undefined,
    errorLabel: undefined,
    onActionError: undefined,
    resetAfter: 0,
    resetKey: undefined,
    sweep: false,
    material: 'tinted',
    size: 'lg',
    tint: undefined,
    disabled: false,
    type: 'button',
  },
)

const SIZES = {
  sm: { host: 'gab--sm', drop: 'gab__drop--sm', apart: 52, merged: 30, cap: 32 },
  md: { host: 'gab--md', drop: 'gab__drop--md', apart: 65, merged: 36, cap: 40 },
  lg: { host: 'gab--lg', drop: 'gab__drop--lg', apart: 78, merged: 42, cap: 48 },
} as const

const LETTER_DURATION = 0.25
const LETTER_GAP = 0.01
const CHECK_DURATION = 0.54
const SUCCESS_WAIT = 0.6

const s = computed(() => SIZES[props.size])
const btnRef = ref<HTMLButtonElement | null>(null)
const sizerRef = ref<HTMLSpanElement | null>(null)

const state = ref<GlassActionState>('idle')
const failed = ref(false)
const touched = ref(false)
const labelWidth = ref<number>()

const currentLabel = computed(() => {
  if (state.value === 'pending') return props.pendingLabel ?? props.label
  if (state.value === 'success') return props.successLabel ?? props.label
  if (failed.value) return props.errorLabel ?? props.label
  return props.label
})

const chars = computed(() => Array.from(currentLabel.value))

const swollenHold = computed(() => {
  const entrance = !touched.value ? 0 : LETTER_DURATION + LETTER_GAP * Math.max(0, chars.value.length - 1)
  return Math.max(entrance, touched.value ? CHECK_DURATION : 0) + SUCCESS_WAIT
})

let glassControl: GlassLayerControl | null = null
let ro: ResizeObserver | null = null
let resetTimer = 0
let fallbackChangeTimer = 0
let runId = 0
let alive = true

function syncLabelWidth() {
  const el = sizerRef.value
  if (el) labelWidth.value = el.offsetWidth
}

function clearTimers() {
  window.clearTimeout(resetTimer)
  window.clearTimeout(fallbackChangeTimer)
  resetTimer = 0
  fallbackChangeTimer = 0
}

function scheduleResetAfterSuccess() {
  window.clearTimeout(resetTimer)
  if (state.value !== 'success' || !props.resetAfter) return
  resetTimer = window.setTimeout(() => {
    if (!alive) return
    state.value = 'idle'
  }, props.resetAfter)
}

watch(
  () => props.resetKey,
  (nextVal, prevVal) => {
    if (Object.is(nextVal, prevVal)) return
    runId++
    clearTimers()
    state.value = 'idle'
    failed.value = false
    void nextTick(syncLabelWidth)
  },
)

watch(currentLabel, () => {
  void nextTick(syncLabelWidth)
})

watch(state, (next) => {
  glassControl?.setDroplet(next === 'idle' ? 'apart' : 'merged')
  if (next === 'success') scheduleResetAfterSuccess()
  else window.clearTimeout(resetTimer)
})

async function trigger() {
  const host = btnRef.value
  if (!host || state.value !== 'idle' || props.disabled) return
  const id = ++runId
  const current = () => alive && id === runId
  touched.value = true
  failed.value = false
  state.value = 'pending'

  const work = new Promise<unknown>((resolve) => resolve(props.onAction()))
  const land = () => {
    if (!current()) return
    state.value = 'success'
    glassControl?.pulse(swollenHold.value)
  }
  const fail = (error: unknown) => {
    if (current()) {
      state.value = 'idle'
      failed.value = true
    }
    props.onActionError?.(error)
  }

  const turn = props.sweep === true ? {} : props.sweep || null
  if (!turn) {
    work.then(land, fail)
    return
  }

  const change = async () => {
    land()
    await nextTick()
    if (turn.change) await turn.change()
  }

  try {
    const { sweepFrom, sweepPage } = await import('../liquid-glass/glass-sweep')
    if (!current()) return
    const from = sweepFrom(host, turn.from)
    if (props.material === 'clear') from.under = null
    if (
      sweepPage({
        ...from,
        colors: turn.colors,
        tune: turn.tune as never,
        work,
        change,
      })
    ) {
      work.catch(fail)
      return
    }
  } catch {
    // 降级路径：继续执行普通状态流与页面切换
  }

  work.then(
    async () => {
      if (!current()) return
      land()
      if (turn.change) {
        const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
        if (!reduced) {
          await new Promise<void>((resolve) => {
            fallbackChangeTimer = window.setTimeout(resolve, 360)
          })
        }
        if (current()) await turn.change()
      }
    },
    fail,
  )
}

function onButtonClick() {
  // submit 按钮交给表单 @submit.prevent 触发，保证原生校验生效且只触发一次
  if (props.type === 'submit') return
  void trigger()
}

onMounted(() => {
  alive = true
  syncLabelWidth()
  const sizer = sizerRef.value
  if (sizer && 'ResizeObserver' in window) {
    ro = new ResizeObserver(syncLabelWidth)
    ro.observe(sizer)
  }
  const host = btnRef.value
  if (!host) return
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  if (reduced) return
  void import('../liquid-glass/mountLayer').then(({ CLEAR_OPTICS, mountGlassLayerControl }) => {
    if (!alive || !host.isConnected) return
    glassControl = mountGlassLayerControl(host, {
      material: props.material,
      tint: props.tint ?? (props.material === 'clear' ? 0.62 : undefined),
      blur: props.material === 'clear' ? 2 : 0,
      swell: true,
      pull: true,
      droplet: state.value === 'idle' ? 'apart' : 'merged',
      optics: props.material === 'clear' ? CLEAR_OPTICS : undefined,
    })
  })
})

onBeforeUnmount(() => {
  alive = false
  clearTimers()
  ro?.disconnect()
  ro = null
  glassControl?.dispose()
  glassControl = null
})

defineExpose({ trigger })
</script>

<template>
  <button
    ref="btnRef"
    :type="type"
    data-glass-host=""
    data-glass-off=""
    data-glass-tempo="quick"
    :data-state="state"
    :aria-busy="state === 'pending'"
    :aria-disabled="state !== 'idle' || undefined"
    :disabled="disabled"
    :style="{ paddingRight: `${s.merged}px` }"
    :class="['gab', s.host, `gab--${material}`]"
    @click="onButtonClick"
  >
    <span
      aria-hidden="true"
      class="gab__label-box"
      :style="{ width: labelWidth !== undefined ? `${labelWidth}px` : undefined }"
    >
      <span ref="sizerRef" class="gab__sizer">{{ currentLabel }}</span>
      <span :key="`${state}:${currentLabel}`" class="gab__letters">
        <span
          v-for="(ch, idx) in chars"
          :key="`${idx}-${ch}`"
          :data-glass-letter="touched ? '' : undefined"
          :style="touched ? { '--glass-c': idx } : undefined"
        >{{ ch === ' ' ? '\u00a0' : ch }}</span>
      </span>
    </span>

    <span
      aria-hidden="true"
      class="gab__spacer"
      :style="{ width: state === 'idle' ? `${s.apart - s.merged}px` : '0px' }"
    />

    <span
      v-if="state === 'idle'"
      aria-hidden="true"
      data-glass-fallback=""
      class="gab__divider"
      :style="{ right: `${s.cap}px` }"
    />

    <span
      aria-hidden="true"
      data-glass-drop=""
      :class="['gab__drop', s.drop]"
      :style="{ translate: state === 'idle' ? undefined : '-3px' }"
    >
      <span :key="state" class="gab__drop-inner" :data-glass-in="touched ? '' : undefined">
        <svg
          v-if="state === 'pending'"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2.5"
          stroke-linecap="round"
          stroke-linejoin="round"
          data-glass-spin=""
          aria-hidden="true"
        >
          <path d="M21 12a9 9 0 1 1-6.22-8.56" />
        </svg>
        <svg
          v-else-if="state === 'success'"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2.5"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path data-glass-draw="" d="M4.5 12.75l6 6 9-13.5" />
        </svg>
        <svg
          v-else
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M4 12h14" />
          <path d="m11 5 7 7-7 7" />
        </svg>
      </span>
    </span>

    <span class="sr-only">{{ label }}</span>
    <span role="status" class="sr-only">
      {{ state === 'pending' ? (pendingLabel ?? '') : state === 'success' ? (successLabel ?? '') : failed ? (errorLabel ?? '') : '' }}
    </span>
  </button>
</template>

<style scoped>
.gab {
  position: relative;
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  border: 0;
  border-radius: 9999px;
  font-weight: 600;
  letter-spacing: -0.01em;
  white-space: nowrap;
  cursor: pointer;
  outline: none;
  user-select: none;
  -webkit-tap-highlight-color: transparent;
}
.gab--sm { height: 32px; padding-left: 16px; font-size: 13px; }
.gab--md { height: 40px; padding-left: 20px; font-size: 14px; }
.gab--lg { height: 48px; padding-left: 24px; font-size: 15px; }

.gab--tinted {
  background: var(--color-ink);
  color: var(--color-on-dark);
}
.gab--clear {
  border: 1px solid rgba(20, 20, 19, 0.12);
  background: rgba(255, 255, 255, 0.72);
  color: var(--color-ink);
  box-shadow: var(--md-elev-1);
}
.gab:focus-visible {
  outline: 2px solid var(--color-accent);
  outline-offset: 3px;
}
.gab:disabled {
  cursor: not-allowed;
  opacity: 0.42;
}
.gab[aria-disabled='true'] {
  cursor: default;
}

.gab__label-box {
  position: relative;
  display: inline-flex;
  box-sizing: content-box;
  margin: -16px;
  padding: 16px;
  overflow: hidden;
  scale: var(--glass-bend, 1);
  transition: width 300ms cubic-bezier(0.2, 0.8, 0.2, 1);
  -webkit-mask-image:
    linear-gradient(to right, transparent, #000 8px, #000 calc(100% - 8px), transparent),
    linear-gradient(to bottom, transparent, #000 8px, #000 calc(100% - 8px), transparent);
  -webkit-mask-composite: source-in;
  mask-image:
    linear-gradient(to right, transparent, #000 8px, #000 calc(100% - 8px), transparent),
    linear-gradient(to bottom, transparent, #000 8px, #000 calc(100% - 8px), transparent);
  mask-composite: intersect;
}
.gab__sizer {
  position: absolute;
  visibility: hidden;
  pointer-events: none;
  white-space: nowrap;
}
.gab__letters {
  display: inline-flex;
  white-space: nowrap;
}
.gab__spacer {
  flex-shrink: 0;
  height: 1px;
  transition: width 300ms cubic-bezier(0.2, 0.8, 0.2, 1);
}
.gab__divider {
  position: absolute;
  top: 8px;
  bottom: 8px;
  width: 1px;
  background: currentColor;
  opacity: 0.2;
  pointer-events: none;
}
.gab__drop {
  position: absolute;
  top: 0;
  right: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;
  scale: var(--glass-bend, 1);
  transition: translate 300ms cubic-bezier(0.2, 0.8, 0.2, 1);
}
.gab__drop--sm { width: 32px; height: 32px; }
.gab__drop--md { width: 40px; height: 40px; }
.gab__drop--lg { width: 48px; height: 48px; }
.gab__drop--sm svg { width: 14px; height: 14px; flex-shrink: 0; }
.gab__drop--md svg { width: 16px; height: 16px; flex-shrink: 0; }
.gab__drop--lg svg { width: 18px; height: 18px; flex-shrink: 0; }
.gab__drop-inner {
  display: flex;
  align-items: center;
  justify-content: center;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

@media (prefers-reduced-motion: reduce) {
  .gab__label-box,
  .gab__spacer,
  .gab__drop {
    transition: none;
  }
}
</style>
