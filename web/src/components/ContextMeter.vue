<script setup lang="ts">
// 对话顶部上下文用量指示器（1:1 复刻 kokonutui/ai-context-meter）：
// 16px SVG 圆环 + 数值平滑缓动 + 4x4 Bayer 有序抖动分段进度条 + 锚定浮层明细与立即压缩。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api, ApiError, type ContextStatus } from '../api'
import { toast } from '../toast'
import Collapse from './Collapse.vue'

const props = defineProps<{ conversationId: number | null; busy?: boolean; grouped?: boolean }>()
const emit = defineEmits<{ status: [s: ContextStatus | null] }>()

interface ContextSegment {
  id: string
  label: string
  tokens: number
  color: string
}

// 4x4 Bayer 有序抖动矩阵：空闲区与超阈值预警区用 1-bit 像素遮罩绘制，呈现细腻像素纹理。
const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5]

function pixelMask(columns: number, rows: number, density: number, cell: number) {
  let rects = ''
  const on = Math.round(density * 16)
  for (let y = 0; y < rows; y++) {
    for (let x = 0; x < columns; x++) {
      if (BAYER[(y % 4) * 4 + (x % 4)] < on) {
        rects += `<rect x='${x}' y='${y}' width='1' height='1'/>`
      }
    }
  }
  const svg = `<svg xmlns='http://www.w3.org/2000/svg' width='${columns}' height='${rows}' shape-rendering='crispEdges'>${rects}</svg>`
  const image = `url("data:image/svg+xml,${encodeURIComponent(svg)}")`
  const size = `${columns * cell}px ${rows * cell}px`
  return {
    maskImage: image,
    WebkitMaskImage: image,
    maskSize: size,
    WebkitMaskSize: size,
    maskPosition: 'left bottom',
    WebkitMaskPosition: 'left bottom',
  }
}

const FREE_DITHER = pixelMask(4, 4, 0.25, 2)
const LIMIT_DITHER = pixelMask(4, 4, 0.25, 2)
const FREE_SWATCH = pixelMask(4, 4, 0.5, 1)

const st = ref<ContextStatus | null>(null)
const open = ref(false)
const compacting = ref(false)
const showSummary = ref(false)
const hoveredSeg = ref<string | null>(null)
const rootRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)

// cubic ease-out 数值平滑插值，让圆环与数字同步流动而不互相拖尾。
function useTweened(source: () => number, duration = 450) {
  const current = ref(source())
  let raf = 0
  let curVal = current.value
  watch(
    source,
    (target) => {
      cancelAnimationFrame(raf)
      const reduced = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
      if (reduced) {
        curVal = target
        current.value = target
        return
      }
      const from = curVal
      const start = performance.now()
      const step = (now: number) => {
        const t = Math.min(1, (now - start) / duration)
        const eased = 1 - (1 - t) ** 3
        curVal = from + (target - from) * eased
        current.value = curVal
        if (t < 1) raf = requestAnimationFrame(step)
      }
      raf = requestAnimationFrame(step)
    },
    { immediate: true },
  )
  onBeforeUnmount(() => cancelAnimationFrame(raf))
  return current
}

async function refresh() {
  const id = props.conversationId
  if (!id) {
    st.value = null
    emit('status', null)
    return
  }
  try {
    const r = await api.context(id)
    if (props.conversationId !== id) return
    st.value = r
    emit('status', r)
  } catch {
    // 读取用量失败不影响继续聊天
  }
}
watch(() => props.conversationId, refresh, { immediate: true })
defineExpose({ refresh })

const share = computed(() => {
  if (!st.value || !st.value.size) return 0
  return Math.min(1, st.value.used / st.value.size)
})
const shownShare = useTweened(() => share.value)
const shownUsed = useTweened(() => st.value?.used ?? 0)
const limit = computed(() => Math.max(1, st.value?.size ?? 1))
const compactShare = computed(() => Math.min(1, Math.max(0.05, (st.value?.compact_at ?? 80) / 100)))
const freeTokens = computed(() => Math.max(0, (st.value?.size ?? 0) - (st.value?.used ?? 0)))

