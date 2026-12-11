<script setup lang="ts">
// 液态玻璃通知堆叠组件（忠实移植自 bilalgursen/liquid-glass glass-toast.tsx，MIT）：
// 新通知到达时页面微微前倾并荡出柔焦波纹；多条通知在右上角自动堆叠，点击展开列表并支持滑动/角标关闭与全清。
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { dismissAllToasts, dismissToast, pauseToasts, resumeToasts, toasts, triggerToastAction, type ToastItem, type ToastSwipeDir } from '../toast'
import type { GlassLayerControl } from '../liquid-glass/mountLayer'

const props = withDefaults(
  defineProps<{
    title?: string
    lessLabel?: string
    clearLabel?: string
    gather?: boolean
    offset?: number
  }>(),
  {
    title: '通知',
    lessLabel: '收起',
    clearLabel: '清空',
    gather: true,
    offset: 16,
  },
)

const GAP = 10
const ROW = 44
const HEAD = ROW + 10
const HAZE = { x: 40, top: 50, bottom: 40, rampX: 143, rampTop: 120, rampBottom: 0, layers: 4, peak: 2 }
const ARRIVE = { wait: 0.5, from: 0.8, mass: 1, stiffness: 256, damping: 19.2, haze: 40 }
const LEAVE = { time: 0.15, blur: 10, scale: 1.03 }
const LEAD = 48
const TINT = 0.6
const BLUR = 10.25

function springEasing({ mass, stiffness, damping }: typeof ARRIVE) {
  const omega = Math.sqrt(Math.max(1, stiffness) / Math.max(0.05, mass))
  const zeta = Math.max(0.05, damping / (2 * Math.sqrt(Math.max(1, stiffness) * Math.max(0.05, mass))))
  const time = Math.min(3, Math.max(0.15, Math.log(500) / (Math.min(zeta, 1) * omega)))
  const at = (t: number) => {
    if (zeta < 1) {
      const wd = omega * Math.sqrt(1 - zeta * zeta)
      return 1 - Math.exp(-zeta * omega * t) * (Math.cos(wd * t) + ((zeta * omega) / wd) * Math.sin(wd * t))
    }
    return 1 - Math.exp(-omega * t) * (1 + omega * t)
  }
  const steps = 24
  const points = Array.from({ length: steps + 1 }, (_, i) => (i === steps ? 1 : Number(at((time * i) / steps).toFixed(3))))
  return { time, easing: `linear(${points.join(',')})` }
}

const arriveSpring = springEasing(ARRIVE)

const regionEl = ref<HTMLElement | null>(null)
const headEl = ref<HTMLElement | null>(null)
const listed = ref(false)
const keptHead = ref(false)
const clearing = ref(false)
const cut = ref({ left: 0, right: 0 })

const heights = reactive<Record<number, number>>({})
const frozenSlot = reactive<Record<number, { index: number; offset: number }>>({})
const arrivingIds = reactive<Record<number, boolean>>({})
const swipeDelta = reactive<Record<number, { x: number; y: number }>>({})
const swipingId = ref<number | null>(null)

const itemEls = new Map<number, HTMLElement>()
const glassControls = new Map<number, GlassLayerControl>()
const itemObservers = new Map<number, ResizeObserver>()
const arriveTimers = new Map<number, number>()
const gatherTimers = new Map<number, number>()

const activeToasts = computed(() => toasts.filter((t) => !t.leaving))
const totalCount = computed(() => toasts.length)
const stayingCount = computed(() => activeToasts.value.length)
const open = computed(() => listed.value && totalCount.value > 1)
const headShown = computed(() => open.value && stayingCount.value > 1)

// 记录处于展示队列中每条通知的纵坐标偏移（只按未离场的活跃通知累加高度）。
const activeMetrics = computed(() => {
  const map = new Map<number, { index: number; offset: number }>()
  let offset = 0
  activeToasts.value.forEach((item, idx) => {
    map.set(item.id, { index: idx, offset })
    offset += (heights[item.id] ?? 54) + GAP
  })
  return { map, totalHeight: Math.max(0, offset - GAP) }
})

