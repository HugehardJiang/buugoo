<script setup lang="ts">
// 趋势与区间分析卡片（1:1 复刻 kokonutui/metric-card）：
// Catmull-Rom 平滑曲线 + 420ms rAF 形态插值 + 指针拖拽框选 + 键盘浏览 + 分类聚焦。
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import type { LedgerOverview } from '../api'
import RollingNumber from './RollingNumber.vue'

type MetricKind = 'expense' | 'income' | 'balance'

const props = withDefaults(
  defineProps<{
    label?: string
    daily: LedgerOverview['daily']
    segmentNames: string[]
    events: LedgerOverview['events']
    mode: 'prorated' | 'recorded'
    metric?: MetricKind
  }>(),
  {
    label: '收支趋势',
    metric: 'expense',
  },
)

const emit = defineEmits<{
  'update:mode': [mode: 'prorated' | 'recorded']
  'update:metric': [metric: MetricKind]
  selectDate: [date: string | null]
}>()

const W = 420
const H = 132
const PAD_Y = 12
const SAMPLES = 90
const MORPH_MS = 420
const SNAP_PX = 7

const SWATCH_COLORS = ['#18181b', '#5b7a4a', '#94a3b8', '#d4d4d8']

const clipId = `${useId().replace(/[^a-zA-Z0-9_-]/g, '')}-lit`
const focus = ref<number | null>(null)
const cursor = ref<number | null>(null)
const range = ref<{ a: number; b: number } | null>(null)
const dragAnchor = ref<number | null>(null)

const chartRef = ref<HTMLElement | null>(null)
const currentRef = ref<SVGPathElement | null>(null)
const currentDimRef = ref<SVGPathElement | null>(null)
const areaRef = ref<SVGPathElement | null>(null)
const previousRef = ref<SVGPathElement | null>(null)

interface Shape {
  current: number[]
  previous: number[]
}

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))
const sumArr = (vals: number[]) => vals.reduce((s, v) => s + v, 0)
const easeInOut = (t: number) => (t < 0.5 ? 4 * t * t * t : 1 - (-2 * t + 2) ** 3 / 2)
const yOf = (height: number) => PAD_Y + (1 - height) * (H - PAD_Y * 2)

function resample(values: number[], count: number): number[] {
  if (!values.length) return new Array<number>(count).fill(0)
  if (values.length === 1) return new Array<number>(count).fill(values[0]!)
  const out = new Array<number>(count)
  for (let i = 0; i < count; i++) {
    const at = (i / (count - 1)) * (values.length - 1)
    const lo = Math.floor(at)
    const hi = Math.min(values.length - 1, lo + 1)
    out[i] = values[lo]! + (values[hi]! - values[lo]!) * (at - lo)
  }
  return out
}

function toPath(heights: number[]): string {
  if (!heights.length) return ''
  if (heights.length === 1) {
    const y = yOf(heights[0]!).toFixed(2)
    return `M0 ${y}L${W} ${y}`
  }
  const pts = heights.map((h, i) => [(i / Math.max(1, heights.length - 1)) * W, yOf(h)] as const)
  let d = `M${pts[0]![0].toFixed(2)} ${pts[0]![1].toFixed(2)}`
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] ?? pts[i]!
    const p1 = pts[i]!
    const p2 = pts[i + 1]!
    const p3 = pts[i + 2] ?? p2
    const c1x = p1[0] + (p2[0] - p0[0]) / 6
    const c1y = p1[1] + (p2[1] - p0[1]) / 6
    const c2x = p2[0] - (p3[0] - p1[0]) / 6
    const c2y = p2[1] - (p3[1] - p1[1]) / 6
    d += `C${c1x.toFixed(2)} ${c1y.toFixed(2)} ${c2x.toFixed(2)} ${c2y.toFixed(2)} ${p2[0].toFixed(2)} ${p2[1].toFixed(2)}`
  }
  return d
}

const toArea = (line: string) => (line ? `${line}L${W} ${H}L0 ${H}Z` : '')

// 当切到非支出视角或周期变化时自动复位聚焦与框选。
watch(
  () => [props.metric, props.daily.length],
  () => {
    if (props.metric !== 'expense') focus.value = null
    cursor.value = null
    range.value = null
    dragAnchor.value = null
  },
)

