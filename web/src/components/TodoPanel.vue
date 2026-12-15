<script setup lang="ts">
// 待办清单（1:1 复刻 kokonutui/ai-todo）：
// 18px 渐变圆环头部与 Rolling 数字进度 + 虚线圆圈完成前 700ms 停驻动画（扩圈爆破、路径自绘勾、由左至右划线扫过）+ 可折叠已完成区 + 撤销条。
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api, ApiError, type Todo } from '../api'
import Icon from '../Icon.vue'
import { session } from '../session'
import { launchOrbitDot } from '../spatialMotion'
import { toast } from '../toast'
import Collapse from './Collapse.vue'
import Modal from './Modal.vue'
import RollingNumber from './RollingNumber.vue'
import StackedEmptyState from './StackedEmptyState.vue'

const name = computed(() => session.meta?.name ?? '布谷')
const items = ref<Todo[]>([])
const loaded = ref(false)
const loadError = ref('')
const showDone = ref(false)
const busy = ref<Record<number, boolean>>({})
const ringEl = ref<HTMLElement | null>(null)
const ringPulse = ref(false)
let ringPulseTimer: ReturnType<typeof setTimeout> | undefined

// ai-todo 700ms 停驻期：刚勾选完成时保留在未完成区展示自绘勾与划线动画，随后平滑归入已完成区。
const settlingIds = ref<Set<number>>(new Set())
const settleTimers = new Map<number, number>()

function startSettle(id: number) {
  const prev = settleTimers.get(id)
  if (prev) clearTimeout(prev)
  const next = new Set(settlingIds.value)
  next.add(id)
  settlingIds.value = next
  const tid = window.setTimeout(() => {
    settleTimers.delete(id)
    const after = new Set(settlingIds.value)
    after.delete(id)
    settlingIds.value = after
  }, 700)
  settleTimers.set(id, tid)
}

function clearSettle(id: number) {
  const prev = settleTimers.get(id)
  if (prev) clearTimeout(prev)
  settleTimers.delete(id)
  if (settlingIds.value.has(id)) {
    const next = new Set(settlingIds.value)
    next.delete(id)
    settlingIds.value = next
  }
}

interface PendingTodoDelete {
  mode: 'one' | 'clear_done'
  items: Todo[]
  timer: number
  seq: number
}
const pendingDelete = ref<PendingTodoDelete | null>(null)
let deleteSeq = 0

const pendingDeleteIds = computed(() => new Set(pendingDelete.value?.items.map((x) => x.id) ?? []))
const visibleItems = computed(() => items.value.filter((t) => !pendingDeleteIds.value.has(t.id)))

const open = computed(() => visibleItems.value.filter((t) => !t.done || settlingIds.value.has(t.id)))
const done = computed(() => visibleItems.value.filter((t) => t.done && !settlingIds.value.has(t.id)))
const completedCount = computed(() => visibleItems.value.filter((t) => t.done).length)
const allDone = computed(() => visibleItems.value.length > 0 && open.value.length === 0)

const RING_R = 7
const RING_C = 2 * Math.PI * RING_R
const ringSegments = computed(() => {
  const total = visibleItems.value.length
  if (total <= 0 || total > 12) return []
  const gap = total === 1 ? 0 : 2.6
  const segLen = Math.max(1.2, (RING_C - gap * total) / total)
  const stepDeg = 360 / total
  const doneCount = completedCount.value
  return Array.from({ length: total }, (_, idx) => ({
    idx,
    lit: idx < doneCount,
    dash: `${segLen.toFixed(2)} ${RING_C.toFixed(2)}`,
    rot: (-90 + stepDeg * idx).toFixed(2),
  }))
})
const ringOffset = computed(() => {
  if (!visibleItems.value.length) return RING_C
  return RING_C * (1 - completedCount.value / visibleItems.value.length)
})

function triggerRingPulse() {
  clearTimeout(ringPulseTimer)
  ringPulse.value = false
  requestAnimationFrame(() => {
    ringPulse.value = true
    ringPulseTimer = setTimeout(() => {
      ringPulse.value = false
    }, 320)
  })
}

const quick = reactive({ title: '', date: '', time: '' })
const adding = ref(false)