const frontHeight = computed(() => {
  const first = activeToasts.value[0] ?? toasts[0]
  return first ? (heights[first.id] ?? 54) : 0
})

const regionHeight = computed(() => {
  if (!totalCount.value) return 0
  if (open.value) {
    return activeMetrics.value.totalHeight + (totalCount.value > 1 ? HEAD : 0)
  }
  return frontHeight.value
})

const hazeLayers = computed(() => {
  const n = HAZE.layers
  const squares = (n * (n + 1) * (2 * n + 1)) / 6
  const most = BLUR * HAZE.peak
  const reach = HAZE.x
  return Array.from({ length: n }, (_, i) => {
    const at = (length: number, step: number, less = 0) => `${((Math.max(0, length) * step) / n - less).toFixed(1)}px`
    const across = `linear-gradient(to right, transparent ${at(HAZE.rampX, i, cut.value.left)}, #000 ${at(HAZE.rampX, i + 1, cut.value.left)}, #000 calc(100% - ${at(HAZE.rampX, i + 1, cut.value.right)}), transparent calc(100% - ${at(HAZE.rampX, i, cut.value.right)}))`
    const down = `linear-gradient(to bottom, transparent ${at(HAZE.rampTop, i)}, #000 ${at(HAZE.rampTop, i + 1)}, #000 calc(100% - ${at(HAZE.rampBottom, i + 1)}), transparent calc(100% - ${at(HAZE.rampBottom, i)}))`
    return {
      blur: `blur(${((most * (i + 1)) / Math.sqrt(squares)).toFixed(2)}px)`,
      mask: `${across}, ${down}`,
      reach,
    }
  })
})

const regionStyle = computed(() => {
  const edge = `${Math.max(0, props.offset)}px`
  return {
    top: `calc(env(safe-area-inset-top, 0px) + ${edge})`,
    right: `calc(env(safe-area-inset-right, 0px) + ${edge})`,
    height: regionHeight.value ? `${regionHeight.value}px` : '0px',
    '--gt-open': open.value ? 1 : 0,
    '--gt-head': open.value && totalCount.value > 1 ? `${HEAD}px` : '0px',
    '--gt-behind': open.value ? 'visible' : 'hidden',
  }
})

// 跟随宿主位移并触发 WebGL2 玻璃按帧重绘（堆叠展开、挤压错位或手势滑动时保持背景实时折射）。
const followHosts = new Set<HTMLElement>()
const lastBoxes = new WeakMap<HTMLElement, string>()
let followRunning = false
let followStill = 0
let releaseDrive: (() => void) | null = null

async function notifyMoved(el: HTMLElement | null) {
  if (!el) return
  followHosts.add(el)
  followStill = 0
  if (followRunning) return
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  if (reduced) return
  const { getGlassEngine } = await import('../liquid-glass/engine')
  const engine = getGlassEngine()
  if (!engine || followRunning) return
  followRunning = true
  releaseDrive = engine.drive((dt) => {
    let moved = false
    for (const host of followHosts) {
      if (!host.isConnected) {
        followHosts.delete(host)
        continue
      }
      const box = host.getBoundingClientRect()
      const at = `${box.left.toFixed(2)}|${box.top.toFixed(2)}|${box.width.toFixed(2)}|${box.height.toFixed(2)}`
      if (at === lastBoxes.get(host)) continue
      lastBoxes.set(host, at)
      host.dispatchEvent(new Event('glass-measure'))
      moved = true
    }
    followStill = moved ? 0 : followStill + dt
    followRunning = followStill < 0.25
    if (!followRunning) releaseDrive = null
    return followRunning
  })
}

function measureCut() {
  const el = headEl.value
  if (!el) return
  const box = el.getBoundingClientRect()
  const left = Math.max(0, Math.ceil(HAZE.x - box.left))
  const right = Math.max(0, Math.ceil(HAZE.x - (document.documentElement.clientWidth - box.right)))
  if (cut.value.left !== left || cut.value.right !== right) {
    cut.value = { left, right }
  }
}