const info = computed(() => {
  const days = props.daily
  const pickNow = (d: LedgerOverview['daily'][number]) => {
    if (props.metric === 'income') return d.income_cents / 100
    if (props.metric === 'balance') return d.balance_cents / 100
    if (focus.value !== null) return (d.segments[focus.value] ?? 0) / 100
    return d.expense_cents / 100
  }
  const pickPrev = (d: LedgerOverview['daily'][number]) => {
    if (props.metric === 'income') return d.prev_income_cents / 100
    if (props.metric === 'balance') return d.prev_balance_cents / 100
    return d.prev_expense_cents / 100
  }
  const now = days.map(pickNow)
  const before = focus.value !== null && props.metric === 'expense' ? now.map(() => 0) : days.map(pickPrev)
  const all = [...now, ...before, 0]
  let lo = Math.min(...all)
  let hi = Math.max(...all)
  if (lo >= 0) lo = 0
  if (hi <= lo) hi = lo + 1
  const hiPad = hi * 1.06
  const norm = (v: number) => clamp((v - lo) / (hiPad - lo || 1), 0, 1)
  return {
    days,
    now,
    before,
    shape: {
      current: resample(now.map(norm), SAMPLES),
      previous: resample(before.map(norm), SAMPLES),
    } as Shape,
    paths: {
      current: toPath(now.map(norm)),
      previous: toPath(before.map(norm)),
    },
    norm,
  }
})

let shown: Shape = {
  current: new Array<number>(SAMPLES).fill(0),
  previous: new Array<number>(SAMPLES).fill(0),
}
let morphRaf = 0

function paintPaths(cur: string, prev: string) {
  currentRef.value?.setAttribute('d', cur)
  currentDimRef.value?.setAttribute('d', cur)
  areaRef.value?.setAttribute('d', toArea(cur))
  previousRef.value?.setAttribute('d', prev)
}

function runMorph(to: Shape, targetPaths: { current: string; previous: string }) {
  cancelAnimationFrame(morphRaf)
  const reduced = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  if (reduced || !shown.current.length) {
    shown = { current: [...to.current], previous: [...to.previous] }
    paintPaths(targetPaths.current, targetPaths.previous)
    return
  }
  const from = { current: [...shown.current], previous: [...shown.previous] }
  const start = performance.now()
  const frame = (now: number) => {
    const t = easeInOut(Math.min(1, (now - start) / MORPH_MS))
    const curMix = from.current.map((v, i) => v + ((to.current[i] ?? 0) - v) * t)
    const prevMix = from.previous.map((v, i) => v + ((to.previous[i] ?? 0) - v) * t)
    shown = { current: curMix, previous: prevMix }
    if (t < 1) {
      paintPaths(toPath(curMix), toPath(prevMix))
      morphRaf = requestAnimationFrame(frame)
    } else {
      shown = { current: [...to.current], previous: [...to.previous] }
      paintPaths(targetPaths.current, targetPaths.previous)
    }
  }
  morphRaf = requestAnimationFrame(frame)
}

watch(
  () => info.value,
  (next) => {
    runMorph(next.shape, next.paths)
  },
  { flush: 'post' },
)
onMounted(() => {
  runMorph(info.value.shape, info.value.paths)
})
onBeforeUnmount(() => cancelAnimationFrame(morphRaf))

const last = computed(() => Math.max(0, info.value.days.length - 1))

const spanInfo = computed(() => {
  if (range.value && range.value.a !== range.value.b) {
    return {
      span: { lo: Math.min(range.value.a, range.value.b), hi: Math.max(range.value.a, range.value.b) },
      ranged: true,
    }
  }
  if (cursor.value !== null && cursor.value <= last.value) {
    return { span: { lo: cursor.value, hi: cursor.value }, ranged: false }
  }
  return { span: null as { lo: number; hi: number } | null, ranged: false }
})

