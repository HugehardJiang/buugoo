<script setup lang="ts">
// Kokonut UI 堆叠通知中心：纯净白卡 + 1px 细边 + EASE_OUT 柔和弹性入离场，保留堆叠展开、悬停暂停与滑动消除。
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { dismissAllToasts, dismissToast, pauseToasts, resumeToasts, toasts, triggerToastAction, type ToastItem, type ToastSwipeDir } from '../toast'

const props = withDefaults(
  defineProps<{
    title?: string
    lessLabel?: string
    clearLabel?: string
    offset?: number
  }>(),
  {
    title: '通知',
    lessLabel: '收起',
    clearLabel: '清空',
    offset: 16,
  },
)

const GAP = 8
const HEAD = 44

const regionEl = ref<HTMLElement | null>(null)
const listed = ref(false)
const keptHead = ref(false)
const clearing = ref(false)

const heights = reactive<Record<number, number>>({})
const frozenSlot = reactive<Record<number, { index: number; offset: number }>>({})
const swipeDelta = reactive<Record<number, { x: number; y: number }>>({})
const swipingId = ref<number | null>(null)

const itemEls = new Map<number, HTMLElement>()
const itemObservers = new Map<number, ResizeObserver>()

const activeToasts = computed(() => toasts.filter((t) => !t.leaving))
const totalCount = computed(() => toasts.length)
const stayingCount = computed(() => activeToasts.value.length)
const open = computed(() => listed.value && totalCount.value > 1)
const headShown = computed(() => open.value && stayingCount.value > 1)

const activeMetrics = computed(() => {
  const map = new Map<number, { index: number; offset: number }>()
  let offset = 0
  activeToasts.value.forEach((item, idx) => {
    map.set(item.id, { index: idx, offset })
    offset += (heights[item.id] ?? 48) + GAP
  })
  return { map, totalHeight: Math.max(0, offset - GAP) }
})

const frontHeight = computed(() => {
  const first = activeToasts.value[0] ?? toasts[0]
  return first ? (heights[first.id] ?? 48) : 0
})

const regionHeight = computed(() => {
  if (!totalCount.value) return 0
  if (open.value) {
    return activeMetrics.value.totalHeight + (totalCount.value > 1 ? HEAD : 0)
  }
  return frontHeight.value
})

const regionStyle = computed(() => {
  const edge = `${Math.max(0, props.offset)}px`
  return {
    top: `calc(env(safe-area-inset-top, 0px) + ${edge})`,
    right: `calc(env(safe-area-inset-right, 0px) + ${edge})`,
    height: regionHeight.value ? `${regionHeight.value}px` : '0px',
    '--gt-behind': open.value ? 'visible' : 'hidden',
  }
})

let headKeepTimer = 0
watch(totalCount, (next) => {
  if (next < 2) listed.value = false
  window.clearTimeout(headKeepTimer)
  if (next > 1) {
    keptHead.value = true
  } else {
    headKeepTimer = window.setTimeout(() => {
      keptHead.value = false
    }, 260)
  }
})

watch(headShown, (shown) => {
  if (!shown) clearing.value = false
})

function slotFor(item: ToastItem) {
  if (item.leaving && frozenSlot[item.id]) return frozenSlot[item.id]
  return activeMetrics.value.map.get(item.id) ?? frozenSlot[item.id] ?? { index: 0, offset: 0 }
}

function toastStyle(item: ToastItem) {
  const slot = slotFor(item)
  const h = heights[item.id] ?? 48
  const fh = frontHeight.value || h
  const isFront = !item.leaving && slot.index === 0
  const y = open.value ? slot.offset + HEAD : slot.index * 8
  const swipe = swipeDelta[item.id]
  const tx = swipe ? `${swipe.x.toFixed(1)}px` : '0px'
  const ty = swipe ? `${(y + swipe.y).toFixed(1)}px` : `${y}px`
  const scale = item.leaving
    ? (1 - (1 - (open.value ? 1 : 0)) * slot.index * 0.045) * 0.98
    : 1 - (1 - (open.value ? 1 : 0)) * slot.index * 0.045
  const heightPx = isFront || open.value ? h : fh

  return {
    height: `${heightPx}px`,
    zIndex: 100 - slot.index,
    translate: item.leaving && item.swipeDir
      ? item.swipeDir === 'left'
        ? `-110% ${y}px`
        : item.swipeDir === 'right'
          ? `110% ${y}px`
          : `0 ${y - 64}px`
      : `${tx} ${ty}`,
    scale: String(scale),
  }
}