let headKeepTimer = 0
watch(totalCount, (next) => {
  if (next < 2) listed.value = false
  window.clearTimeout(headKeepTimer)
  if (next > 1) {
    keptHead.value = true
    void nextTick(measureCut)
  } else {
    headKeepTimer = window.setTimeout(() => {
      keptHead.value = false
    }, 320)
  }
})

watch(headShown, (shown) => {
  if (!shown) clearing.value = false
  void nextTick(measureCut)
})

function slotFor(item: ToastItem) {
  if (item.leaving && frozenSlot[item.id]) return frozenSlot[item.id]
  return activeMetrics.value.map.get(item.id) ?? frozenSlot[item.id] ?? { index: 0, offset: 0 }
}

function toastStyle(item: ToastItem) {
  const slot = slotFor(item)
  const h = heights[item.id] ?? 54
  const fh = frontHeight.value || h
  const isFront = !item.leaving && slot.index === 0
  const y = open.value ? slot.offset + HEAD : slot.index * 10
  const swipe = swipeDelta[item.id]
  const tx = swipe ? `${swipe.x.toFixed(1)}px` : '0px'
  const ty = swipe ? `${(y + swipe.y).toFixed(1)}px` : `${y}px`
  const scale = item.leaving
    ? (1 - (1 - (open.value ? 1 : 0)) * slot.index * 0.05) * LEAVE.scale
    : 1 - (1 - (open.value ? 1 : 0)) * slot.index * 0.05
  const heightPx = isFront || open.value ? h : fh
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  const waitMs = props.gather && isFront && !reduced ? LEAD + 240 : 0

  return {
    height: `${heightPx}px`,
    zIndex: 100 - slot.index,
    translate: item.leaving && item.swipeDir
      ? item.swipeDir === 'left'
        ? `-110% ${y}px`
        : item.swipeDir === 'right'
          ? `110% ${y}px`
          : `0 ${y - 72}px`
      : `${tx} ${ty}`,
    scale: String(scale),
    '--gt-wait': `${waitMs}ms`,
    '--gt-arrive-time': `${arriveSpring.time.toFixed(3)}s`,
    '--gt-arrive-ease': arriveSpring.easing,
    '--gt-from': String(ARRIVE.from),
  }
}

function setItemRef(item: ToastItem, node: unknown) {
  const prevEl = itemEls.get(item.id)
  const el = node instanceof HTMLElement ? node : null
  if (prevEl === el) return

  if (prevEl) {
    itemObservers.get(item.id)?.disconnect()
    itemObservers.delete(item.id)
    glassControls.get(item.id)?.dispose()
    glassControls.delete(item.id)
    itemEls.delete(item.id)
    window.clearTimeout(arriveTimers.get(item.id))
    window.clearTimeout(gatherTimers.get(item.id))
    arriveTimers.delete(item.id)
    gatherTimers.delete(item.id)
  }

  if (!el) return
  itemEls.set(item.id, el)
  heights[item.id] = el.scrollHeight || el.offsetHeight || 54
  frozenSlot[item.id] = activeMetrics.value.map.get(item.id) ?? { index: 0, offset: 0 }

  if ('ResizeObserver' in window) {
    const inner = el.querySelector<HTMLElement>('.gt-toast__inner')
    const target = inner ?? el
    const ro = new ResizeObserver(() => {
      const nextH = Math.ceil(target.getBoundingClientRect().height)
      if (nextH > 0 && heights[item.id] !== nextH) {
        heights[item.id] = nextH
        void notifyMoved(el)
      }
    })
    ro.observe(target)
    itemObservers.set(item.id, ro)
  }

  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  if (!reduced) {
    arrivingIds[item.id] = true
    const gTimer = window.setTimeout(async () => {
      gatherTimers.delete(item.id)
      const reg = regionEl.value
      if (!props.gather || !reg || !el.isConnected || item.leaving) return
      try {
        const { canGather, gatherPage } = await import('../liquid-glass/glass-gather')
        if (!canGather() || !el.isConnected || item.leaving) return
        const box = reg.getBoundingClientRect()
        const height = heights[item.id] ?? 54
        gatherPage({ x: box.left + box.width / 2, y: box.top + height / 2 }, { skip: (n) => n === reg, haze: ARRIVE.haze })
      } catch {
        // 无 WebGL2 时保持静止即可
      }
    }, LEAD)
    gatherTimers.set(item.id, gTimer)

    const aTimer = window.setTimeout(() => {
      arriveTimers.delete(item.id)
      delete arrivingIds[item.id]
    }, LEAD + 240 + arriveSpring.time * 1000 + 60)
    arriveTimers.set(item.id, aTimer)

    void import('../liquid-glass/mountLayer').then(({ TOAST_OPTICS, mountGlassLayerControl }) => {
      if (!el.isConnected || itemEls.get(item.id) !== el) return
      const ctrl = mountGlassLayerControl(el, {
        material: 'clear',
        tint: TINT,
        blur: BLUR,
        swell: false,
        pull: false,
        optics: TOAST_OPTICS,
      })
      glassControls.set(item.id, ctrl)
      void notifyMoved(el)
    })
  }
}