const segments = computed<ContextSegment[]>(() => {
  const s = st.value
  if (!s) return []
  const list: ContextSegment[] = []
  if (s.cache_rate != null && s.cache_rate > 0 && s.used > 0) {
    const cached = Math.round(s.used * (Math.min(100, s.cache_rate) / 100))
    const active = Math.max(0, s.used - cached)
    if (cached > 0) {
      list.push({ id: 'cached', label: '提示词缓存命中', tokens: cached, color: '#0ea5e9' })
    }
    if (s.summary && s.summarized && active > 0) {
      const sumEst = Math.min(active, Math.max(800, Math.round(s.used * 0.12)))
      list.push({ id: 'summary', label: '前情提要摘要', tokens: sumEst, color: '#8b5cf6' })
      if (active - sumEst > 0) {
        list.push({ id: 'messages', label: '近期对话内容', tokens: active - sumEst, color: '#18181b' })
      }
    } else if (active > 0) {
      list.push({ id: 'messages', label: '新增对话内容', tokens: active, color: '#18181b' })
    }
  } else if (s.used > 0) {
    if (s.summary && s.summarized) {
      const sumEst = Math.min(s.used, Math.max(800, Math.round(s.used * 0.14)))
      list.push({ id: 'summary', label: '前情提要摘要', tokens: sumEst, color: '#0ea5e9' })
      if (s.used - sumEst > 0) {
        list.push({ id: 'messages', label: '近期对话内容', tokens: s.used - sumEst, color: '#18181b' })
      }
    } else {
      list.push({ id: 'messages', label: '当前对话上下文', tokens: s.used, color: '#18181b' })
    }
  }
  return list
})