function setItemRef(item: ToastItem, node: unknown) {
  const prevEl = itemEls.get(item.id)
  const el = node instanceof HTMLElement ? node : null
  if (prevEl === el) return

  if (prevEl) {
    itemObservers.get(item.id)?.disconnect()
    itemObservers.delete(item.id)
    itemEls.delete(item.id)
  }

  if (!el) return
  itemEls.set(item.id, el)
  heights[item.id] = el.scrollHeight || el.offsetHeight || 48
  frozenSlot[item.id] = activeMetrics.value.map.get(item.id) ?? { index: 0, offset: 0 }

  if ('ResizeObserver' in window) {
    const inner = el.querySelector<HTMLElement>('.gt-toast__inner')
    const target = inner ?? el
    const ro = new ResizeObserver(() => {
      const nextH = Math.ceil(target.getBoundingClientRect().height)
      if (nextH > 0 && heights[item.id] !== nextH) {
        heights[item.id] = nextH
      }
    })
    ro.observe(target)
    itemObservers.set(item.id, ro)
  }
}

watch(
  () => activeToasts.value.map((t) => `${t.id}:${t.leaving ? 1 : 0}`).join('|'),
  () => {
    for (const item of activeToasts.value) {
      const m = activeMetrics.value.map.get(item.id)
      if (m) frozenSlot[item.id] = { ...m }
    }
  },
)

let dragState: { id: number; pointerId: number; startX: number; startY: number; moved: boolean } | null = null
let downSpot = { x: 0, y: 0 }

function onToastPointerDown(item: ToastItem, e: PointerEvent) {
  downSpot = { x: e.clientX, y: e.clientY }
  if (e.button !== 0 || (e.target instanceof Element && e.target.closest('button, a'))) return
  const el = itemEls.get(item.id)
  if (!el) return
  el.setPointerCapture?.(e.pointerId)
  dragState = { id: item.id, pointerId: e.pointerId, startX: e.clientX, startY: e.clientY, moved: false }
  swipingId.value = item.id
}

function onToastPointerMove(item: ToastItem, e: PointerEvent) {
  if (!dragState || dragState.id !== item.id || dragState.pointerId !== e.pointerId) return
  const dx = e.clientX - dragState.startX
  const dy = Math.min(0, e.clientY - dragState.startY)
  if (!dragState.moved && Math.hypot(dx, dy) < 5) return
  dragState.moved = true
  swipeDelta[item.id] = { x: dx, y: dy * 0.45 }
}

function onToastPointerUp(item: ToastItem, e: PointerEvent) {
  if (!dragState || dragState.id !== item.id || dragState.pointerId !== e.pointerId) return
  const d = dragState
  dragState = null
  swipingId.value = null
  const delta = swipeDelta[item.id]
  delete swipeDelta[item.id]
  if (!d.moved || !delta || e.type === 'pointercancel') return
  let dir: ToastSwipeDir | null = null
  if (Math.abs(delta.x) >= 72) dir = delta.x > 0 ? 'right' : 'left'
  else if (delta.y <= -40) dir = 'up'
  if (dir) dismissToast(item.id, dir)
}

function onRegionClick(e: MouseEvent) {
  if (open.value || totalCount.value < 2) return
  if (e.target instanceof Element && e.target.closest('button, a, input, textarea, select')) return
  if (Math.hypot(e.clientX - downSpot.x, e.clientY - downSpot.y) > 6) return
  listed.value = true
}

function onRegionFocusIn(e: FocusEvent) {
  pauseToasts()
  if (!open.value && totalCount.value > 1 && e.target instanceof Element && e.target.matches(':focus-visible')) {
    listed.value = true
  }
}

function onRegionFocusOut(e: FocusEvent) {
  const next = e.relatedTarget
  if (next instanceof Node && regionEl.value?.contains(next)) return
  resumeToasts()
}

onBeforeUnmount(() => {
  window.clearTimeout(headKeepTimer)
  for (const ro of itemObservers.values()) ro.disconnect()
  itemEls.clear()
  itemObservers.clear()
})
</script>