watch(
  () => activeToasts.value.map((t) => `${t.id}:${t.leaving ? 1 : 0}`).join('|'),
  () => {
    for (const item of activeToasts.value) {
      const m = activeMetrics.value.map.get(item.id)
      if (m) frozenSlot[item.id] = { ...m }
    }
    void nextTick(() => {
      for (const el of itemEls.values()) void notifyMoved(el)
    })
  },
)

watch(open, () => {
  void nextTick(() => {
    for (const el of itemEls.values()) void notifyMoved(el)
  })
})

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
  void notifyMoved(el)
}

function onToastPointerMove(item: ToastItem, e: PointerEvent) {
  if (!dragState || dragState.id !== item.id || dragState.pointerId !== e.pointerId) return
  const dx = e.clientX - dragState.startX
  const dy = Math.min(0, e.clientY - dragState.startY)
  if (!dragState.moved && Math.hypot(dx, dy) < 5) return
  dragState.moved = true
  swipeDelta[item.id] = { x: dx, y: dy * 0.45 }
  const el = itemEls.get(item.id)
  if (el) void notifyMoved(el)
}

function onToastPointerUp(item: ToastItem, e: PointerEvent) {
  if (!dragState || dragState.id !== item.id || dragState.pointerId !== e.pointerId) return
  const d = dragState
  dragState = null
  swipingId.value = null
  const delta = swipeDelta[item.id]
  delete swipeDelta[item.id]
  if (!d.moved || !delta || e.type === 'pointercancel') {
    const el = itemEls.get(item.id)
    if (el) void notifyMoved(el)
    return
  }
  let dir: ToastSwipeDir | null = null
  if (Math.abs(delta.x) >= 72) dir = delta.x > 0 ? 'right' : 'left'
  else if (delta.y <= -40) dir = 'up'
  if (dir) {
    dismissToast(item.id, dir)
  } else {
    const el = itemEls.get(item.id)
    if (el) void notifyMoved(el)
  }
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

function onHeadTransitionRun() {
  headEl.value?.querySelectorAll<HTMLElement>('[data-glass-host]').forEach((el) => void notifyMoved(el))
}

onMounted(() => {
  window.addEventListener('resize', measureCut, { passive: true })
  measureCut()
})

onBeforeUnmount(() => {
  window.clearTimeout(headKeepTimer)
  window.removeEventListener('resize', measureCut)
  releaseDrive?.()
  for (const t of arriveTimers.values()) window.clearTimeout(t)
  for (const t of gatherTimers.values()) window.clearTimeout(t)
  for (const ro of itemObservers.values()) ro.disconnect()
  for (const ctrl of glassControls.values()) ctrl.dispose()
  itemEls.clear()
  itemObservers.clear()
  glassControls.clear()
})
</script>

<template>
  <section
    v-if="totalCount > 0"
    ref="regionEl"
    data-glass-skip=""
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
      ref="headEl"
      class="gt-head"
      :class="{ 'is-shown': headShown }"
      :inert="!headShown"
      @transitionrun="onHeadTransitionRun"
    >
      <span
        class="gt-haze"
        aria-hidden="true"
        :style="{
          top: `${-HAZE.top}px`,
          bottom: `${-HAZE.bottom}px`,
          left: `${cut.left - HAZE.x}px`,
          right: `${cut.right - HAZE.x}px`,
        }"
      >
        <span
          v-for="(layer, idx) in hazeLayers"
          :key="idx"
          class="gt-haze__layer"
          :class="{ 'is-shown': headShown }"
          :style="{
            backdropFilter: layer.blur,
            WebkitBackdropFilter: layer.blur,
            maskImage: layer.mask,
            WebkitMaskImage: layer.mask,
            maskComposite: 'intersect',
            WebkitMaskComposite: 'source-in',
          }"
        />
      </span>

      <div class="gt-head__bar" :class="{ 'is-shown': headShown }">
        <span class="gt-head__title">{{ title }}</span>
        <button
          type="button"
          class="gt-head__pill"
          data-glass="clear"
          :aria-label="lessLabel"
          @click.stop="listed = false"
        >
          <span v-if="!clearing" class="gt-head__pill-word" data-glass-in="">{{ lessLabel }}</span>
          <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" data-glass-in="">
            <path d="M6 15l6-6 6 6" />
          </svg>
        </button>
        <button
          type="button"
          class="gt-head__pill"
          data-glass="clear"
          :aria-label="clearLabel"
          @click.stop="dismissAllToasts()"
          @pointerenter="clearing = true"
          @pointerleave="clearing = false"
          @focus="clearing = true"
          @blur="clearing = false"
        >
          <span v-if="clearing" class="gt-head__pill-word" data-glass-in="">{{ clearLabel }}</span>
          <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" data-glass-in="">
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </div>
    </div>

    <div
      v-for="item in toasts"
      :key="item.id"
      :ref="(el) => setItemRef(item, el)"
      data-glass-host=""
      data-glass-off=""
      data-glass-toast=""
      :data-front="!item.leaving && slotFor(item).index === 0 ? '' : undefined"
      :data-arriving="arrivingIds[item.id] ? '' : undefined"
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
      <span class="gt-toast__shadow" aria-hidden="true" />
      <div class="gt-toast__inner" :class="{ 'is-behind': !open && (item.leaving || slotFor(item).index > 0) }">
        <svg v-if="item.tone === 'success'" class="gt-toast__ico gt-toast__ico--success" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="12" cy="12" r="9" opacity="0.35" />
          <path data-glass-draw="" d="M8 12.5l2.75 2.75L16 9.5" />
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
        <svg v-else-if="item.tone === 'loading'" class="gt-toast__ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" data-glass-spin="" aria-hidden="true">
          <circle cx="12" cy="12" r="9" opacity="0.2" />
          <path d="M21 12a9 9 0 0 0-9-9" />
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
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.75" stroke-linecap="round" aria-hidden="true">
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
  width: min(360px, calc(100vw - 32px));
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
  height: 44px;
  pointer-events: none;
  translate: 0 8px;
  transition: translate 300ms ease-out;
}
.gt-head.is-shown {
  pointer-events: auto;
  translate: 0 0;
}

