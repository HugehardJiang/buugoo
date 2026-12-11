<script setup lang="ts">
// 一轮回复中的工具调用过程：联网搜索、读取网页、运行代码。多步全部完成后收叠为堆叠图标胶囊；展开任意步骤时带游走高亮背景框。
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import type { ToolEvent } from '../api'
import Icon from '../Icon.vue'
import Collapse from './Collapse.vue'

const props = defineProps<{ steps: ToolEvent[] }>()
const open = ref<Set<string>>(new Set())
const focusedId = ref<string>('')
const groupOpen = ref(false)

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

const allSettledGroup = computed(
  () => props.steps.length > 1 && props.steps.every((s) => s.status === 'done'),
)

function toggle(id: string) {
  const s = new Set(open.value)
  if (s.has(id)) {
    s.delete(id)
    if (focusedId.value === id) {
      focusedId.value = [...s].pop() ?? ''
    }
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
      if (roving.value.visible) {
        roving.value = { ...roving.value, ready: true }
      }
    })
  }
}

function scheduleRoving() {
  cancelAnimationFrame(rovingRaf)
  rovingRaf = requestAnimationFrame(() => {
    void measureRoving()
  })
}

watch([open, focusedId, groupOpen, () => props.steps.length], scheduleRoving, { flush: 'post' })

onBeforeUnmount(() => {
  cancelAnimationFrame(rovingRaf)
  rovingRo?.disconnect()
  stepEls.clear()
})