const editing = ref(false)
const editingItem = ref<Todo | null>(null)
const form = reactive({ title: '', date: '', time: '', note: '' })
const formError = ref('')
const saving = ref(false)

function flushOnPageHide() {
  void commitPendingDelete(true)
}

onMounted(() => {
  load()
  window.addEventListener('pagehide', flushOnPageHide)
})

onBeforeUnmount(() => {
  clearTimeout(ringPulseTimer)
  for (const tid of settleTimers.values()) clearTimeout(tid)
  settleTimers.clear()
  window.removeEventListener('pagehide', flushOnPageHide)
  void commitPendingDelete(true)
})

async function load() {
  try {
    items.value = (await api.todos()).items
    loadError.value = ''
  } catch (e) {
    loadError.value = e instanceof ApiError ? e.message : '加载失败'
  } finally {
    loaded.value = true
  }
}

function due(date: string, time: string) {
  return date ? (time ? `${date} ${time}` : date) : ''
}

async function add() {
  if (!quick.title.trim() || adding.value) return
  adding.value = true
  try {
    await api.createTodo({ title: quick.title, due: due(quick.date, quick.time) })
    Object.assign(quick, { title: '', date: '', time: '' })
    await load()
  } catch (e) {
    toast(e instanceof ApiError ? e.message : '添加失败')
  } finally {
    adding.value = false
  }
}

async function setDoneState(id: number, nextDone: boolean, showUndo = false) {
  if (busy.value[id]) return
  const target = items.value.find((x) => x.id === id)
  if (!target) return
  busy.value[id] = true
  const was = target.done
  target.done = nextDone
  if (nextDone) startSettle(id)
  else clearSettle(id)
  try {
    await api.updateTodo(id, { done: nextDone })
    if (nextDone && showUndo) {
      toast(`已完成「${target.title}」`, {
        tone: 'success',
        actionLabel: '撤销',
        onAction: () => {
          void setDoneState(id, false, false)
        },
      })
    }
    await load()
  } catch (e) {
    target.done = was
    clearSettle(id)
    toast(e instanceof ApiError ? e.message : '操作失败', { tone: 'danger' })
  } finally {
    busy.value[id] = false
  }
}

function toggle(t: Todo, ev?: Event) {
  const nextDone = !t.done
  if (nextDone) {
    const srcEl = ev?.currentTarget instanceof HTMLElement ? ev.currentTarget : null
    launchOrbitDot(srcEl, ringEl.value, triggerRingPulse)
  }
  return setDoneState(t.id, nextDone, nextDone)
}

function openEdit(t: Todo) {
  const [date = '', time = ''] = t.due.split(' ')
  Object.assign(form, { title: t.title, date, time, note: t.note })
  editingItem.value = t
  formError.value = ''
  editing.value = true
}

async function save() {
  const t = editingItem.value
  if (!t || saving.value) return
  saving.value = true
  formError.value = ''
  try {
    await api.updateTodo(t.id, { title: form.title, note: form.note, due: due(form.date, form.time) })
    editing.value = false
    await load()
  } catch (e) {
    formError.value = e instanceof ApiError ? e.message : '保存失败'
  } finally {
    saving.value = false
  }
}

async function commitPendingDelete(silent = false) {
  const batch = pendingDelete.value
  if (!batch) return
  clearTimeout(batch.timer)
  pendingDelete.value = null
  try {
    if (batch.mode === 'clear_done') {
      await api.clearDoneTodos()
    } else if (batch.items.length === 1) {
      await api.deleteTodo(batch.items[0].id)
    }
    if (!silent) await load()
  } catch (e) {
    if (!silent) {
      toast(e instanceof ApiError ? e.message : '删除失败', { tone: 'danger' })
      await load()
    }
  }
}

function undoPendingDelete() {
  const batch = pendingDelete.value
  if (!batch) return
  clearTimeout(batch.timer)
  pendingDelete.value = null
}

async function remove() {
  const t = editingItem.value
  if (!t) return
  editing.value = false
  await commitPendingDelete()
  pendingDelete.value = {
    mode: 'one',
    items: [t],
    seq: ++deleteSeq,
    timer: window.setTimeout(() => void commitPendingDelete(), 4500),
  }
}

