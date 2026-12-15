<script setup lang="ts">
// AI 工具调用时间线与重叠图标堆叠（1:1 复刻 kokonutui/ai-tool-calls）：
// 运行中显示线性旋转器、实时 0.1s 计时与竖线展开列表；全部完成后延时 650ms 收叠为彩色圆标堆叠胶囊，点击可展开查看与游走高亮。
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import type { ToolEvent } from '../api'
import Icon from '../Icon.vue'
import Collapse from './Collapse.vue'

const props = defineProps<{ steps: ToolEvent[] }>()

const open = ref<Set<string>>(new Set())
const focusedId = ref<string>('')
const allDoneInitially = props.steps.length > 0 && props.steps.every((s) => s.status !== 'running')
// 历史已完成的工具调用默认收起；运行中的工具实时展开，完成后停顿 650ms 再收叠。
const groupOpen = ref(!allDoneInitially)
const showSummary = computed(() => props.steps.length > 0 && props.steps.every((s) => s.status !== 'running'))

// 实时计时追踪（仅对运行过的步骤记录毫秒数，挂载即完成的历史步骤不显示虚构耗时）
const timings = reactive(new Map<string, { start?: number; end?: number }>())
const nowMs = ref(performance.now())
let tickTimer: ReturnType<typeof setInterval> | undefined
let foldTimer: ReturnType<typeof setTimeout> | undefined
let mounted = false

function syncTimings(list: ToolEvent[]) {
  const anyRunning = list.some((s) => s.status === 'running')
  for (const s of list) {
    const entry = timings.get(s.id)
    if (!entry) {
      const fresh = mounted || s.status === 'running'
      timings.set(s.id, fresh ? { start: performance.now() } : {})
    } else if (s.status !== 'running' && entry.start !== undefined && entry.end === undefined) {
      entry.end = performance.now()
    }
  }
  if (anyRunning && !tickTimer) {
    tickTimer = setInterval(() => {
      nowMs.value = performance.now()
    }, 100)
  } else if (!anyRunning && tickTimer) {
    clearInterval(tickTimer)
    tickTimer = undefined
  }
}

watch(
  () => props.steps.map((s) => `${s.id}:${s.status}`).join('|'),
  () => syncTimings(props.steps),
  { immediate: true },
)

watch(
  showSummary,
  (done) => {
    clearTimeout(foldTimer)
    if (!done) {
      groupOpen.value = true
      return
    }
    if (!mounted) {
      groupOpen.value = false
      return
    }
    foldTimer = setTimeout(() => {
      groupOpen.value = false
    }, 650)
  },
  { immediate: true },
)

mounted = true

function elapsedMs(id: string) {
  const entry = timings.get(id)
  if (!entry || entry.start === undefined) return undefined
  return (entry.end ?? Math.max(nowMs.value, entry.start)) - entry.start
}

const totalMs = computed(() => {
  if (!props.steps.length) return undefined
  let sum = 0
  for (const s of props.steps) {
    const ms = elapsedMs(s.id)
    if (ms === undefined) return undefined
    sum += ms
  }
  return sum
})

function fmtSec(ms: number) {
  return `${(ms / 1000).toFixed(1)}s`
}

const failureCount = computed(() => props.steps.filter((s) => s.status === 'error').length)
const summaryTitle = computed(() => {
  const base = `使用了 ${props.steps.length} 个工具`
  return failureCount.value > 0 ? `${base}（${failureCount.value} 项失败）` : base
})

const stepsEl = ref<HTMLElement | null>(null)
const stepEls = new Map<string, HTMLElement>()
const roving = ref({ y: 0, h: 0, visible: false, ready: false })
const rovingStyle = computed(() => ({
  transform: `translate3d(0, ${roving.value.y}px, 0)`,
  height: `${roving.value.h}px`,
  opacity: roving.value.visible ? 1 : 0,
}))

function setStepEl(id: string, el: unknown) {
  if (el instanceof HTMLElement) {
    stepEls.set(id, el)
    rovingRo?.observe(el)
  } else {
    const prev = stepEls.get(id)
    if (prev) rovingRo?.unobserve(prev)
    stepEls.delete(id)
  }
}

