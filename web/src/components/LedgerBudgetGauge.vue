<script setup lang="ts">
// 月度预算液态水位仪（1:1 复刻 kokonutui/liquid-gauge）：
// 28 列弹簧波面物理 + 气泡模拟；静止即自动休眠停止 rAF（零空闲 CPU）；>= 85% 自动转红预警。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { LedgerOverview } from '../api'

const props = defineProps<{
  budget: LedgerOverview['budget']
}>()

const emit = defineEmits<{
  editBudget: []
}>()

const COLUMNS = 28
const STEP = 1 / 120
const SPREAD = 2600
const RESTORE = 18
const SURFACE_DAMPING = 2.2
const LEVEL_STIFFNESS = 90
const LEVEL_DAMPING = 11
const SLOSH = 4.5
const STIR = 20
const MAX_WAVE = 24
const RIM = 3
const BUBBLES = 8
const BUBBLE_RATE = 0.05
const REST_EPSILON = 0.02

const rootRef = ref<HTMLElement | null>(null)
const liquidRef = ref<HTMLElement | null>(null)
const rimRef = ref<HTMLElement | null>(null)
const bubbleRefs = ref<(HTMLElement | null)[]>([])

const hasBudget = computed(() => props.budget.total_limit_cents > 0)
const clampedPct = computed(() => Math.min(100, Math.max(0, props.budget.pct || 0)))
const isWarn = computed(() => hasBudget.value && clampedPct.value >= 85)
const shownPct = ref(Math.round(clampedPct.value))

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

interface Bubble {
  x: number
  y: number
  r: number
  speed: number
  phase: number
  alive: boolean
}

const sim = {
  heights: new Float64Array(COLUMNS),
  speeds: new Float64Array(COLUMNS),
  level: clampedPct.value,
  levelSpeed: 0,
  target: clampedPct.value,
  width: 0,
  height: 0,
  bubbles: Array.from({ length: BUBBLES }, (): Bubble => ({ x: 0, y: 0, r: 0, speed: 0, phase: 0, alive: false })),
  spawn: 0,
  raf: 0,
  last: 0,
  carry: 0,
  time: 0,
  pointerX: -1,
  visible: true,
  reduceMotion: false,
}

let resizeObs: ResizeObserver | null = null
let interObs: IntersectionObserver | null = null
let motionMq: MediaQueryList | null = null

function surfacePolygon(heights: Float64Array, levelY: number, width: number, height: number, lift: number): string {
  let pts = ''
  for (let i = 0; i < COLUMNS; i++) {
    const x = (i / (COLUMNS - 1)) * width
    const y = clamp(levelY + heights[i]! - lift, -36, height + 36)
    pts += `${x.toFixed(1)}px ${y.toFixed(1)}px,`
  }
  return `polygon(${pts}${width}px ${height + 36}px,0px ${height + 36}px)`
}

function draw() {
  if (!sim.width || !sim.height) return
  const levelY = sim.height * (1 - sim.level / 100)
  if (liquidRef.value) liquidRef.value.style.clipPath = surfacePolygon(sim.heights, levelY, sim.width, sim.height, 0)
  if (rimRef.value) rimRef.value.style.clipPath = surfacePolygon(sim.heights, levelY, sim.width, sim.height, RIM)

  for (let i = 0; i < sim.bubbles.length; i++) {
    const b = sim.bubbles[i]!
    const node = bubbleRefs.value[i]
    if (!node) continue
    if (!b.alive) {
      node.style.opacity = '0'
      continue
    }
    const sway = Math.sin(sim.time * 7 + b.phase) * 2.5
    node.style.opacity = '1'
    node.style.transform = `translate3d(${(b.x + sway - b.r).toFixed(1)}px,${(b.y - b.r).toFixed(1)}px,0) scale(${(b.r / 4).toFixed(3)})`
  }
  shownPct.value = Math.round(clamp(sim.level, 0, 100))
}

function spawnBubbles(dt: number) {
  sim.spawn += Math.max(0, sim.levelSpeed) * BUBBLE_RATE * dt
  while (sim.spawn >= 1) {
    sim.spawn -= 1
    const free = sim.bubbles.find((b) => !b.alive)
    if (!free) {
      sim.spawn = 0
      break
    }
    free.alive = true
    free.x = sim.width * (0.14 + Math.random() * 0.72)
    free.y = sim.height - 6
    free.r = 1.5 + Math.random() * 2.2
    free.speed = 65 + Math.random() * 75
    free.phase = Math.random() * Math.PI * 2
  }
}