function formatTokens(n: number) {
  if (n >= 10000) return `${(n / 10000).toFixed(n >= 100_000 ? 0 : 1)} 万`
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`
  return `${Math.round(n)}`
}

function pctLabel(tokens: number) {
  return `${((tokens / limit.value) * 100).toFixed(1)}%`
}

const level = computed(() => {
  if (!st.value) return 'ok'
  if (st.value.pending || share.value >= compactShare.value + (1 - compactShare.value) / 2 || st.value.percent >= st.value.compact_at) return 'full'
  if (share.value >= compactShare.value - 0.1) return 'warn'
  return 'ok'
})

const R = 6
const C = 2 * Math.PI * R
const dashOffset = computed(() => C * (1 - Math.min(1, shownShare.value)))

async function compact() {
  if (!props.conversationId || compacting.value) return
  compacting.value = true
  try {
    st.value = await api.compact(props.conversationId)
    emit('status', st.value)
    toast(`整理好了，当前上下文已用约 ${st.value.percent}%`, { tone: 'success' })
  } catch (e) {
    toast(e instanceof ApiError ? e.message : '压缩失败', { tone: 'danger' })
  } finally {
    compacting.value = false
  }
}

function onDocPointer(e: PointerEvent) {
  if (open.value && rootRef.value && !rootRef.value.contains(e.target as Node)) {
    open.value = false
  }
}

function onDocKey(e: KeyboardEvent) {
  if (!open.value || e.key !== 'Escape') return
  if (rootRef.value?.contains(document.activeElement)) {
    triggerRef.value?.focus()
  }
  open.value = false
}

onMounted(() => {
  document.addEventListener('pointerdown', onDocPointer)
  document.addEventListener('keydown', onDocKey)
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocPointer)
  document.removeEventListener('keydown', onDocKey)
})
</script>

<template>
  <div v-if="st" ref="rootRef" class="cm">
    <button
      ref="triggerRef"
      type="button"
      class="meter"
      :class="[`is-${level}`, { 'meter--grouped': grouped, 'is-open': open }]"
      :aria-expanded="open"
      aria-haspopup="dialog"
      :title="`上下文已用约 ${st.percent}%` + (st.cache_rate != null ? `，最近一条缓存命中 ${st.cache_rate}%` : '')"
      :aria-label="`上下文已用约 ${st.percent}%` + (st.cache_rate != null ? `，缓存命中 ${st.cache_rate}%` : '') + '，查看明细'"
      @click="open = !open"
    >
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" class="meter__svg" aria-hidden="true">
        <circle cx="8" cy="8" :r="R" class="meter__track" stroke-width="2" />
        <circle
          cx="8"
          cy="8"
          :r="R"
          class="meter__bar"
          stroke-width="2"
          stroke-linecap="round"
          :stroke-dasharray="C"
          :stroke-dashoffset="dashOffset"
        />
      </svg>
      <span class="meter__pct">{{ st.percent === 0 && st.used > 0 ? '<1' : Math.round(shownShare * 100) }}%</span>
      <span v-if="st.cache_rate != null" class="meter__cache">缓存 {{ st.cache_rate }}%</span>
    </button>

    <Transition name="cm-pop">
      <div v-if="open" class="cm__pop" role="dialog" aria-label="上下文用量明细">
        <div class="cm__head">
          <div class="cm__title-col">
            <span class="cm__title">上下文窗口</span>
            <span v-if="st.model" class="cm__model">{{ st.model }}</span>
          </div>
          <span class="cm__count">{{ formatTokens(shownUsed) }} / {{ formatTokens(limit) }}</span>
        </div>

        <!-- 4x4 Bayer 抖动底纹分段进度条与压缩阈值标记 -->
        <div class="cm__bar-wrap" @pointerleave="hoveredSeg = null">
          <span
            aria-hidden="true"
            class="cm__dither cm__dither--free"
            :style="{ ...FREE_DITHER, width: `${compactShare * 100}%` }"
          />
          <span
            aria-hidden="true"
            class="cm__dither cm__dither--limit"
            :style="{ ...LIMIT_DITHER, width: `${(1 - compactShare) * 100}%` }"
          />
          <div class="cm__bar">
            <span
              v-for="(seg, idx) in segments"
              :key="seg.id"
              class="cm__seg"
              :class="{ 'is-dimmed': hoveredSeg !== null && hoveredSeg !== seg.id }"
              :style="{
                width: `${Math.max(1.5, (seg.tokens / limit) * 100)}%`,
                backgroundColor: seg.color,
                marginLeft: idx > 0 && seg.tokens > 0 ? '1px' : '0',
              }"
              @pointerenter="hoveredSeg = seg.id"
            />
          </div>
          <span
            aria-hidden="true"
            class="cm__tick"
            :style="{ left: `${compactShare * 100}%` }"
            :title="`达到 ${st.compact_at}% 时自动压缩`"
          />
        </div>
        <p class="cm__tick-note">
          {{ st.enabled ? `超过 ${st.compact_at}% 自动整理摘要，保留最近约 ${st.keep_recent}% 原文` : '未开启自动压缩，超出容量后最早消息将截断' }}
        </p>

        <ul class="cm__list">
          <li
            v-for="seg in segments"
            :key="`row-${seg.id}`"
            class="cm__row"
            :class="{ 'is-hovered': hoveredSeg === seg.id }"
            @pointerenter="hoveredSeg = seg.id"
            @pointerleave="hoveredSeg = null"
          >
            <span class="cm__swatch" :style="{ backgroundColor: seg.color }" />
            <span class="cm__row-label">{{ seg.label }}</span>
            <span class="cm__row-tokens">{{ formatTokens(seg.tokens) }}</span>
            <span class="cm__row-pct">{{ pctLabel(seg.tokens) }}</span>
          </li>
          <li class="cm__row cm__row--free">
            <span class="cm__swatch cm__swatch--free" :style="FREE_SWATCH" />
            <span class="cm__row-label">剩余可用</span>
            <span class="cm__row-tokens">{{ formatTokens(freeTokens) }}</span>
            <span class="cm__row-pct">{{ pctLabel(freeTokens) }}</span>
          </li>
        </ul>

        <div v-if="st.cache_rate != null" class="cm__cache-box">
          <span>最近命中缓存 <strong>{{ st.cache_rate }}%</strong><template v-if="st.cache_total != null"> · 本段合计 {{ st.cache_total }}%</template></span>
        </div>

        <p v-if="st.pending" class="cm__pending">已过阈值，发送下一条消息前会先自动整理上下文。</p>

        <div v-if="st.summary" class="cm__summary">
          <button type="button" class="cm__summary-toggle" :aria-expanded="showSummary" @click="showSummary = !showSummary">
            <span>{{ showSummary ? '收起前情提要' : '查看前情提要' }}</span>
            <svg width="12" height="12" viewBox="0 0 16 16" fill="none" class="cm__chev" :class="{ 'is-open': showSummary }" aria-hidden="true">
              <path d="M6 3.5L10.5 8L6 12.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </button>
          <Collapse :open="showSummary">
            <pre class="cm__summary-text">{{ st.summary }}</pre>
          </Collapse>
        </div>

        <div v-if="st.enabled" class="cm__foot">
          <span class="cm__foot-hint">把较早对话整理成要点</span>
          <button
            type="button"
            class="cm__compact-btn"
            :disabled="compacting || busy || st.used === 0"
            @click="compact"
          >
            {{ compacting ? '正在整理…' : '立即压缩' }}
          </button>
        </div>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.cm { position: relative; display: inline-flex; align-items: center; }
.meter {
  display: inline-flex; align-items: center; gap: 6px; height: 32px; padding: 0 12px 0 8px;
  border: 0; border-radius: 9999px; background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .08);
  color: var(--color-ink); font-size: 12px; font-weight: 500; font-variant-numeric: tabular-nums; white-space: nowrap; flex-shrink: 0;
  transition: background-color 150ms var(--ease-kokonut), color 150ms ease, box-shadow 150ms ease;
}
.meter:hover, .meter.is-open { background: #f4f4f5; box-shadow: 0 1px 2px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .14); }
.meter--grouped {
  height: 28px; padding: 0 10px 0 7px; background: transparent; box-shadow: none;
}
.meter--grouped:hover, .meter--grouped.is-open {
  background: #ffffff; box-shadow: 0 1px 2px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .06);
}
.meter.is-warn:not(.meter--grouped), .meter--grouped.is-warn { background: #fff7ed; color: #c2410c; }
.meter.is-full:not(.meter--grouped), .meter--grouped.is-full { background: #fef2f2; color: #dc2626; }
.meter__svg { flex-shrink: 0; transform: rotate(-90deg); }
.meter__track { stroke: rgba(0, 0, 0, .12); }
.meter__bar { stroke: currentColor; }
.meter__pct { letter-spacing: -.01em; font-weight: 600; }
.meter__cache {
  margin-left: 2px; padding-left: 8px; border-left: 1px solid rgba(0, 0, 0, .1);
  color: var(--color-accent-active); font-weight: 600;
}

.cm__pop {
  position: absolute; top: calc(100% + 8px); right: 0; z-index: 40;
  width: 296px; max-width: calc(100vw - 24px); padding: 14px;
  border-radius: 18px; background: #ffffff; transform-origin: top right;
  box-shadow: 0 12px 32px -8px rgba(0, 0, 0, .18), 0 0 0 1px rgba(0, 0, 0, .09);
  text-align: left;
}
.cm-pop-enter-active { transition: opacity 160ms var(--ease-kokonut), transform 160ms var(--ease-kokonut); }
.cm-pop-leave-active { transition: opacity 120ms var(--ease-kokonut), transform 120ms var(--ease-kokonut); }
.cm-pop-enter-from, .cm-pop-leave-to { opacity: 0; transform: translate3d(0, -4px, 0) scale(.97); }

.cm__head { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; margin-bottom: 10px; }
.cm__title-col { min-width: 0; display: grid; gap: 1px; }
.cm__title { font-size: 13.5px; font-weight: 600; color: #18181b; letter-spacing: -.01em; white-space: nowrap; }
.cm__model { font-size: 11px; color: #71717a; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cm__count { flex-shrink: 0; font-size: 12px; color: #71717a; font-variant-numeric: tabular-nums; }

.cm__bar-wrap { position: relative; margin-bottom: 6px; }
.cm__dither { position: absolute; top: 0; bottom: 0; pointer-events: none; }
.cm__dither--free { left: 0; border-radius: 9999px 0 0 9999px; background: #a1a1aa; }
.cm__dither--limit { right: 0; border-radius: 0 9999px 9999px 0; background: #f87171; }
.cm__bar { position: relative; display: flex; height: 8px; border-radius: 9999px; overflow: hidden; }
.cm__seg {
  height: 100%; border-radius: 1px;
  transition: width 500ms var(--ease-kokonut), opacity 200ms var(--ease-kokonut);
}
.cm__seg.is-dimmed { opacity: .28; }
.cm__tick {
  position: absolute; top: -4px; bottom: -4px; width: 1.5px; border-radius: 9999px;
  background: #71717a; pointer-events: none;
}
.cm__tick-note { margin: 0 0 10px; font-size: 11px; color: #71717a; line-height: 1.45; }

.cm__list { display: grid; gap: 1px; margin: 0; padding: 0; list-style: none; }
.cm__row {
  display: flex; align-items: center; gap: 8px; padding: 4px 6px; border-radius: 8px;
  font-size: 12px; transition: background-color 150ms ease;
}
.cm__row.is-hovered { background: #f4f4f5; }
.cm__swatch { flex-shrink: 0; width: 8px; height: 8px; border-radius: 3px; }
.cm__swatch--free { background: #a1a1aa; }
.cm__row-label { flex: 1; min-width: 0; color: #3f3f46; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cm__row--free .cm__row-label { color: #71717a; }
.cm__row-tokens { color: #52525b; font-variant-numeric: tabular-nums; }
.cm__row-pct { width: 38px; text-align: right; color: #a1a1aa; font-variant-numeric: tabular-nums; }

.cm__cache-box {
  margin-top: 8px; padding: 7px 10px; border-radius: 10px; background: #f4f4f5;
  font-size: 11.5px; color: #52525b; line-height: 1.4;
}
.cm__cache-box strong { color: var(--color-accent-active); font-weight: 600; }
.cm__pending {
  margin: 8px 0 0; padding: 7px 10px; border-radius: 10px; background: #fef2f2;
  color: #dc2626; font-size: 11.5px; line-height: 1.45;
}
.cm__summary { margin-top: 8px; }
.cm__summary-toggle {
  display: inline-flex; align-items: center; gap: 4px; padding: 3px 6px; margin-left: -6px;
  border-radius: 8px; font-size: 11.5px; font-weight: 500; color: #52525b; white-space: nowrap;
  transition: background-color 150ms ease, color 150ms ease;
}
.cm__summary-toggle:hover { background: #f4f4f5; color: #18181b; }
.cm__chev { transition: transform 200ms var(--ease-kokonut); }
.cm__chev.is-open { transform: rotate(90deg); }
.cm__summary-text {
  margin: 6px 0 0; max-height: 140px; padding: 10px 12px; overflow: auto;
  border-radius: 12px; background: #fafafa; box-shadow: inset 0 0 0 1px rgba(0, 0, 0, .06);
  color: #52525b; font-family: var(--font-sans); font-size: 12px; line-height: 1.6; white-space: pre-wrap;
}

.cm__foot {
  display: flex; align-items: center; justify-content: space-between; gap: 8px;
  margin-top: 10px; padding-top: 10px; border-top: 1px solid rgba(0, 0, 0, .07);
}
.cm__foot-hint { font-size: 11.5px; color: #71717a; }
.cm__compact-btn {
  display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; height: 28px; padding: 0 12px;
  border-radius: 9999px; background: #18181b; color: #ffffff; font-size: 12px; font-weight: 500; white-space: nowrap;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, .14), 0 1px 2px rgba(0, 0, 0, .16);
  transition: background-color 150ms var(--ease-kokonut), transform 150ms var(--ease-kokonut);
}
.cm__compact-btn:hover:not(:disabled) { background: #27272a; }
.cm__compact-btn:active:not(:disabled) { transform: scale(.96); }
.cm__compact-btn:disabled { background: #e4e4e7; color: #a1a1aa; box-shadow: none; cursor: not-allowed; }

@media (max-width: 560px) {
  .meter { gap: 4px; padding: 0 9px 0 7px; }
  .meter__cache { display: none; }
  .cm__pop { right: -42px; }
}
@media (prefers-reduced-motion: reduce) {
  .cm__seg, .cm__chev, .cm-pop-enter-active, .cm-pop-leave-active { transition: none; }
}
</style>
