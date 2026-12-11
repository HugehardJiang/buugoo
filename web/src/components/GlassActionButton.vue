<script setup lang="ts">
// Kokonut UI 异步动作按钮（复刻 ai-schedule BookButton：墨色顶高光胶囊、柔焦位移文字切换、600ms 线性旋转器与自绘对勾）。
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'

export type GlassActionState = 'idle' | 'pending' | 'success'

export type GlassActionSweep = {
  change?: () => unknown
  from?: unknown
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
    material?: 'clear' | 'tinted'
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

const state = ref<GlassActionState>('idle')
const failed = ref(false)
let resetTimer = 0
let navTimer = 0
let runId = 0
let alive = true

const currentLabel = computed(() => {
  if (state.value === 'pending') return props.pendingLabel ?? props.label
  if (state.value === 'success') return props.successLabel ?? props.label
  if (failed.value) return props.errorLabel ?? props.label
  return props.label
})

function clearTimers() {
  window.clearTimeout(resetTimer)
  window.clearTimeout(navTimer)
  resetTimer = 0
  navTimer = 0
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
  },
)

watch(state, (next) => {
  if (next === 'success') scheduleResetAfterSuccess()
  else window.clearTimeout(resetTimer)
})

async function trigger() {
  if (state.value !== 'idle' || props.disabled) return
  const id = ++runId
  const current = () => alive && id === runId
  failed.value = false
  state.value = 'pending'

  try {
    await props.onAction()
    if (!current()) return
    state.value = 'success'
    const turn = props.sweep === true ? {} : props.sweep || null
    if (turn?.change) {
      const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
      if (!reduced) {
        await new Promise<void>((resolve) => {
          navTimer = window.setTimeout(resolve, 260)
        })
      }
      if (current()) {
        await nextTick()
        await turn.change()
      }
    }
  } catch (error) {
    if (current()) {
      state.value = 'idle'
      failed.value = true
    }
    props.onActionError?.(error)
  }
}

function onButtonClick() {
  if (props.type === 'submit') return
  void trigger()
}

onBeforeUnmount(() => {
  alive = false
  clearTimers()
})

defineExpose({ trigger })
</script>

<template>
  <button
    :type="type"
    :data-state="state"
    :aria-busy="state === 'pending'"
    :aria-disabled="state !== 'idle' || undefined"
    :disabled="disabled"
    :class="['ku-act', `ku-act--${size}`, `ku-act--${material}`]"
    @click="onButtonClick"
  >
    <Transition name="ku-swap" mode="out-in">
      <span :key="`${state}:${currentLabel}`" class="ku-act__inner">
        <svg
          v-if="state === 'pending'"
          class="ku-act__spin"
          viewBox="0 0 16 16"
          fill="none"
          aria-hidden="true"
        >
          <circle cx="8" cy="8" r="6" stroke="currentColor" stroke-width="1.8" stroke-opacity="0.26" />
          <path d="M14 8a6 6 0 0 0-6-6" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
        </svg>
        <svg
          v-else-if="state === 'success'"
          class="ku-act__ico"
          viewBox="0 0 16 16"
          fill="none"
          aria-hidden="true"
        >
          <path
            class="ku-draw-check"
            d="M3.5 8.5l3 3 6-7"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
        <span class="ku-act__label">{{ currentLabel }}</span>
        <svg
          v-if="state === 'idle'"
          class="ku-act__arrow"
          viewBox="0 0 16 16"
          fill="none"
          aria-hidden="true"
        >
          <path
            d="M3.5 8h9m0 0L9 4.5M12.5 8 9 11.5"
            stroke="currentColor"
            stroke-width="1.6"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </span>
    </Transition>
    <span role="status" class="sr-only">
      {{ state === 'pending' ? (pendingLabel ?? '') : state === 'success' ? (successLabel ?? '') : failed ? (errorLabel ?? '') : '' }}
    </span>
  </button>
</template>

<style scoped>
.ku-act {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  border: 0;
  border-radius: 9999px;
  font-weight: 500;
  letter-spacing: -0.01em;
  white-space: nowrap;
  cursor: pointer;
  overflow: hidden;
  transition:
    background-color 150ms var(--ease-kokonut),
    box-shadow 180ms var(--ease-kokonut),
    transform 160ms var(--ease-kokonut),
    opacity 150ms ease;
}
.ku-act--sm { height: 32px; padding: 0 15px; font-size: 13px; }
.ku-act--md { height: 38px; padding: 0 18px; font-size: 13.5px; }
.ku-act--lg { height: 42px; padding: 0 22px; font-size: 14px; }

.ku-act--tinted {
  background: var(--color-ink);
  color: #ffffff;
  box-shadow: var(--ku-shadow-btn);
}
.ku-act--tinted:hover:not(:disabled) {
  background: var(--color-ink-hover);
}
.ku-act--tinted:active:not(:disabled) {
  background: #3f3f46;
  transform: scale(0.985);
}

.ku-act--clear {
  background: #ffffff;
  color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.1);
}
.ku-act--clear:hover:not(:disabled) {
  background: #f4f4f5;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.06), 0 0 0 1px rgba(0, 0, 0, 0.16);
}
.ku-act--clear:active:not(:disabled) {
  transform: scale(0.985);
}

.ku-act:focus-visible {
  outline: 2px solid var(--color-accent);
  outline-offset: 2px;
}
.ku-act:disabled {
  cursor: not-allowed;
  opacity: 0.45;
}
.ku-act[aria-disabled='true'] {
  cursor: default;
}

.ku-act__inner {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
}
.ku-act__ico,
.ku-act__spin,
.ku-act__arrow {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}
.ku-act__arrow {
  opacity: 0.78;
  transition: transform 180ms var(--ease-kokonut), opacity 150ms ease;
}
.ku-act:hover:not(:disabled) .ku-act__arrow {
  transform: translateX(2px);
  opacity: 1;
}
.ku-act__spin {
  animation: ku-act-spin 600ms linear infinite;
}
@keyframes ku-act-spin {
  to { transform: rotate(1turn); }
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
  .ku-act,
  .ku-act__arrow {
    transition: none;
  }
  .ku-act__spin {
    animation: none;
  }
}
</style>