function advanceBubbles(dt: number): number {
  const levelY = sim.height * (1 - sim.level / 100)
  let alive = 0
  for (const b of sim.bubbles) {
    if (!b.alive) continue
    b.y -= b.speed * dt
    const col = clamp(Math.round((b.x / Math.max(1, sim.width)) * (COLUMNS - 1)), 0, COLUMNS - 1)
    if (b.y - b.r <= levelY + sim.heights[col]!) {
      b.alive = false
      sim.speeds[col]! += b.r * 5
    } else {
      alive++
    }
  }
  return alive
}

function step(): number {
  const force = (sim.target - sim.level) * LEVEL_STIFFNESS - sim.levelSpeed * LEVEL_DAMPING
  sim.levelSpeed += force * STEP
  sim.level += sim.levelSpeed * STEP

  let energy = Math.abs(sim.target - sim.level) + Math.abs(sim.levelSpeed) * 0.1
  for (let i = 0; i < COLUMNS; i++) {
    const left = sim.heights[i > 0 ? i - 1 : i]!
    const right = sim.heights[i < COLUMNS - 1 ? i + 1 : i]!
    const accel = (left + right - 2 * sim.heights[i]!) * SPREAD - sim.heights[i]! * RESTORE - sim.speeds[i]! * SURFACE_DAMPING
    sim.speeds[i]! += accel * STEP
  }
  for (let i = 0; i < COLUMNS; i++) {
    sim.heights[i] = clamp(sim.heights[i]! + sim.speeds[i]! * STEP, -MAX_WAVE, MAX_WAVE)
    energy = Math.max(energy, Math.abs(sim.heights[i]!), Math.abs(sim.speeds[i]!) * 0.1)
  }
  sim.time += STEP
  return energy
}

function tick(now: number) {
  sim.raf = 0
  const elapsed = sim.last ? Math.min((now - sim.last) / 1000, 0.05) : STEP
  sim.last = now
  sim.carry += elapsed
  let energy = 0
  while (sim.carry >= STEP) {
    energy = Math.max(energy, step())
    sim.carry -= STEP
  }
  spawnBubbles(elapsed)
  const bubbles = advanceBubbles(elapsed)
  draw()
  if ((bubbles > 0 || energy > REST_EPSILON) && sim.visible) {
    sim.raf = requestAnimationFrame(tick)
  } else {
    sim.last = 0
    sim.level = sim.target
    sim.levelSpeed = 0
    sim.heights.fill(0)
    sim.speeds.fill(0)
    draw()
  }
}

function wake() {
  if (!sim.raf && sim.visible && !sim.reduceMotion) {
    sim.raf = requestAnimationFrame(tick)
  }
}

function disturb(clientX: number, amount: number) {
  const rect = rootRef.value?.getBoundingClientRect()
  if (!rect || sim.reduceMotion || !hasBudget.value) return
  const center = ((clientX - rect.left) / Math.max(1, rect.width)) * (COLUMNS - 1)
  for (let i = 0; i < COLUMNS; i++) {
    const falloff = 1 - Math.abs(i - center) / 3
    if (falloff > 0) sim.speeds[i]! += amount * falloff
  }
  wake()
}

function onPointerMove(e: PointerEvent) {
  if (sim.reduceMotion || !hasBudget.value) return
  const rect = rootRef.value?.getBoundingClientRect()
  if (!rect) return
  const dx = sim.pointerX < 0 ? 0 : e.clientX - sim.pointerX
  sim.pointerX = e.clientX
  if (Math.abs(dx) > 1 && e.clientY >= rect.top + rect.height * (1 - sim.level / 100) - 24) {
    disturb(e.clientX, clamp(Math.abs(dx) * STIR * 0.35, 0, 140) * (dx > 0 ? 1 : -1))
    for (let i = 0; i < COLUMNS; i++) {
      sim.speeds[i]! += clamp(dx * SLOSH * 0.15, -60, 60) * ((i / (COLUMNS - 1)) - 0.5) * 2
    }
  }
}

watch(clampedPct, (next) => {
  sim.target = next
  if (sim.reduceMotion) {
    sim.level = next
    draw()
    return
  }
  wake()
})

const onVis = () => {
  sim.visible = !document.hidden
  if (!sim.visible && sim.raf) {
    cancelAnimationFrame(sim.raf)
    sim.raf = 0
    sim.last = 0
  } else if (sim.visible) {
    wake()
  }
}