function toggleStep(id: string) {
  const s = new Set(open.value)
  if (s.has(id)) {
    s.delete(id)
    if (focusedId.value === id) focusedId.value = [...s].pop() ?? ''
  } else {
    s.add(id)
    focusedId.value = id
  }
  open.value = s
}

let rovingRaf = 0
let rovingRo: ResizeObserver | null =
  typeof ResizeObserver !== 'undefined' ? new ResizeObserver(() => scheduleRoving()) : null

async function measureRoving() {
  await nextTick()
  const list = stepsEl.value
  const activeId = focusedId.value || [...open.value].pop() || ''
  const target = activeId ? stepEls.get(activeId) : undefined
  if (!list || !target || !open.value.has(activeId) || target.offsetHeight <= 0) {
    roving.value = { ...roving.value, visible: false, ready: false }
    return
  }
  const hadVisible = roving.value.visible
  roving.value = {
    y: target.offsetTop,
    h: target.offsetHeight,
    visible: true,
    ready: roving.value.ready && hadVisible,
  }
  if (!roving.value.ready) {
    requestAnimationFrame(() => {
      if (roving.value.visible) roving.value = { ...roving.value, ready: true }
    })
  }
}

function scheduleRoving() {
  cancelAnimationFrame(rovingRaf)
  rovingRaf = requestAnimationFrame(() => void measureRoving())
}

watch([open, focusedId, groupOpen, () => props.steps.length], scheduleRoving, { flush: 'post' })

onBeforeUnmount(() => {
  clearInterval(tickTimer)
  clearTimeout(foldTimer)
  cancelAnimationFrame(rovingRaf)
  rovingRo?.disconnect()
  stepEls.clear()
})

function iconOf(name: string) {
  if (name === 'web_search') return 'search' as const
  if (name === 'web_fetch') return 'globe' as const
  if (name === 'install_package') return 'download' as const
  if (name === 'send_file') return 'file' as const
  if (name === 'start_task') return 'grid' as const
  if (['set_reminder', 'schedule_task', 'list_reminders', 'cancel_reminder'].includes(name)) return 'clock' as const
  if (name === 'use_skill' || name === 'read_skill_file') return 'book' as const
  if (name.startsWith('mcp_')) return 'link' as const
  if (name.startsWith('memo_')) return 'note' as const
  return 'code' as const
}

// 1:1 对齐 ai-tool-calls 的工具类型色系（搜索 sky、网页/文档 violet、日程 orange、代码/技能 accent、失败 rose）
function toneClass(ev: ToolEvent) {
  if (ev.status === 'error') return 'tone-error'
  const n = ev.name
  if (n === 'web_search') return 'tone-sky'
  if (n === 'web_fetch' || n === 'send_file' || n.startsWith('memo_')) return 'tone-violet'
  if (['set_reminder', 'schedule_task', 'list_reminders', 'cancel_reminder', 'start_task'].includes(n)) return 'tone-orange'
  if (n === 'use_skill' || n === 'read_skill_file' || n.startsWith('mcp_')) return 'tone-accent'
  return 'tone-neutral'
}

function inlineInput(ev: ToolEvent) {
  if (!ev.input || ev.name === 'run_python' || ev.name === 'run_shell') return ''
  return ev.input
}
</script>