<template>
  <section
    v-if="totalCount > 0"
    ref="regionEl"
    :data-listed="open ? '' : undefined"
    class="gt-region"
    :style="regionStyle"
    aria-live="polite"
    aria-label="系统通知"
    @pointerenter="pauseToasts"
    @pointerleave="resumeToasts"
    @focusin="onRegionFocusIn"
    @focusout="onRegionFocusOut"
    @click="onRegionClick"
  >
    <div
      v-if="totalCount > 1 || keptHead"
      class="gt-head"
      :class="{ 'is-shown': headShown }"
      :inert="!headShown"
    >
      <div class="gt-head__bar" :class="{ 'is-shown': headShown }">
        <span class="gt-head__title">{{ title }}</span>
        <button
          type="button"
          class="gt-head__pill"
          :aria-label="lessLabel"
          @click.stop="listed = false"
        >
          {{ lessLabel }}
        </button>
        <button
          type="button"
          class="gt-head__pill gt-head__pill--clear"
          :aria-label="clearLabel"
          @click.stop="dismissAllToasts()"
          @pointerenter="clearing = true"
          @pointerleave="clearing = false"
        >
          {{ clearLabel }}
        </button>
      </div>
    </div>

    <div
      v-for="item in toasts"
      :key="item.id"
      :ref="(el) => setItemRef(item, el)"
      :data-front="!item.leaving && slotFor(item).index === 0 ? '' : undefined"
      :data-ending-style="item.leaving ? '' : undefined"
      :data-swiping="swipingId === item.id ? '' : undefined"
      :data-type="item.tone"
      class="gt-toast"
      :style="toastStyle(item)"
      role="status"
      tabindex="0"
      @pointerdown="onToastPointerDown(item, $event)"
      @pointermove="onToastPointerMove(item, $event)"
      @pointerup="onToastPointerUp(item, $event)"
      @pointercancel="onToastPointerUp(item, $event)"
      @keydown.esc.stop="dismissToast(item.id)"
    >
      <div class="gt-toast__inner" :class="{ 'is-behind': !open && (item.leaving || slotFor(item).index > 0) }">
        <svg v-if="item.tone === 'success'" class="gt-toast__ico gt-toast__ico--success" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path class="ku-draw-check" d="M3.5 8.5l3 3 6-7" />
        </svg>
        <svg v-else-if="item.tone === 'info'" class="gt-toast__ico gt-toast__ico--info" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="12" cy="12" r="9" opacity="0.35" />
          <path d="M12 11v5.5M12 7.75v.01" />
        </svg>
        <svg v-else-if="item.tone === 'warning'" class="gt-toast__ico gt-toast__ico--warning" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M12 4.5l8.5 14.5h-17z" opacity="0.35" />
          <path d="M12 10.5v3.75M12 16.9v.01" />
        </svg>
        <svg v-else-if="item.tone === 'danger'" class="gt-toast__ico gt-toast__ico--danger" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="12" cy="12" r="9" opacity="0.35" />
          <path d="M9 9l6 6M15 9l-6 6" />
        </svg>
        <svg v-else-if="item.tone === 'loading'" class="gt-toast__ico gt-toast__ico--spin" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
          <circle cx="8" cy="8" r="6" opacity="0.22" />
          <path d="M14 8a6 6 0 0 0-6-6" />
        </svg>

        <div class="gt-toast__body">
          <div class="gt-toast__title">{{ item.text }}</div>
          <div v-if="item.description" class="gt-toast__desc">{{ item.description }}</div>
        </div>

        <button
          v-if="item.actionLabel"
          type="button"
          class="gt-toast__action"
          @click.stop="triggerToastAction(item.id)"
        >
          {{ item.actionLabel }}
        </button>
      </div>

      <button
        type="button"
        class="gt-toast__close"
        aria-label="关闭通知"
        @click.stop="dismissToast(item.id)"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true">
          <path d="M6 6l12 12M18 6L6 18" />
        </svg>
      </button>
    </div>
  </section>
</template>

<style scoped>
.gt-region {
  position: fixed;
  z-index: 2000;
  width: min(352px, calc(100vw - 32px));
  margin: 0;
  padding: 0;
  overflow: visible;
  contain: layout;
  pointer-events: auto;
  -webkit-tap-highlight-color: transparent;
}

.gt-head {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 36px;
  pointer-events: none;
  translate: 0 6px;
  transition: translate 240ms var(--ease-kokonut);
}
.gt-head.is-shown {
  pointer-events: auto;
  translate: 0 0;
}

.gt-head__bar {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 100%;
  padding: 0 4px 0 8px;
  color: var(--color-ink);
  opacity: 0;
  transition: opacity 220ms var(--ease-kokonut);
}
.gt-head__bar.is-shown {
  opacity: 1;
}
.gt-head__title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-secondary);
}
.gt-head__pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 26px;
  padding: 0 11px;
  border: 0;
  border-radius: 9999px;
  background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.05), 0 0 0 1px rgba(0, 0, 0, 0.08);
  color: var(--color-ink);
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
  transition: background-color 150ms ease, transform 150ms var(--ease-kokonut);
}
.gt-head__pill:hover {
  background: #f4f4f5;
}
.gt-head__pill:active {
  transform: scale(0.96);
}
.gt-head__pill--clear:hover {
  color: var(--color-danger);
}