.gt-haze {
  position: absolute;
  pointer-events: none;
}
.gt-haze__layer {
  position: absolute;
  inset: 0;
  opacity: 0;
  transition: opacity 300ms ease-out;
}
.gt-haze__layer.is-shown {
  opacity: 1;
}

.gt-head__bar {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 100%;
  padding: 0 6px 0 16px;
  color: var(--color-ink);
  opacity: 0;
  transition: opacity 300ms ease-out;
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
  font-size: 15px;
  font-weight: 600;
  letter-spacing: -0.01em;
}
.gt-head__pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 30px;
  padding: 0 12px;
  border: 1px solid rgba(20, 20, 19, 0.1);
  border-radius: 9999px;
  background: rgba(255, 255, 255, 0.88);
  color: var(--color-ink);
  font-size: 12.5px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition: padding 240ms cubic-bezier(0.22, 1, 0.36, 1), background-color 160ms ease;
}
.gt-head__pill svg {
  width: 12px;
  height: 12px;
  pointer-events: none;
}
.gt-head__pill-word {
  display: inline-flex;
  align-items: center;
}

@keyframes gt-pop-in {
  from {
    opacity: 0;
    scale: var(--gt-from, 0.8);
  }
}

.gt-toast {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  transform-origin: center bottom;
  border-radius: 22px;
  border: 1px solid rgba(20, 20, 19, 0.08);
  background: rgba(255, 255, 255, 0.78);
  -webkit-backdrop-filter: blur(10.25px) saturate(1.5);
  backdrop-filter: blur(10.25px) saturate(1.5);
  color: var(--color-ink);
  font-size: 14px;
  outline: none;
  user-select: none;
  touch-action: pan-y;
  transition:
    translate 450ms cubic-bezier(0.22, 1, 0.36, 1),
    scale 450ms cubic-bezier(0.22, 1, 0.36, 1),
    height 450ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 250ms ease-out;
}
.gt-toast:focus-visible {
  outline: 2px solid var(--color-accent);
  outline-offset: 2px;
}
.gt-toast[data-arriving] {
  animation: gt-pop-in var(--gt-arrive-time, 0.56s) var(--gt-arrive-ease, cubic-bezier(0.22, 1, 0.36, 1)) var(--gt-wait, 0ms) both;
}
.gt-toast[data-swiping] {
  transition: none;
}
.gt-toast[data-ending-style] {
  opacity: 0;
  pointer-events: none;
  transition:
    opacity 150ms ease-out,
    scale 150ms ease-out,
    translate 280ms cubic-bezier(0.32, 0.72, 0, 1);
}