<template>
  <div class="tool-calls" :data-state="showSummary ? 'done' : 'running'">
    <!-- 顶部状态条：运行中带 Spinner 与实时动作，完成后转为重叠彩色圆标堆叠 -->
    <button
      type="button"
      class="tc-head"
      :disabled="!showSummary"
      :aria-expanded="groupOpen"
      @click="groupOpen = !groupOpen"
    >
      <Transition name="ku-swap" mode="out-in">
        <span v-if="showSummary" key="stack" class="tc-stack" aria-hidden="true">
          <span
            v-for="(ev, idx) in steps.slice(0, 5)"
            :key="ev.id"
            class="tc-stack__item"
            :class="toneClass(ev)"
            :style="{ zIndex: steps.length - idx }"
          >
            <Icon :name="iconOf(ev.name)" :size="11" />
          </span>
        </span>
        <span v-else key="spin" class="tc-spin-wrap" aria-hidden="true">
          <svg class="tc-spin" viewBox="0 0 16 16" width="14" height="14" fill="none">
            <circle cx="8" cy="8" r="6.25" stroke="currentColor" stroke-width="1.6" stroke-opacity="0.16" />
            <path d="M8 1.75a6.25 6.25 0 0 1 6.25 6.25" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" />
          </svg>
        </span>
      </Transition>

      <Transition name="ku-swap" mode="out-in">
        <span :key="showSummary ? 'used' : 'working'" class="tc-head__label" :class="{ 'is-done': showSummary }">
          {{ showSummary ? summaryTitle : '正在调用工具' }}
        </span>
      </Transition>

      <span v-if="totalMs !== undefined" class="tc-head__time">{{ fmtSec(totalMs) }}</span>

      <svg v-if="showSummary" class="tc-head__chev" :class="{ 'is-open': groupOpen }" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
        <path d="M6 3.5L10.5 8L6 12.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
    </button>

    <Collapse :open="groupOpen">
      <div class="tc-tree">
        <ol ref="stepsEl" class="steps">
          <li class="steps__roving" :class="{ 'is-ready': roving.ready }" :style="rovingStyle" aria-hidden="true" />
          <li
            v-for="ev in steps"
            :key="ev.id"
            :ref="(el) => setStepEl(ev.id, el)"
            class="step"
            :class="[`is-${ev.status}`, toneClass(ev), { 'is-expanded': open.has(ev.id), 'is-focused': focusedId === ev.id }]"
          >
            <button type="button" class="step__head" :aria-expanded="open.has(ev.id)" @click="toggleStep(ev.id)">
              <span class="step__icon"><Icon :name="iconOf(ev.name)" :size="14" /></span>
              <span class="step__label">{{ ev.label }}</span>
              <span v-if="inlineInput(ev)" class="step__input">{{ inlineInput(ev) }}</span>
              <span class="step__trail">
                <Transition name="ku-swap" mode="out-in">
                  <span v-if="ev.status === 'running'" key="run" class="step__time">
                    {{ elapsedMs(ev.id) !== undefined ? fmtSec(elapsedMs(ev.id)!) : '进行中…' }}
                  </span>
                  <span v-else-if="ev.summary" key="res" class="step__res" :class="{ 'is-error': ev.status === 'error' }">
                    {{ ev.summary }}
                  </span>
                </Transition>
              </span>
              <svg v-if="ev.input || ev.detail" class="step__chev" :class="{ 'is-open': open.has(ev.id) }" viewBox="0 0 16 16" width="12" height="12" aria-hidden="true">
                <path d="M6 3.5L10.5 8L6 12.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
            </button>
            <Collapse v-if="ev.input || ev.detail" :open="open.has(ev.id)">
              <div class="step__body">
                <pre v-if="(ev.name === 'run_python' || ev.name === 'run_shell') && ev.input" class="step__code">{{ ev.input }}</pre>
                <pre v-if="ev.detail" class="step__detail">{{ ev.detail }}</pre>
                <p v-else-if="ev.name !== 'run_python' && ev.name !== 'run_shell'" class="caption">{{ ev.input }}</p>
              </div>
            </Collapse>
          </li>
        </ol>
      </div>
    </Collapse>
  </div>
</template>

<style scoped>
.tool-calls { display: grid; max-width: min(680px, 100%); margin: 0 0 10px; }
.tc-head {
  display: inline-flex; align-items: center; gap: 8px; width: fit-content; max-width: 100%; height: 30px;
  padding: 0 10px 0 2px; border-radius: 9999px; font-size: 13px; text-align: left; white-space: nowrap;
  color: #18181b; transition: background-color 150ms var(--ease-kokonut);
}
.tc-head:not(:disabled):hover { background: rgba(0, 0, 0, .04); }
.tc-head:disabled { cursor: default; }

.tc-spin-wrap { display: inline-flex; align-items: center; justify-content: center; width: 20px; height: 20px; flex-shrink: 0; }
.tc-spin { animation: tc-rotate .6s linear infinite; }
@keyframes tc-rotate { to { transform: rotate(360deg); } }

.tc-stack { display: inline-flex; align-items: center; }
.tc-stack__item {
  display: inline-flex; align-items: center; justify-content: center; width: 20px; height: 20px;
  margin-left: -6px; border-radius: 50%; box-shadow: 0 0 0 1.5px #ffffff, inset 0 0 0 1px rgba(0, 0, 0, .06);
}
.tc-stack__item:first-child { margin-left: 0; }

