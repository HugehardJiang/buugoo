<script setup lang="ts">
// 长按危险确认按钮（1:1 复刻 kokonutui-pro/card/api-keys-card HoldButton）：
// 按住或长按空格/回车键 0.9s 后触发 confirm，松手即 3 倍速倒带回弹，避免误删。
import { onBeforeUnmount, ref } from 'vue'

const props = withDefaults(
  defineProps<{
    label: string
    holdingLabel?: string
    duration?: number
    disabled?: boolean
  }>(),
  {
    holdingLabel: '继续按住',
    duration: 900,
    disabled: false,
  },
)

const emit = defineEmits<{ confirm: [] }>()

const fillRef = ref<HTMLElement | null>(null)
const holding = ref(false)
let anim: Animation | null = null

function startHold() {
  if (props.disabled || holding.value) return
  const el = fillRef.value
  if (!el) return
  holding.value = true
  const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  if (reduce) {
    anim = el.animate([{ transform: 'scaleX(0)' }, { transform: 'scaleX(1)' }], {
      duration: 280,
      fill: 'both',
    })
  } else if (anim) {
    anim.playbackRate = 1
    anim.play()
    return
  } else {
    anim = el.animate([{ transform: 'scaleX(0)' }, { transform: 'scaleX(1)' }], {
      duration: props.duration,
      easing: 'cubic-bezier(0.4, 0, 0.6, 1)',
      fill: 'both',
    })
  }
  anim.onfinish = () => {
    const rate = anim?.playbackRate ?? 1
    holding.value = false
    anim = null
    if (rate > 0) emit('confirm')
  }
}

function cancelHold() {
  holding.value = false
  if (anim && anim.playState === 'running') {
    anim.playbackRate = -3
  }
}

onBeforeUnmount(() => {
  anim?.cancel()
  anim = null
})
</script>

<template>
  <button
    type="button"
    class="hold-btn"
    :class="{ 'is-holding': holding }"
    :disabled="disabled"
    :aria-label="`${label}（长按确认）`"
    @contextmenu.prevent
    @pointerdown="($event.button === 0) && startHold()"
    @pointerup="cancelHold"
    @pointerleave="cancelHold"
    @pointercancel="cancelHold"
    @keydown="($event.key === ' ' || $event.key === 'Enter') && !$event.repeat && ($event.preventDefault(), startHold())"
    @keyup="($event.key === ' ' || $event.key === 'Enter') && cancelHold()"
  >
    <span ref="fillRef" class="hold-btn__fill" aria-hidden="true" />
    <span class="hold-btn__label">{{ holding ? holdingLabel : label }}</span>
  </button>
</template>

<style scoped>
.hold-btn {
  position: relative;
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  height: 30px;
  padding: 0 13px;
  overflow: hidden;
  border-radius: 9999px;
  background: #fff1f2;
  color: #be123c;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
  user-select: none;
  cursor: pointer;
  transition: background-color 150ms ease, color 150ms ease;
}
.hold-btn:hover:not(:disabled) {
  background: #ffe4e6;
}
.hold-btn.is-holding {
  background: #dc2626;
  color: #ffffff;
}
.hold-btn:disabled {
  opacity: .45;
  cursor: not-allowed;
}
.hold-btn__fill {
  position: absolute;
  inset: 0;
  background: rgba(153, 27, 27, .38);
  transform-origin: left center;
  transform: scaleX(0);
}
.hold-btn__label {
  position: relative;
  white-space: nowrap;
}
</style>