.gt-toast__shadow {
  position: absolute;
  inset: 0;
  z-index: -2;
  border-radius: inherit;
  pointer-events: none;
  box-shadow: 0 10px 30px rgba(20, 20, 19, 0.1);
}

.gt-toast__inner {
  display: flex;
  align-items: center;
  gap: 11px;
  min-height: 46px;
  padding: 11px 12px 11px 15px;
  overflow: hidden;
  border-radius: inherit;
  transition: opacity 200ms ease, filter 150ms cubic-bezier(0.2, 0.55, 0.8, 0.93);
}
.gt-toast__inner.is-behind {
  opacity: 0;
  transition-delay: 120ms;
}
.gt-toast[data-ending-style] .gt-toast__inner {
  filter: blur(10px);
}

.gt-toast__ico {
  width: 20px;
  height: 20px;
  flex-shrink: 0;
}
.gt-toast__ico--success { color: #3f6d2c; }
.gt-toast__ico--info { color: #2b6cb0; }
.gt-toast__ico--warning { color: #a16207; }
.gt-toast__ico--danger { color: #b53333; }

.gt-toast__body {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}
.gt-toast__title {
  font-weight: 600;
  line-height: 1.38;
  overflow-wrap: anywhere;
}
.gt-toast__desc {
  font-size: 13px;
  line-height: 1.38;
  opacity: 0.72;
  overflow-wrap: anywhere;
}

.gt-toast__action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  height: 30px;
  padding: 0 13px;
  border: 0;
  border-radius: 9999px;
  background: rgba(20, 20, 19, 0.08);
  color: var(--color-ink);
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition: background-color 150ms ease, scale 150ms ease;
}
.gt-toast__action:hover {
  background: rgba(20, 20, 19, 0.14);
}
.gt-toast__action:active {
  scale: 0.97;
}

.gt-toast__close {
  position: absolute;
  top: -6px;
  left: -6px;
  z-index: 2;
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 0;
  border-radius: 9999px;
  background: #ffffff;
  color: #525250;
  box-shadow: 0 0 0 0.5px rgba(20, 20, 19, 0.12), 0 2px 6px rgba(20, 20, 19, 0.12);
  opacity: 0;
  cursor: pointer;
  transition: opacity 150ms ease, scale 150ms ease, color 150ms ease;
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
  color: #141413;
}
.gt-toast__close:active {
  scale: 0.92;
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
  .gt-haze__layer,
  .gt-head__bar,
  .gt-toast__inner {
    transition-property: opacity !important;
    transition-delay: 0s !important;
  }
  .gt-toast[data-arriving] {
    animation: glass-fade 150ms ease-out both;
  }
  .gt-toast[data-ending-style] .gt-toast__inner {
    filter: none;
  }
}
</style>