const reading = computed(() => {
  const { span, ranged } = spanInfo.value
  const days = info.value.days
  const day = span && !ranged ? days[span.lo] : undefined
  const sliceSum = (arr: number[]) => (span ? sumArr(arr.slice(span.lo, span.hi + 1)) : sumArr(arr))
  const value = sliceSum(info.value.now)
  const compare = sliceSum(info.value.before)
  const delta = compare > 0 ? (value - compare) / compare : 0
  const ev = day ? props.events.find((e) => e.date === day.date) : undefined
  let caption = `共 ${days.length} 天对比上一周期`
  if (ranged && span) {
    const n = span.hi - span.lo + 1
    const a = days[span.lo]?.date.slice(5) ?? ''
    const b = days[span.hi]?.date.slice(5) ?? ''
    caption = `${a} 至 ${b}（${n} 天对比同期）`
  } else if (day) {
    const extra = day.has_summary && props.mode === 'prorated' && day.prorated_expense_cents > 0 ? ' · 含多日汇总按天均摊' : ''
    caption = `${day.date}${extra}`
  }
  return { day, value, compare, delta, ev, caption }
})

const parts = computed(() => {
  const count = props.segmentNames.length
  const out = new Array<number>(count).fill(0)
  const sp = spanInfo.value.span
  const list = sp ? info.value.days.slice(sp.lo, sp.hi + 1) : info.value.days
  for (const d of list) {
    for (let i = 0; i < count; i++) {
      out[i]! += Math.max(0, (d.segments[i] ?? 0) / 100)
    }
  }
  return out
})
const partsTotal = computed(() => sumArr(parts.value))

const pinned = computed(() =>
  props.events
    .map((e) => ({ ...e, at: info.value.days.findIndex((d) => d.date === e.date) }))
    .filter((e) => e.at >= 0),
)

const xOf = (i: number) => (last.value ? (i / last.value) * W : W)
const pctOf = (i: number) => (xOf(i) / W) * 100
const litFrom = computed(() => (spanInfo.value.ranged && spanInfo.value.span ? xOf(spanInfo.value.span.lo) : 0))
const litTo = computed(() => (spanInfo.value.span ? xOf(spanInfo.value.span.hi) : W))
const endY = computed(() => (info.value.now.length ? yOf(info.value.norm(info.value.now[last.value]!)) : yOf(0)))

function indexAt(clientX: number): number {
  const rect = chartRef.value?.getBoundingClientRect()
  if (!rect || !rect.width) return 0
  const t = clamp((clientX - rect.left) / rect.width, 0, 1)
  const near = pinned.value.find((e) => Math.abs((e.at / (last.value || 1) - t) * rect.width) < SNAP_PX)
  return near ? near.at : Math.round(t * last.value)
}

function onPointerDown(e: PointerEvent) {
  if (e.pointerType === 'mouse' && e.button !== 0) return
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  const at = indexAt(e.clientX)
  dragAnchor.value = at
  range.value = null
  cursor.value = at
}

function onPointerMove(e: PointerEvent) {
  const at = indexAt(e.clientX)
  if (dragAnchor.value !== null) {
    const anchor = dragAnchor.value
    if (range.value || at !== anchor) range.value = { a: anchor, b: at }
    cursor.value = at
  } else if (e.pointerType === 'mouse' && !range.value) {
    cursor.value = at
  }
}

function release(e: PointerEvent) {
  if (dragAnchor.value !== null && !range.value && info.value.days[dragAnchor.value]) {
    emit('selectDate', info.value.days[dragAnchor.value]!.date)
  }
  dragAnchor.value = null
  if (e.pointerType !== 'mouse') cursor.value = null
}

function clearRead() {
  range.value = null
  cursor.value = null
  emit('selectDate', null)
}

function onKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    clearRead()
    return
  }
  const moves: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, Home: -last.value, End: last.value }
  const move = moves[e.key]
  if (move === undefined) return
  e.preventDefault()
  const from = range.value ? range.value.b : (cursor.value ?? last.value)
  const to = clamp(from + move, 0, last.value)
  if (e.shiftKey) {
    range.value = { a: range.value ? range.value.a : from, b: to }
  } else {
    range.value = null
  }
  cursor.value = to
}

function fmtYuan(val: number): string {
  return `¥${val.toLocaleString('zh-CN', { minimumFractionDigits: val % 1 === 0 ? 0 : 2, maximumFractionDigits: 2 })}`
}

const currencyFmt = { style: 'currency', currency: 'CNY', maximumFractionDigits: 2 } as const
</script>