async function clearDone() {
  const snapshot = [...done.value]
  if (!snapshot.length) return
  await commitPendingDelete()
  pendingDelete.value = {
    mode: 'clear_done',
    items: snapshot,
    seq: ++deleteSeq,
    timer: window.setTimeout(() => void commitPendingDelete(), 4500),
  }
}

function dueText(t: Todo) {
  if (!t.due) return ''
  const [date, time] = t.due.split(' ')
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  const key = (x: Date) => `${x.getFullYear()}-${p(x.getMonth() + 1)}-${p(x.getDate())}`
  const tomorrow = new Date(d.getTime() + 86400000)
  let day = date.startsWith(`${d.getFullYear()}-`) ? date.slice(5) : date
  if (date === key(d)) day = '今天'
  else if (date === key(tomorrow)) day = '明天'
  return time ? `${day} ${time}` : day
}

function overdue(t: Todo) {
  if (!t.due_at || t.done) return false
  const end = new Date(t.due_at).getTime() + (t.all_day ? 86400000 : 0)
  return end < Date.now()
}

function soon(t: Todo) {
  if (!t.due_at || t.done || overdue(t)) return false
  return new Date(t.due_at).getTime() - Date.now() < 86400000
}
</script>

<template>
  <section id="todos" class="ku-tray todo-tray">
    <header class="ku-tray__head head">
      <div class="head__left">
        <span ref="ringEl" class="ring" :class="{ 'is-done': allDone, 'is-pulse': ringPulse }" aria-hidden="true">
          <svg viewBox="0 0 18 18" width="18" height="18" fill="none">
            <defs>
              <linearGradient id="todo-ring-grad" x1="0" y1="0" x2="18" y2="18" gradientUnits="userSpaceOnUse">
                <stop offset="0%" stop-color="#84a86e" />
                <stop offset="100%" stop-color="#5b7a4a" />
              </linearGradient>
            </defs>
            <circle cx="9" cy="9" :r="RING_R" class="ring__bg" stroke-width="2" />
            <template v-if="ringSegments.length">
              <circle
                v-for="seg in ringSegments"
                :key="seg.idx"
                cx="9"
                cy="9"
                :r="RING_R"
                class="ring__seg"
                :class="{ 'is-lit': seg.lit }"
                stroke-width="2"
                stroke-linecap="round"
                :stroke-dasharray="seg.dash"
                :transform="`rotate(${seg.rot} 9 9)`"
              />
            </template>
            <circle
              v-else
              cx="9"
              cy="9"
              :r="RING_R"
              class="ring__fg"
              stroke-width="2"
              stroke-linecap="round"
              :stroke-dasharray="RING_C"
              :stroke-dashoffset="ringOffset"
              transform="rotate(-90 9 9)"
            />
          </svg>
        </span>
        <h2 class="title">待办</h2>
      </div>
      <div v-if="visibleItems.length" class="head__stats">
        <span v-if="allDone" class="head__done-pill">
          <svg width="11" height="11" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <path d="M3.5 8.5 6.5 11.5 12.5 4.5" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
          全部完成
        </span>
        <span class="head__count">
          <RollingNumber :value="completedCount" /> / <RollingNumber :value="visibleItems.length" />
        </span>
      </div>
    </header>
    <div v-if="visibleItems.length" class="head-divider" aria-hidden="true" />

    <div class="ku-tray__card">
      <p class="caption">
        要持续去做的事记在这里，做完打个勾。在聊天里说「帮我记一下要写实验报告」「我还有哪些没做」也行；有截止时间的事快到了还没做完，{{ name }}会来问问你。
      </p>

      <form class="add" @submit.prevent="add">
        <input v-model="quick.title" class="text-input add__title" placeholder="加一件要做的事" maxlength="120" />
        <input v-model="quick.date" class="text-input add__date" type="date" aria-label="截止日期" title="截止日期（可选）" />
        <input v-if="quick.date" v-model="quick.time" class="text-input add__time" type="time" aria-label="截止时间" title="具体时间（不填就是那天之内）" />
        <button type="submit" class="btn btn-primary" :disabled="adding || !quick.title.trim()">{{ adding ? '记下了' : '添加' }}</button>
      </form>

      <Transition name="morph">
        <div v-if="pendingDelete" :key="`undo-${pendingDelete.seq}`" class="undo-bar" role="status">
          <span class="undo-bar__text">
            {{ pendingDelete.mode === 'clear_done' ? `已清理 ${pendingDelete.items.length} 条已完成的待办` : `已删除「${pendingDelete.items[0]?.title ?? '待办'}」` }}
          </span>
          <button type="button" class="undo-bar__btn" @click="undoPendingDelete">撤销</button>
          <button type="button" class="undo-bar__flush" aria-label="立即永久删除" title="立即删除" @click="commitPendingDelete()">
            <Icon name="trash" :size="13" />
          </button>
          <span class="undo-bar__timer" aria-hidden="true" />
        </div>
      </Transition>

      <p v-if="loadError" class="form-flash form-flash--error">{{ loadError }}</p>
      <div v-else-if="!loaded" class="skel" aria-hidden="true">
        <div class="skeleton line" /><div class="skeleton line short" />
      </div>

      <StackedEmptyState
        v-else-if="!visibleItems.length"
        compact
        icon="check"
        tint="accent"
        title="还没有要做的事"
        :description="`在上面记一条，或者直接在聊天里对${name}说一声`"
      />

      <template v-else>
        <TransitionGroup v-if="open.length" tag="ul" name="list" class="list">
          <li
            v-for="t in open"
            :key="t.id"
            class="item"
            :class="{ 'is-settling': t.done && settlingIds.has(t.id) }"
          >
            <button
              type="button"
              class="check"
              :class="{ 'is-on': t.done }"
              :disabled="busy[t.id]"
              :aria-label="t.done ? `已完成：${t.title}` : `完成：${t.title}`"
              @click="toggle(t, $event)"
            >
              <svg viewBox="0 0 18 18" width="18" height="18" fill="none" aria-hidden="true">
                <circle
                  v-if="!t.done"
                  cx="9"
                  cy="9"
                  r="7.5"
                  class="check__dash"
                  stroke-dasharray="2.4 2.1"
                />
                <template v-else>
                  <circle cx="9" cy="9" r="7.5" class="check__burst" />
                  <circle cx="9" cy="9" r="8" class="check__fill" />
                  <path
                    d="M5.2 9.2 7.8 11.8 13 6.4"
                    class="check__tick"
                    stroke="#fff"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    pathLength="1"
                  />
                </template>
              </svg>
            </button>
            <button type="button" class="item__body" @click="openEdit(t)">
              <span class="item__title-wrap">
                <span class="item__title" :class="{ 'is-struck': t.done }">{{ t.title }}</span>
              </span>
              <span v-if="t.due || t.note" class="item__meta">
                <span v-if="t.due" class="item__due" :class="{ 'is-over': overdue(t), 'is-soon': soon(t) }">
                  {{ dueText(t) }}<template v-if="overdue(t)"> · 已过</template>
                </span>
                <span v-if="t.note" class="item__note">{{ t.note }}</span>
              </span>
            </button>
          </li>
        </TransitionGroup>
        <p v-else-if="allDone && !pendingDelete" class="caption alldone">手上的事都清完了</p>

        <div v-if="done.length" class="done-wrap">
          <div class="done-bar">
            <button type="button" class="done-toggle" :aria-expanded="showDone" @click="showDone = !showDone">
              <span>已完成（<RollingNumber :value="done.length" />）</span>
              <Icon name="chevron" :size="14" class="chev" :class="{ 'is-open': showDone }" />
            </button>
            <button type="button" class="btn-link caption" @click="clearDone">全部删掉</button>
          </div>
          <Collapse :open="showDone">
            <TransitionGroup tag="ul" name="list" class="list list--done">
              <li v-for="t in done" :key="t.id" class="item is-done">
                <button
                  type="button"
                  class="check is-on"
                  :disabled="busy[t.id]"
                  :aria-label="`取消完成：${t.title}`"
                  @click="toggle(t, $event)"
                >
                  <svg viewBox="0 0 18 18" width="18" height="18" fill="none" aria-hidden="true">
                    <circle cx="9" cy="9" r="8" class="check__fill" />
                    <path
                      d="M5.2 9.2 7.8 11.8 13 6.4"
                      stroke="#fff"
                      stroke-width="1.8"
                      stroke-linecap="round"
                      stroke-linejoin="round"
                    />
                  </svg>
                </button>
                <button type="button" class="item__body" @click="openEdit(t)">
                  <span class="item__title is-done-static">{{ t.title }}</span>
                  <span v-if="t.note" class="item__meta"><span class="item__note">{{ t.note }}</span></span>
                </button>
              </li>
            </TransitionGroup>
          </Collapse>
        </div>
      </template>
    </div>

    <Modal :open="editing" title="修改待办" @close="editing = false">
      <form class="form" @submit.prevent="save">
        <label class="field">
          <span class="field__label">要做什么</span>
          <input v-model="form.title" class="text-input" maxlength="120" required />
        </label>
        <div class="row">
          <label class="field">
            <span class="field__label">截止日期</span>
            <input v-model="form.date" class="text-input" type="date" />
          </label>
          <label v-if="form.date" class="field">
            <span class="field__label">时间</span>
            <input v-model="form.time" class="text-input" type="time" />
          </label>
        </div>
        <label class="field">
          <span class="field__label">备注</span>
          <textarea v-model="form.note" class="textarea" rows="3" maxlength="500" placeholder="补充说明（可选）" />
        </label>
        <p v-if="formError" class="form-flash form-flash--error">{{ formError }}</p>
        <div class="modal__actions">
          <button type="button" class="btn btn-danger-lite" @click="remove">删除</button>
          <span class="spacer" />
          <button type="button" class="btn btn-ghost" @click="editing = false">取消</button>
          <button type="submit" class="btn btn-primary" :disabled="saving || !form.title.trim()">{{ saving ? '保存中' : '保存' }}</button>
        </div>
      </form>
    </Modal>
  </section>