@keyframes gt-pop-in {
  from {
    opacity: 0;
    transform: translate3d(0, -8px, 0) scale(0.96);
    filter: blur(3px);
  }
}

.gt-toast {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  transform-origin: center top;
  border-radius: 16px;
  border: 0;
  background: #ffffff;
  box-shadow: 0 8px 28px rgba(0, 0, 0, 0.09), 0 0 0 1px rgba(0, 0, 0, 0.08);
  color: var(--color-ink);
  font-size: 13.5px;
  outline: none;
  user-select: none;
  touch-action: pan-y;
  animation: gt-pop-in 300ms var(--ease-kokonut) both;
  transition:
    translate 340ms var(--ease-kokonut),
    scale 340ms var(--ease-kokonut),
    height 340ms var(--ease-kokonut),
    opacity 200ms var(--ease-kokonut);
}
.gt-toast:focus-visible {
  outline: 2px solid var(--color-accent);
  outline-offset: 2px;
}
.gt-toast[data-swiping] {
  transition: none;
}
.gt-toast[data-ending-style] {
  opacity: 0;
  pointer-events: none;
  transition:
    opacity 150ms var(--ease-kokonut),
    scale 150ms var(--ease-kokonut),
    translate 220ms var(--ease-kokonut);
}

.gt-toast__inner {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 46px;
  padding: 10px 12px 10px 14px;
  overflow: hidden;
  border-radius: inherit;
  transition: opacity 180ms ease, filter 160ms var(--ease-kokonut);
}
.gt-toast__inner.is-behind {
  opacity: 0;
  transition-delay: 80ms;
}
.gt-toast[data-ending-style] .gt-toast__inner {
  filter: blur(3px);
}

.gt-toast__ico {
  width: 17px;
  height: 17px;
  flex-shrink: 0;
}
.gt-toast__ico--success { color: var(--color-accent); }
.gt-toast__ico--info { color: #2563eb; }
.gt-toast__ico--warning { color: #d97706; }
.gt-toast__ico--danger { color: var(--color-danger); }
.gt-toast__ico--spin {
  color: var(--color-muted);
  animation: gt-spin 650ms linear infinite;
}
@keyframes gt-spin {
  to { transform: rotate(1turn); }
}

.gt-toast__body {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}
.gt-toast__title {
  font-weight: 500;
  line-height: 1.38;
  overflow-wrap: anywhere;
}
.gt-toast__desc {
  font-size: 12.5px;
  line-height: 1.38;
  color: var(--color-muted);
  overflow-wrap: anywhere;
}

.gt-toast__action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  height: 28px;
  padding: 0 12px;
  border: 0;
  border-radius: 9999px;
  background: var(--color-ink);
  color: #ffffff;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
  transition: background-color 150ms ease, transform 150ms var(--ease-kokonut);
}
.gt-toast__action:hover {
  background: var(--color-ink-hover);
}
.gt-toast__action:active {
  transform: scale(0.97);
}

.gt-toast__close {
  position: absolute;
  top: -6px;
  left: -6px;
  z-index: 2;
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 9999px;
  background: #ffffff;
  color: #52525b;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.1), 0 2px 6px rgba(0, 0, 0, 0.1);
  opacity: 0;
  cursor: pointer;
  transition: opacity 150ms ease, transform 150ms var(--ease-kokonut), color 150ms ease;
}
.gt-toast__close svg {
  width: 10px;
  height: 10px;
  pointer-events: none;
}
.gt-toast:hover .gt-toast__close,
.gt-toast:focus-visible .gt-toast__close,
.gt-toast:has(:focus-visible) .gt-toast__close {
  opacity: 1;
}
.gt-toast__close:hover {
  color: var(--color-ink);
}
.gt-toast__close:active {
  transform: scale(0.92);
}
.gt-toast:not([data-front]) .gt-toast__close {
  visibility: var(--gt-behind, hidden);
}
.gt-toast[data-ending-style] .gt-toast__close {
  visibility: hidden;
}

@media (hover: none) {
  .gt-toast__close {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .gt-toast,
  .gt-head,
  .gt-head__bar,
  .gt-toast__inner {
    transition-property: opacity !important;
    transition-delay: 0s !important;
  }
  .gt-toast {
    animation: none;
  }
  .gt-toast[data-ending-style] .gt-toast__inner {
    filter: none;
  }
  .gt-toast__ico--spin {
    animation: none;
  }
}
</style>