<template>
  <section class="panel mc">
    <div class="mc__top">
      <div class="mc__title-wrap">
        <span class="mc__label">
          {{ label }}
          <strong v-if="focus !== null && segmentNames[focus]" class="mc__focus">· {{ segmentNames[focus] }}</strong>
        </span>
        <div class="mc__switches">
          <div class="type-switch mc__seg" role="group" aria-label="收支视角">
            <button type="button" :class="{ 'is-on': metric === 'expense' }" @click="emit('update:metric', 'expense')">支出</button>
            <button type="button" :class="{ 'is-on': metric === 'income' }" @click="emit('update:metric', 'income')">收入</button>
            <button type="button" :class="{ 'is-on': metric === 'balance' }" @click="emit('update:metric', 'balance')">结余</button>
          </div>
          <div class="type-switch mc__seg" role="group" aria-label="多日汇总口径" title="多日汇总默认按天均摊，也可切到仅记在结束日">
            <button type="button" :class="{ 'is-on': mode === 'prorated' }" @click="emit('update:mode', 'prorated')">按天均摊</button>
            <button type="button" :class="{ 'is-on': mode === 'recorded' }" @click="emit('update:mode', 'recorded')">按记录日</button>
          </div>
        </div>
      </div>

      <div class="mc__headline">
        <span class="mc__value">
          <RollingNumber :value="reading.value" :format="currencyFmt" />
        </span>
        <div class="mc__meta">
          <span
            v-if="reading.compare > 0"
            class="mc__delta"
            :class="metric === 'expense' ? (reading.delta <= 0 ? 'is-good' : 'is-bad') : (reading.delta >= 0 ? 'is-good' : 'is-bad')"
          >
            {{ reading.delta >= 0 ? '▲' : '▼' }} {{ Math.abs(reading.delta * 100).toFixed(1) }}%
          </span>
          <span class="mc__caption" aria-live="polite">
            {{ reading.caption }}
            <span v-if="reading.ev" class="mc__ev">· {{ reading.ev.label }}</span>
          </span>
          <button v-if="spanInfo.ranged" type="button" class="btn btn-sm btn-ghost mc__clear" @click="clearRead">清除选区</button>
        </div>
      </div>
    </div>

    <div
      ref="chartRef"
      class="mc__chart"
      role="slider"
      tabindex="0"
      aria-label="趋势折线图，悬停查看每天数据，按住拖拽可框选任意日期区间"
      :aria-valuemin="1"
      :aria-valuemax="info.days.length"
      :aria-valuenow="spanInfo.span ? spanInfo.span.hi + 1 : info.days.length"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="release"
      @pointercancel="release"
      @lostpointercapture="release"
      @pointerleave="() => { if (dragAnchor === null && !range) cursor = null }"
      @keydown="onKeyDown"
      @blur="cursor = null"
    >
      <svg :viewBox="`0 0 ${W} ${H}`" preserveAspectRatio="none" class="mc__svg" aria-hidden="true">
        <defs>
          <clipPath :id="clipId">
            <rect :x="litFrom" :y="-10" :width="Math.max(0, litTo - litFrom)" :height="H + 20" />
          </clipPath>
        </defs>
        <line x1="0" :x2="W" :y1="H - 0.5" :y2="H - 0.5" class="mc__baseline" vector-effect="non-scaling-stroke" />
        <path ref="previousRef" class="mc__prev" stroke-dasharray="3 4" stroke-width="1.25" vector-effect="non-scaling-stroke" />
        <path ref="areaRef" class="mc__area" :clip-path="`url(#${clipId})`" />
        <path ref="currentDimRef" class="mc__line-dim" stroke-linecap="round" stroke-width="2" vector-effect="non-scaling-stroke" />
        <path ref="currentRef" class="mc__line" :clip-path="`url(#${clipId})`" stroke-linecap="round" stroke-width="2" vector-effect="non-scaling-stroke" />
      </svg>

      <div v-for="e in pinned" :key="e.date" class="mc__pin" :style="{ left: `${pctOf(e.at)}%` }" aria-hidden="true">
        <span class="mc__pin-line" />
        <span class="mc__pin-dot" />
      </div>

      <template v-if="spanInfo.ranged && spanInfo.span">
        <div class="mc__guide" :style="{ left: `${pctOf(spanInfo.span.lo)}%` }" aria-hidden="true" />
        <div class="mc__guide" :style="{ left: `${pctOf(spanInfo.span.hi)}%` }" aria-hidden="true" />
      </template>

      <template v-if="reading.day && spanInfo.span">
        <div class="mc__guide" :style="{ left: `${pctOf(spanInfo.span.lo)}%` }" aria-hidden="true" />
        <div
          v-if="reading.compare > 0"
          class="mc__dot-prev"
          :style="{ left: `${pctOf(spanInfo.span.lo)}%`, top: `${(yOf(info.norm(info.before[spanInfo.span.lo] ?? 0)) / H) * 100}%` }"
          aria-hidden="true"
        />
        <div
          class="mc__dot-cur"
          :style="{ left: `${pctOf(spanInfo.span.lo)}%`, top: `${(yOf(info.norm(info.now[spanInfo.span.lo] ?? 0)) / H) * 100}%` }"
          aria-hidden="true"
        />
      </template>

      <div class="mc__dot-end" :class="{ 'is-hidden': !!spanInfo.span }" :style="{ top: `${(endY / H) * 100}%` }" aria-hidden="true" />
    </div>

    <div class="mc__axis">
      <span>{{ info.days[0]?.date ?? '' }}</span>
      <span class="mc__axis-mid"><i /> 上一周期参考线（可拖拽框选区间）</span>
      <span>{{ info.days[last]?.date ?? '' }}</span>
    </div>

    <div v-if="metric === 'expense' && segmentNames.length" class="mc__breakdown">
      <div class="mc__bar" aria-hidden="true">
        <span
          v-for="(name, i) in segmentNames"
          :key="name"
          class="mc__bar-seg"
          :class="{ 'is-dim': focus !== null && focus !== i }"
          :style="{ flexGrow: parts[i] || 0.001, background: SWATCH_COLORS[focus === i ? 0 : i % SWATCH_COLORS.length] }"
        />
      </div>
      <ul class="mc__seg-list">
        <li v-for="(name, i) in segmentNames" :key="name">
          <button
            type="button"
            class="mc__seg-btn"
            :class="{ 'is-active': focus === i, 'is-dim': focus !== null && focus !== i }"
            @click="focus = focus === i ? null : i"
          >
            <i class="mc__swatch" :style="{ background: SWATCH_COLORS[focus === i ? 0 : i % SWATCH_COLORS.length] }" />
            <span class="mc__seg-name">{{ name }}</span>
            <span class="mc__seg-val">{{ fmtYuan(parts[i] ?? 0) }}</span>
            <span class="mc__seg-pct">{{ partsTotal > 0 ? Math.round(((parts[i] ?? 0) / partsTotal) * 100) : 0 }}%</span>
          </button>
        </li>
      </ul>
    </div>
  </section>