</template>

<style scoped>
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 36px;
  padding: 2px 12px 6px;
}
.head__left {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  white-space: nowrap;
}
.title {
  margin: 0;
  font-family: var(--font-sans);
  font-size: 14px;
  font-weight: 600;
  color: var(--color-ink);
  letter-spacing: -.01em;
  white-space: nowrap;
}
.head__stats {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 8px;
  white-space: nowrap;
}
.head__done-pill {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 9px;
  border-radius: 9999px;
  background: var(--md-primary-container);
  color: var(--md-on-primary-container);
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
}
.head__count {
  font-size: 12px;
  color: var(--color-muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.head-divider {
  height: 1px;
  margin: 0 10px 6px;
  background: linear-gradient(90deg, rgba(91, 122, 74, .42), rgba(24, 24, 27, .08) 55%, transparent);
}
.ring {
  position: relative;
  display: inline-grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border-radius: 9999px;
  transition: transform 240ms var(--ease-kokonut);
}
.ring.is-pulse {
  transform: scale(1.16);
}
.ring svg {
  display: block;
}
.ring__bg {
  stroke: rgba(24, 24, 27, .12);
}
.ring__fg {
  stroke: url(#todo-ring-grad);
  transition: stroke-dashoffset 420ms var(--ease-kokonut);
}
.ring__seg {
  stroke: rgba(24, 24, 27, .14);
  transition: stroke 260ms ease;
}
.ring__seg.is-lit {
  stroke: var(--color-accent);
}
.ring.is-done .ring__fg,
.ring.is-done .ring__seg {
  stroke: var(--color-accent);
}
.caption {
  margin: 0 0 14px;
  line-height: 1.6;
}
.add {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 14px;
}
.add__title {
  flex: 1 1 200px;
}
.add__date {
  width: 148px;
}
.add__time {
  width: 116px;
}
.list {
  display: grid;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 9px 10px;
  border-radius: 12px;
  transition: background-color 140ms var(--ease-kokonut);
}
.item:hover {
  background: var(--ku-row-hover, rgba(24, 24, 27, .035));
}
.item.is-done {
  opacity: .56;
}
.item.is-done:hover {
  opacity: .84;
}
.check {
  position: relative;
  display: inline-grid;
  place-items: center;
  width: 22px;
  height: 22px;
  flex: 0 0 22px;
  margin-top: 1px;
  padding: 0;
  line-height: 0;
  border: 0;
  border-radius: 9999px;
  background: transparent;
  cursor: pointer;
  transition: transform 140ms var(--ease-kokonut);
}
.check:hover:not(:disabled) {
  transform: scale(1.08);
}
.check:active:not(:disabled) {
  transform: scale(.92);
}
.check svg {
  display: block;
  overflow: visible;
}
.check__dash {
  stroke: #a1a1aa;
  stroke-width: 1.5;
  transition: stroke 160ms ease;
}
.check:hover .check__dash {
  stroke: var(--color-accent);
}
.check__fill {
  fill: var(--color-accent);
}
.check__burst {
  fill: none;
  stroke: var(--color-accent);
  stroke-width: 1.8;
  transform-origin: 9px 9px;
  animation: todo-burst 420ms var(--ease-kokonut) forwards;
}
.check__tick {
  stroke-dasharray: 1;
  stroke-dashoffset: 1;
  animation: todo-tick 280ms var(--ease-kokonut) 60ms forwards;
}
@keyframes todo-burst {
  0% { opacity: .65; transform: scale(.85); }
  100% { opacity: 0; transform: scale(1.9); }
}
@keyframes todo-tick {
  to { stroke-dashoffset: 0; }
}
.item__body {
  display: grid;
  gap: 2px;
  flex: 1;
  min-width: 0;
  padding: 0;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
}
.item__title-wrap {
  min-width: 0;
}
.item__title {
  display: inline;
  color: var(--color-ink);
  font-size: 14px;
  font-weight: 450;
  line-height: 1.5;
  word-break: break-word;
  background-image: linear-gradient(currentColor, currentColor);
  background-position: 0 54%;
  background-repeat: no-repeat;
  background-size: 0% 1px;
  transition: background-size 360ms var(--ease-kokonut) 90ms, color 240ms ease;
}
.item__title.is-struck {
  color: var(--color-muted);
  background-size: 100% 1px;
}
.item__title.is-done-static {
  color: var(--color-ink);
  font-size: 14px;
  line-height: 1.5;
  text-decoration: line-through;
  word-break: break-word;
}
.item__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
  color: var(--color-muted);
}
.item__due.is-soon {
  color: var(--color-accent);
  font-weight: 500;
}
.item__due.is-over {
  color: var(--color-danger);
  font-weight: 500;
}
.item__note {
  max-width: 440px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.alldone {
  margin: 4px 0 8px;
}
.done-wrap {
  margin-top: 12px;
  padding-top: 8px;
  border-top: 1px solid rgba(24, 24, 27, .06);
}
.done-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.done-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 30px;
  padding: 0 8px;
  border-radius: 8px;
  color: var(--color-muted);
  font-size: 12.5px;
  font-weight: 500;
  white-space: nowrap;
  transition: background-color 140ms ease, color 140ms ease;
}
.done-bar :deep(.btn-link) { flex-shrink: 0; white-space: nowrap; }
.done-toggle:hover {
  background: var(--ku-row-hover, rgba(24, 24, 27, .04));
  color: var(--color-ink);
}
.chev {
  transform: rotate(90deg);
  transition: transform 200ms var(--ease-kokonut);
}
.chev.is-open {
  transform: rotate(-90deg);
}
.list--done {
  margin-top: 4px;
}
.skel {
  display: grid;
  gap: 10px;
}
.skel .line {
  height: 16px;
}
.skel .short {
  width: 65%;
}
.form {
  display: grid;
  gap: 14px;
}
.row {
  display: grid;
  grid-template-columns: 1fr 140px;
  gap: 10px;
}
.modal__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
}
.spacer {
  flex: 1;
}
@media (max-width: 520px) {
  .add__date { flex: 1 1 130px; }
  .add__time { width: 110px; }
  .row { grid-template-columns: 1fr; }
}
@media (prefers-reduced-motion: reduce) {
  .ring, .ring__fg, .ring__seg, .item, .check, .check__burst, .check__tick, .item__title, .chev {
    transition: none;
    animation: none;
  }
  .check__tick { stroke-dashoffset: 0; }
}
</style>