function icon(name: string) {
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

// 搜索词与网址直接显示在标题里；代码太长，放进详情。
function inlineInput(ev: ToolEvent) {
  if (!ev.input || ev.name === 'run_python' || ev.name === 'run_shell') return ''
  return ev.input
}
</script>

<template>
  <div v-if="allSettledGroup" class="steps-group">
    <button
      type="button"
      class="steps-summary"
      :aria-expanded="groupOpen"
      @click="groupOpen = !groupOpen"
    >
      <span class="step-stack" aria-hidden="true">
        <span v-for="(ev, idx) in steps.slice(0, 4)" :key="ev.id" class="step-stack__ico" :style="{ zIndex: 5 - idx }">
          <Icon :name="icon(ev.name)" :size="13" />
        </span>
      </span>
      <span class="steps-summary__text">已完成 {{ steps.length }} 步工具调用</span>
      <Icon name="chevron" :size="13" class="chev" :class="{ 'is-open': groupOpen }" />
    </button>
    <Collapse :open="groupOpen">
      <ol ref="stepsEl" class="steps steps--nested">
        <li class="steps__roving" :class="{ 'is-ready': roving.ready }" :style="rovingStyle" aria-hidden="true" />
        <li
          v-for="ev in steps"
          :key="ev.id"
          :ref="(el) => setStepEl(ev.id, el)"
          class="step"
          :class="[`is-${ev.status}`, { 'is-expanded': open.has(ev.id), 'is-focused': focusedId === ev.id }]"
        >
          <button type="button" class="step__head" :aria-expanded="open.has(ev.id)" @click="toggle(ev.id)">
            <span class="step__icon"><Icon :name="icon(ev.name)" :size="15" /></span>
            <span class="step__label">{{ ev.label }}</span>
            <span v-if="inlineInput(ev)" class="step__input">{{ inlineInput(ev) }}</span>
            <span class="step__status">{{ ev.summary }}</span>
            <Icon name="chevron" :size="13" class="chev" :class="{ 'is-open': open.has(ev.id) }" />
          </button>
          <Collapse :open="open.has(ev.id)">
            <div class="step__body">
              <pre v-if="(ev.name === 'run_python' || ev.name === 'run_shell') && ev.input" class="step__code">{{ ev.input }}</pre>
              <pre v-if="ev.detail" class="step__detail">{{ ev.detail }}</pre>
              <p v-if="!ev.detail && ev.name !== 'run_python' && ev.name !== 'run_shell'" class="caption">{{ ev.input }}</p>
            </div>
          </Collapse>
        </li>
      </ol>
    </Collapse>
  </div>
  <ol v-else ref="stepsEl" class="steps">
    <li class="steps__roving" :class="{ 'is-ready': roving.ready }" :style="rovingStyle" aria-hidden="true" />
    <li
      v-for="ev in steps"
      :key="ev.id"
      :ref="(el) => setStepEl(ev.id, el)"
      class="step"
      :class="[`is-${ev.status}`, { 'is-expanded': open.has(ev.id), 'is-focused': focusedId === ev.id }]"
    >
      <button type="button" class="step__head" :aria-expanded="open.has(ev.id)" @click="toggle(ev.id)">
        <span class="step__icon"><Icon :name="icon(ev.name)" :size="15" /></span>
        <span class="step__label">{{ ev.label }}</span>
        <span v-if="inlineInput(ev)" class="step__input">{{ inlineInput(ev) }}</span>
        <span class="step__status">
          <template v-if="ev.status === 'running'">进行中…</template>
          <template v-else>{{ ev.summary }}</template>
        </span>
        <Icon name="chevron" :size="13" class="chev" :class="{ 'is-open': open.has(ev.id) }" />
      </button>
      <Collapse :open="open.has(ev.id)">
        <div class="step__body">
          <pre v-if="(ev.name === 'run_python' || ev.name === 'run_shell') && ev.input" class="step__code">{{ ev.input }}</pre>
          <pre v-if="ev.detail" class="step__detail">{{ ev.detail }}</pre>
          <p v-if="!ev.detail && ev.name !== 'run_python' && ev.name !== 'run_shell'" class="caption">{{ ev.input }}</p>
        </div>
      </Collapse>
    </li>
  </ol>
</template>

<style scoped>
/* 列宽用 minmax(0, 1fr)：长的搜索词、提醒内容省略显示，不会把消息撑宽（手机上会左右滑动）。 */
.steps-group {
  display: grid;
  max-width: min(680px, 100%);
  margin: 0 0 12px;
}
.steps-summary {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  width: fit-content;
  max-width: 100%;
  min-height: 36px;
  padding: 5px 12px 5px 7px;
  border: 0;
  border-radius: 9999px;
  background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .08);
  color: var(--color-text-secondary);
  font-size: 13px;
  font-weight: 500;
  transition: background-color 150ms var(--ease-kokonut), color 150ms ease, box-shadow 150ms ease;
}
.steps-summary:hover {
  background: #f4f4f5;
  color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .14);
}
.steps-summary__text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.step-stack {
  display: inline-flex;
  align-items: center;
}
.step-stack__ico {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  margin-left: -6px;
  border: 2px solid var(--md-surface-container-low);
  border-radius: 50%;
  background: var(--md-primary-container);
  color: var(--md-on-primary-container);
  box-sizing: content-box;
}
.step-stack__ico:first-child {
  margin-left: 0;
}
.steps {
  position: relative;
  display: grid; grid-template-columns: minmax(0, 1fr); gap: 2px; max-width: min(680px, 100%); min-width: 0;
  margin: 0 0 12px; padding: 4px; list-style: none;
  border: 0; border-radius: 18px; background: var(--ku-tray); box-shadow: inset 0 0 0 1px rgba(0, 0, 0, .04);
}
.steps--nested {
  margin: 8px 0 0;
}
.steps__roving {
  position: absolute;
  top: 0;
  left: 4px;
  right: 4px;
  z-index: 0;
  pointer-events: none;
  border-radius: 14px;
  background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .06);
}
.steps__roving.is-ready {
  transition: transform 280ms var(--ease-spring, cubic-bezier(.22, 1, .36, 1)), height 280ms var(--ease-spring, cubic-bezier(.22, 1, .36, 1)), opacity 180ms ease;
}
.step { position: relative; z-index: 1; min-width: 0; border-radius: 14px; animation: step-in 260ms var(--md-ease) both; transition: background-color 200ms ease; }
.step.is-expanded:not(.is-focused) { background: rgba(255, 255, 255, 0.72); box-shadow: 0 0 0 1px rgba(0, 0, 0, .04); }
.step__head {
  display: flex; width: 100%; align-items: center; gap: 9px; min-height: 38px; padding: 6px 12px 6px 8px;
  border-radius: 14px; color: var(--color-text-secondary); font-size: 13px; text-align: left;
  transition: background-color .16s var(--md-ease), color .16s ease;
}
.step__head:hover { background: var(--md-state-hover); color: var(--color-ink); }
.step__icon {
  display: inline-flex; width: 28px; height: 28px; flex: 0 0 28px; align-items: center; justify-content: center;
  border-radius: 50%; background: var(--md-surface-container); color: var(--color-text-secondary);
  transition: background-color 240ms ease, color 240ms ease;
}
.is-running .step__icon { background: var(--md-primary-container); color: var(--md-on-primary-container); animation: pulse 1.2s infinite ease-in-out; }
.is-done .step__icon { background: var(--md-primary-container); color: var(--md-on-primary-container); }
.is-error .step__icon { background: var(--color-danger-tint); color: var(--color-danger); }
@keyframes pulse { 50% { opacity: .45; } }
.step__label { flex-shrink: 0; color: var(--color-ink); font-weight: 500; letter-spacing: -.01em; }
.step__input { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--color-text-secondary); }
.step__status {
  flex-shrink: 0; margin-left: auto; display: inline-flex; align-items: center; min-height: 24px; padding: 0 10px;
  border-radius: 9999px; background: var(--md-surface-container); color: var(--color-text-secondary);
  font-size: 11.5px; font-weight: 500; line-height: 1;
}
.step__status:empty { display: none; }
.is-running .step__status { background: var(--md-primary-container); color: var(--md-on-primary-container); }
.is-done .step__status { background: var(--md-primary-container); color: var(--md-on-primary-container); }
.is-error .step__status { background: var(--color-danger-tint); color: var(--color-danger); }
@keyframes step-in { from { opacity: 0; transform: translateY(4px); } }
.chev { flex-shrink: 0; color: var(--color-muted); transition: transform var(--motion-fast) var(--md-ease); }
.chev.is-open { transform: rotate(90deg); }
.step__body { margin: 4px 8px 8px 40px; }
.step__body pre {
  margin: 0 0 6px; padding: 12px 14px; overflow-x: auto;
  border: 0; border-radius: 14px; background: var(--md-surface-container-lowest);
  color: var(--color-text-secondary); font-family: var(--font-mono); font-size: 12px; line-height: 1.62;
  white-space: pre-wrap; word-break: break-word;
}
.step__body pre:last-child { margin-bottom: 0; }
.step__body .caption { margin: 0; overflow-wrap: anywhere; }
@media (max-width: 767px) {
  .step__status { display: none; }
  .step__body { margin: 4px 6px 8px 12px; }
}
@media (prefers-reduced-motion: reduce) {
  .step, .is-running .step__icon { animation: none; }
  .step__head, .step__icon, .chev, .steps-summary, .steps__roving { transition: none; }
}
</style>