.tone-sky.tc-stack__item { background: #f0f9ff; color: #0284c7; }
.tone-violet.tc-stack__item { background: #f5f3ff; color: #7c3aed; }
.tone-orange.tc-stack__item { background: #fff7ed; color: #ea580c; }
.tone-accent.tc-stack__item { background: #eef2e8; color: #4c6a3d; }
.tone-neutral.tc-stack__item { background: #f4f4f5; color: #52525b; }
.tone-error.tc-stack__item { background: #fff1f2; color: #e11d48; }

.tc-head__label { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; color: #18181b; transition: color 150ms ease; }
.tc-head__label.is-done { color: #52525b; }
.tc-head:not(:disabled):hover .tc-head__label.is-done { color: #18181b; }
.tc-head__time { flex-shrink: 0; white-space: nowrap; font-family: var(--font-mono); font-size: 11.5px; color: #a1a1aa; font-variant-numeric: tabular-nums; }
.tc-head__chev { flex-shrink: 0; color: #a1a1aa; transition: transform 200ms var(--ease-kokonut); }
.tc-head__chev.is-open { transform: rotate(90deg); }

.tc-tree { padding-top: 6px; }
.steps {
  position: relative; display: grid; grid-template-columns: minmax(0, 1fr); gap: 2px; min-width: 0;
  margin: 0 0 0 9px; padding: 2px 0 2px 14px; list-style: none;
  border-left: 1px solid #e4e4e7;
}
.steps__roving {
  position: absolute; top: 0; left: 10px; right: 0; z-index: 0; pointer-events: none;
  border-radius: 10px; background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .06);
}
.steps__roving.is-ready {
  transition: transform 260ms var(--ease-kokonut), height 260ms var(--ease-kokonut), opacity 160ms ease;
}
.step { position: relative; z-index: 1; min-width: 0; border-radius: 10px; animation: step-in 260ms var(--ease-kokonut) both; }
.step.is-expanded:not(.is-focused) { background: rgba(255, 255, 255, .82); box-shadow: 0 0 0 1px rgba(0, 0, 0, .05); }
@keyframes step-in { from { opacity: 0; transform: translate3d(0, 4px, 0); filter: blur(2px); } }

.step__head {
  display: flex; width: 100%; align-items: center; gap: 8px; min-height: 32px; padding: 4px 8px;
  border-radius: 10px; font-size: 13px; text-align: left;
  transition: background-color 150ms ease, color 150ms ease;
}
.step__head:hover { background: rgba(0, 0, 0, .035); }
.step__icon { display: inline-flex; flex-shrink: 0; color: #a1a1aa; }
.tone-sky .step__icon { color: #0284c7; }
.tone-violet .step__icon { color: #7c3aed; }
.tone-orange .step__icon { color: #ea580c; }
.tone-accent .step__icon { color: #5b7a4a; }
.tone-error .step__icon { color: #e11d48; }

.step__label { flex-shrink: 0; font-weight: 500; color: #52525b; }
.is-running .step__label { color: #18181b; }
.step__input {
  min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  font-family: var(--font-mono); font-size: 11.5px; color: #a1a1aa;
}
.step__trail { margin-left: auto; flex-shrink: 0; padding-left: 8px; font-size: 12px; font-variant-numeric: tabular-nums; }
.step__time { font-family: var(--font-mono); font-size: 11.5px; color: #a1a1aa; }
.step__res { color: #52525b; }
.step__res.is-error { color: #e11d48; }
.step__chev { flex-shrink: 0; color: #a1a1aa; transition: transform 180ms var(--ease-kokonut); }
.step__chev.is-open { transform: rotate(90deg); }

.step__body { margin: 2px 8px 8px 30px; }
.step__body pre {
  margin: 0 0 6px; padding: 10px 12px; overflow-x: auto; border-radius: 10px; background: #fafafa;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, .05); color: #52525b;
  font-family: var(--font-mono); font-size: 12px; line-height: 1.58; white-space: pre-wrap; word-break: break-word;
}
.step__body pre:last-child { margin-bottom: 0; }
.step__body .caption { margin: 0; overflow-wrap: anywhere; }

@media (prefers-reduced-motion: reduce) {
  .tc-spin, .step { animation: none; }
  .tc-head__chev, .step__chev, .steps__roving { transition: none; }
}
</style>