</template>

<style scoped>
.mc { padding: 20px 22px; display: flex; flex-direction: column; gap: 14px; user-select: none; }
.mc__top { display: flex; flex-direction: column; gap: 10px; }
.mc__title-wrap { display: flex; align-items: center; justify-content: space-between; gap: 10px 14px; flex-wrap: wrap; }
.mc__label { font-size: 13.5px; color: var(--color-muted); font-weight: 500; }
.mc__focus { color: var(--color-ink); font-weight: 600; }
.mc__switches { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.mc__seg :deep(button), .mc__seg button { min-height: 26px; padding: 0 11px; font-size: 12px; white-space: nowrap; }

.mc__headline { display: flex; flex-direction: column; gap: 4px; }
.mc__value { font-size: 32px; font-weight: 600; letter-spacing: -.03em; line-height: 1.1; color: var(--color-ink); }
.mc__meta { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; min-height: 22px; font-size: 12.5px; }
.mc__delta { font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap; }
.mc__delta.is-good { color: #16a34a; }
.mc__delta.is-bad { color: #e11d48; }
.mc__caption { color: var(--color-muted); font-variant-numeric: tabular-nums; }
.mc__ev { color: #d97706; font-weight: 500; }
.mc__clear { margin-left: auto; min-height: 24px; padding: 0 10px; font-size: 12px; }

.mc__chart {
  position: relative; height: 132px; cursor: crosshair; touch-action: pan-y; border-radius: 10px; outline: none;
}
.mc__chart:focus-visible { box-shadow: 0 0 0 2px var(--color-ink); }
.mc__svg { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
.mc__baseline { stroke: rgba(0, 0, 0, .08); }
.mc__prev { fill: none; stroke: rgba(0, 0, 0, .2); }
.mc__area { fill: rgba(24, 24, 27, .055); }
.mc__line-dim { fill: none; stroke: rgba(24, 24, 27, .22); }
.mc__line { fill: none; stroke: var(--color-ink); }

.mc__pin { position: absolute; top: 0; bottom: 0; width: 1px; pointer-events: none; transform: translateX(-50%); }
.mc__pin-line { position: absolute; inset: 0 auto 0 0; border-left: 1px dashed rgba(217, 119, 6, .4); }
.mc__pin-dot {
  position: absolute; bottom: 0; left: 50%; width: 6px; height: 6px; border-radius: 9999px;
  background: #d97706; box-shadow: 0 0 0 2px #fff; transform: translate(-50%, 50%);
}
.mc__guide { position: absolute; top: 0; bottom: 0; width: 1px; background: rgba(0, 0, 0, .14); pointer-events: none; }
.mc__dot-prev {
  position: absolute; width: 8px; height: 8px; border-radius: 9999px; background: #fff;
  border: 1.5px solid rgba(0, 0, 0, .3); transform: translate(-50%, -50%); pointer-events: none;
}
.mc__dot-cur {
  position: absolute; width: 10px; height: 10px; border-radius: 9999px; background: var(--color-ink);
  box-shadow: 0 0 0 4px #fff; transform: translate(-50%, -50%); pointer-events: none;
}
.mc__dot-end {
  position: absolute; right: 0; width: 8px; height: 8px; border-radius: 9999px; background: var(--color-ink);
  box-shadow: 0 0 0 3px #fff; transform: translate(50%, -50%); pointer-events: none;
  transition: top .38s var(--ease-kokonut), opacity .18s ease;
}
.mc__dot-end.is-hidden { opacity: 0; }

.mc__axis { display: flex; justify-content: space-between; align-items: center; gap: 8px; font-size: 11.5px; color: var(--color-tertiary); font-variant-numeric: tabular-nums; }
.mc__axis-mid { display: inline-flex; align-items: center; gap: 5px; }
.mc__axis-mid i { width: 12px; height: 1px; border-top: 1.5px dashed rgba(0, 0, 0, .26); display: inline-block; }

.mc__breakdown { padding-top: 12px; border-top: 1px solid var(--ku-hairline); }
.mc__bar { display: flex; height: 6px; gap: 2px; border-radius: 9999px; overflow: hidden; }
.mc__bar-seg { min-width: 2px; border-radius: 9999px; transition: flex-grow .3s var(--ease-kokonut), opacity .2s ease; }
.mc__bar-seg.is-dim { opacity: .25; }
.mc__seg-list { list-style: none; margin: 10px -6px 0; padding: 0; display: grid; gap: 2px; }
.mc__seg-btn {
  display: flex; align-items: center; gap: 8px; width: 100%; padding: 6px 8px; border-radius: 9px;
  font-size: 13px; text-align: left; transition: background-color .15s ease, opacity .18s ease;
}
.mc__seg-btn:hover { background: var(--ku-row-hover); }
.mc__seg-btn.is-active { background: var(--ku-row-active); font-weight: 500; }
.mc__seg-btn.is-dim { opacity: .48; }
.mc__swatch { width: 8px; height: 8px; border-radius: 9999px; flex-shrink: 0; }
.mc__seg-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--color-text-secondary); }
.mc__seg-val { font-weight: 600; font-variant-numeric: tabular-nums; color: var(--color-ink); }
.mc__seg-pct { width: 34px; text-align: right; font-variant-numeric: tabular-nums; color: var(--color-tertiary); font-size: 12px; }

@media (max-width: 640px) {
  .mc { padding: 16px; }
  .mc__value { font-size: 26px; }
  .mc__axis-mid { display: none; }
}
@media (prefers-reduced-motion: reduce) {
  .mc__dot-end, .mc__bar-seg { transition: none; }
}
</style>