onMounted(() => {
  motionMq = window.matchMedia('(prefers-reduced-motion: reduce)')
  sim.reduceMotion = motionMq.matches
  const root = rootRef.value
  if (root) {
    resizeObs = new ResizeObserver(([entry]) => {
      if (!entry) return
      sim.width = entry.contentRect.width
      sim.height = entry.contentRect.height
      draw()
    })
    resizeObs.observe(root)
    interObs = new IntersectionObserver(([entry]) => {
      sim.visible = !!entry?.isIntersecting && !document.hidden
      if (!sim.visible && sim.raf) {
        cancelAnimationFrame(sim.raf)
        sim.raf = 0
        sim.last = 0
      } else if (sim.visible && Math.abs(sim.target - sim.level) > 0.1) {
        wake()
      }
    })
    interObs.observe(root)
  }
  document.addEventListener('visibilitychange', onVis)
  sim.level = clampedPct.value
  sim.target = clampedPct.value
  draw()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(morphCleanup())
  resizeObs?.disconnect()
  interObs?.disconnect()
  document.removeEventListener('visibilitychange', onVis)
})

function morphCleanup() {
  const id = sim.raf
  sim.raf = 0
  return id
}

function fmtYuan(cents: number): string {
  const abs = Math.abs(cents) / 100
  const s = abs.toLocaleString('zh-CN', { minimumFractionDigits: abs % 1 === 0 ? 0 : 2, maximumFractionDigits: 2 })
  return cents < 0 ? `-¥${s}` : `¥${s}`
}
</script>

<template>
  <section class="panel bg-card">
    <div class="bg-card__head">
      <div>
        <span class="bg-card__eyebrow">{{ budget.month }} 月度预算</span>
        <strong class="bg-card__title">{{ hasBudget ? (budget.over_budget ? '已超出本月预算' : budget.warn ? '接近预算上限' : '消费节奏可控') : '尚未设置预算' }}</strong>
      </div>
      <button type="button" class="btn btn-sm" @click="emit('editBudget')">{{ hasBudget ? '调整预算' : '设置预算' }}</button>
    </div>

    <div
      ref="rootRef"
      class="gauge"
      :class="{ 'is-warn': isWarn, 'is-empty': !hasBudget }"
      @pointerdown="(e) => disturb(e.clientX, 180)"
      @pointermove="onPointerMove"
      @pointerleave="sim.pointerX = -1"
    >
      <!-- 底层背景文字 -->
      <div class="gauge__layer">
        <span class="gauge__pct">{{ hasBudget ? shownPct : 0 }}<small>%</small></span>
        <span class="gauge__sub">
          <template v-if="hasBudget">已用 {{ fmtYuan(budget.month_spent_cents) }} / {{ fmtYuan(budget.total_limit_cents) }}</template>
          <template v-else>设定月度上限，自动计算每日安全可用额度</template>
        </span>
      </div>

      <!-- 液面与高光反色层 -->
      <div v-if="hasBudget" ref="rimRef" class="gauge__rim" aria-hidden="true" />
      <div v-if="hasBudget" ref="liquidRef" class="gauge__liquid" aria-hidden="true">
        <div class="gauge__layer is-inverted">
          <span class="gauge__pct">{{ shownPct }}<small>%</small></span>
          <span class="gauge__sub">已用 {{ fmtYuan(budget.month_spent_cents) }} / {{ fmtYuan(budget.total_limit_cents) }}</span>
        </div>
        <span v-for="i in BUBBLES" :key="i" :ref="(el) => (bubbleRefs[i - 1] = el as HTMLElement | null)" class="gauge__bubble" />
      </div>

      <!-- 右侧刻度线 -->
      <div class="gauge__ticks" aria-hidden="true">
        <span v-for="t in [20, 40, 50, 60, 80]" :key="t" :class="{ 'is-mid': t === 50 }" :style="{ top: `${100 - t}%` }" />
      </div>
    </div>

    <div v-if="hasBudget" class="bg-card__stats">
      <div class="bg-stat">
        <span>剩余额度</span>
        <strong :class="{ 'is-danger': budget.remaining_cents < 0 }">{{ fmtYuan(budget.remaining_cents) }}</strong>
      </div>
      <div class="bg-stat">
        <span>余下 {{ budget.days_remaining }} 天日均可用</span>
        <strong>{{ fmtYuan(budget.safe_daily_cents) }}</strong>
      </div>
      <div class="bg-stat">
        <span>按当前节奏月末预计</span>
        <strong>{{ fmtYuan(budget.projected_month_cents) }}</strong>
      </div>
    </div>

    <div v-if="budget.category_budgets.length" class="bg-card__cats">
      <p class="bg-card__cats-title">分类预算</p>
      <div v-for="cb in budget.category_budgets" :key="cb.id" class="cb-row">
        <div class="cb-row__head">
          <span>{{ cb.category }}</span>
          <span>{{ fmtYuan(cb.spent_cents) }} / {{ fmtYuan(cb.limit_cents) }}</span>
        </div>
        <div class="cb-row__track">
          <i :class="{ 'is-over': cb.over_budget }" :style="{ width: `${Math.min(100, Math.max(0, cb.pct))}%` }" />
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.bg-card { padding: 20px 22px; display: flex; flex-direction: column; gap: 14px; }
.bg-card__head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.bg-card__eyebrow { display: block; font-size: 12px; color: var(--color-muted); font-variant-numeric: tabular-nums; }
.bg-card__title { display: block; margin-top: 2px; font-size: 15.5px; font-weight: 600; color: var(--color-ink); }

.gauge {
  position: relative; height: 176px; border-radius: 16px; overflow: hidden; cursor: pointer; user-select: none;
  background: var(--ku-tray); box-shadow: inset 0 0 0 1px var(--ku-tray-border);
}
.gauge__layer {
  position: absolute; inset: 0; padding: 18px 20px; display: flex; flex-direction: column; justify-content: flex-start; gap: 6px;
  color: var(--color-ink); pointer-events: none;
}
.gauge__layer.is-inverted { color: #ffffff; }
.gauge__pct { font-size: 46px; font-weight: 600; line-height: 1; letter-spacing: -.03em; font-variant-numeric: tabular-nums; }
.gauge__pct small { margin-left: 2px; font-size: 22px; font-weight: 500; opacity: .65; }
.gauge__sub { font-size: 12.5px; color: inherit; opacity: .76; font-variant-numeric: tabular-nums; max-width: 88%; }
.gauge__rim {
  position: absolute; inset: 0; pointer-events: none;
  background: rgba(91, 122, 74, .42);
}
.gauge__liquid {
  position: absolute; inset: 0; pointer-events: none;
  background: linear-gradient(180deg, #5b7a4a 0%, #3d5630 100%);
}
.gauge.is-warn .gauge__rim { background: rgba(225, 29, 72, .38); }
.gauge.is-warn .gauge__liquid { background: linear-gradient(180deg, #dc2626 0%, #991b1b 100%); }
.gauge__bubble {
  position: absolute; top: 0; left: 0; width: 8px; height: 8px; border-radius: 9999px;
  background: rgba(255, 255, 255, .45); opacity: 0; pointer-events: none;
}
.gauge__ticks { position: absolute; inset: 0 0 0 auto; width: 14px; pointer-events: none; }
.gauge__ticks span { position: absolute; right: 0; width: 6px; height: 1px; background: rgba(0, 0, 0, .2); }
.gauge__ticks span.is-mid { width: 11px; }

.bg-card__stats { display: grid; gap: 8px; padding-top: 4px; }
.bg-stat {
  display: flex; align-items: center; justify-content: space-between; gap: 10px;
  padding: 8px 11px; border-radius: 10px; background: var(--ku-tray); font-size: 12.5px;
}
.bg-stat span { color: var(--color-text-secondary); }
.bg-stat strong { color: var(--color-ink); font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap; }
.bg-stat strong.is-danger { color: var(--color-danger); }

.bg-card__cats { display: grid; gap: 9px; padding-top: 8px; border-top: 1px solid var(--ku-hairline); }
.bg-card__cats-title { margin: 0; font-size: 12px; font-weight: 600; color: var(--color-muted); }
.cb-row { display: grid; gap: 5px; }
.cb-row__head { display: flex; justify-content: space-between; font-size: 12.5px; color: var(--color-text-secondary); font-variant-numeric: tabular-nums; }
.cb-row__track { height: 5px; border-radius: 9999px; background: var(--ku-tray); overflow: hidden; }
.cb-row__track i { display: block; height: 100%; border-radius: 9999px; background: var(--color-accent); transition: width .3s var(--ease-kokonut); }
.cb-row__track i.is-over { background: var(--color-danger); }
</style>
