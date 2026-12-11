<script setup lang="ts">
// 待办清单：一件件要持续去做的事，做完打勾；可以有截止时间和备注。在聊天里说「帮我记一下要写实验报告」也会加到这里，
// 有截止时间的快到期还没做完时，布谷会主动问一句。
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api, ApiError, type Todo } from '../api'
import Icon from '../Icon.vue'
import { session } from '../session'
import { launchOrbitDot } from '../spatialMotion'
import { toast } from '../toast'
import Collapse from './Collapse.vue'
import Modal from './Modal.vue'
import RollingNumber from './RollingNumber.vue'

const name = computed(() => session.meta?.name ?? '布谷')
const items = ref<Todo[]>([])
const loaded = ref(false)
const loadError = ref('')
const showDone = ref(false)
const busy = ref<Record<number, boolean>>({})
const ringEl = ref<HTMLElement | null>(null)
const ringPulse = ref(false)
let ringPulseTimer: ReturnType<typeof setTimeout> | undefined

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

const open = computed(() => visibleItems.value.filter((t) => !t.done))
const done = computed(() => visibleItems.value.filter((t) => t.done))
const allDone = computed(() => visibleItems.value.length > 0 && open.value.length === 0)
const RING_R = 10
const RING_C = 2 * Math.PI * RING_R
const ringSegments = computed(() => {
  const total = visibleItems.value.length
  if (total <= 0 || total > 12) return []
  const gap = total === 1 ? 0 : 3.4
  const segLen = Math.max(1.5, (RING_C - gap * total) / total)
  const stepDeg = 360 / total
  const doneCount = done.value.length
  return Array.from({ length: total }, (_, idx) => ({
    idx,
    lit: idx < doneCount,
    dash: `${segLen.toFixed(2)} ${RING_C.toFixed(2)}`,
    rot: (-90 + stepDeg * idx).toFixed(2),
  }))
})
const ringOffset = computed(() => {
  if (!visibleItems.value.length) return RING_C
  return RING_C * (1 - done.value.length / visibleItems.value.length)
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

// 快速添加。
const quick = reactive({ title: '', date: '', time: '' })
const adding = ref(false)

// 编辑框。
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
  target.done = nextDone // 先在界面上响应，失败再改回来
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

// 截止时间：今年的省略年份；今天、明天直接说。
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

// 还剩不到一天。
function soon(t: Todo) {
  if (!t.due_at || t.done || overdue(t)) return false
  const end = new Date(t.due_at).getTime() + (t.all_day ? 86400000 : 0)
  return end - Date.now() < 86400000
}
</script>

<template>
  <section id="todos" class="ku-tray todo-tray">
    <div class="ku-tray__head head">
      <div class="head__title">
        <h2>待办</h2>
        <span v-if="visibleItems.length" class="head__count" :class="{ 'is-complete': allDone }">
          <template v-if="allDone">全部完成（<RollingNumber :value="visibleItems.length" /> 项）</template>
          <template v-else>已完成 <RollingNumber :value="done.length" /> / <RollingNumber :value="visibleItems.length" /> 项</template>
        </span>
      </div>
      <div
        v-if="visibleItems.length"
        ref="ringEl"
        class="ring"
        :class="{ 'is-complete': allDone, 'is-pulse': ringPulse }"
        role="progressbar"
        :aria-valuenow="done.length"
        aria-valuemin="0"
        :aria-valuemax="visibleItems.length"
        :aria-label="`已完成 ${done.length} / ${visibleItems.length} 项待办`"
      >
        <svg viewBox="0 0 26 26" width="26" height="26" aria-hidden="true">
          <template v-if="ringSegments.length">
            <circle
              v-for="seg in ringSegments"
              :key="`track-${seg.idx}`"
              class="ring__seg-bg"
              cx="13"
              cy="13"
              :r="RING_R"
              :stroke-dasharray="seg.dash"
              :transform="`rotate(${seg.rot} 13 13)`"
            />
            <circle
              v-for="seg in ringSegments"
              :key="`fill-${seg.idx}`"
              class="ring__seg-fg"
              :class="{ 'is-lit': seg.lit }"
              cx="13"
              cy="13"
              :r="RING_R"
              :stroke-dasharray="seg.dash"
              :transform="`rotate(${seg.rot} 13 13)`"
            />
          </template>
          <template v-else>
            <circle class="ring__bg" cx="13" cy="13" :r="RING_R" />
            <circle
              class="ring__fg"
              cx="13"
              cy="13"
              :r="RING_R"
              :stroke-dasharray="RING_C"
              :stroke-dashoffset="ringOffset"
            />
          </template>
          <path class="ring__check" d="M8.8 13.3l2.8 2.8 5.6-6.2" />
        </svg>
      </div>
    </div>

    <div class="ku-tray__card">
      <p class="caption intro">
        要持续去做的事记在这里，做完打个勾。在聊天里说「帮我记一下要写大物实验报告」「我还有哪些没做」也行；有截止时间的事快到了还没做完，{{ name }}会来问问你。
      </p>

      <form class="quick" @submit.prevent="add">
        <input v-model="quick.title" class="text-input quick__title" placeholder="加一件要做的事" maxlength="100" aria-label="要做的事" />
        <input v-model="quick.date" class="text-input quick__date" type="date" aria-label="截止日期（可选）" />
        <input v-if="quick.date" v-model="quick.time" class="text-input quick__time" type="time" aria-label="截止时间（可选）" />
        <button class="btn btn-primary btn-sm" :disabled="!quick.title.trim() || adding">添加</button>
      </form>

      <Transition name="pop">
        <div v-if="pendingDelete" :key="pendingDelete.seq" class="undo-bar todo-undo" role="status">
          <span class="undo-bar__text">
            已删除
            <template v-if="pendingDelete.mode === 'one'">「{{ pendingDelete.items[0]?.title }}」</template>
            <template v-else><RollingNumber :value="pendingDelete.items.length" /> 项已完成的待办</template>
          </span>
          <button type="button" class="undo-bar__btn" @click="undoPendingDelete">撤销</button>
          <button type="button" class="undo-bar__flush" aria-label="立即永久删除" title="立即删除" @click="commitPendingDelete()">
            <Icon name="trash" :size="14" />
          </button>
          <span class="undo-bar__timer" aria-hidden="true" />
        </div>
      </Transition>

      <p v-if="loadError" class="form-flash form-flash--error">{{ loadError }}</p>
      <TransitionGroup v-if="open.length" tag="ul" name="list" class="todo-list">
        <li v-for="t in open" :key="t.id" class="todo">
          <button type="button" class="check" role="checkbox" :aria-checked="t.done" :aria-label="`完成「${t.title}」`" @click="toggle(t, $event)">
            <svg v-if="t.done" viewBox="0 0 16 16" aria-hidden="true"><path class="ku-draw-check" d="M3.5 8.5l3 3 6-7" /></svg>
          </button>
          <button type="button" class="todo__main" @click="openEdit(t)">
            <span class="todo__title">{{ t.title }}</span>
            <span v-if="t.due || t.note" class="caption todo__meta">
              <span v-if="t.due" class="due" :class="{ 'is-overdue': overdue(t), 'is-soon': soon(t) }">{{ overdue(t) ? '已过期 · ' : '' }}{{ dueText(t) }}</span>
              <span v-if="t.note" class="note">{{ t.note }}</span>
            </span>
          </button>
        </li>
      </TransitionGroup>
      <p v-else-if="loaded && !loadError" class="caption empty">{{ done.length ? '都做完了' : '还没有待办' }}</p>

      <div v-if="done.length" class="done">
        <div class="done__head">
          <button type="button" class="caption done__toggle" :aria-expanded="showDone" @click="showDone = !showDone">
            <span>{{ showDone ? '收起' : '查看' }}做完的（<RollingNumber :value="done.length" />）</span>
            <Icon name="chevron" :size="12" class="done__chev" :class="{ 'is-open': showDone }" />
          </button>
          <button v-if="showDone" type="button" class="link caption" @click="clearDone">全部删掉</button>
        </div>
        <Collapse :open="showDone">
          <TransitionGroup tag="ul" name="list" class="todo-list">
            <li v-for="t in done" :key="t.id" class="todo is-done">
              <button type="button" class="check is-on" role="checkbox" :aria-checked="true" :aria-label="`取消完成「${t.title}」`" @click="toggle(t, $event)">
                <svg viewBox="0 0 16 16" aria-hidden="true"><path class="ku-draw-check" d="M3.5 8.5l3 3 6-7" /></svg>
              </button>
              <button type="button" class="todo__main" @click="openEdit(t)">
                <span class="todo__title">{{ t.title }}</span>
              </button>
            </li>
          </TransitionGroup>
        </Collapse>
      </div>
    </div>

    <Modal :open="editing" title="修改待办" @close="editing = false">
      <form @submit.prevent="save">
        <label class="field">
          <span class="field__label">要做的事</span>
          <input v-model="form.title" class="text-input" maxlength="100" />
        </label>
        <div class="field">
          <span class="field__label">截止时间（可以不填，也可以只填日期）</span>
          <div class="inline">
            <input v-model="form.date" class="text-input" type="date" aria-label="截止日期" />
            <input v-model="form.time" class="text-input" type="time" :disabled="!form.date" aria-label="截止时间" />
            <button v-if="form.date" type="button" class="btn btn-ghost btn-sm" @click="form.date = ''; form.time = ''">清除</button>
          </div>
        </div>
        <label class="field">
          <span class="field__label">备注</span>
          <textarea v-model="form.note" class="textarea" rows="4" maxlength="2000" placeholder="要求、地点、链接……" />
        </label>
        <p v-if="formError" class="form-flash form-flash--error">{{ formError }}</p>
        <div class="modal-actions">
          <button type="button" class="btn btn-danger-lite delete" @click="remove">删除</button>
          <button type="button" class="btn btn-ghost" @click="editing = false">取消</button>
          <button type="submit" class="btn btn-primary" :disabled="saving || !form.title.trim()">{{ saving ? '保存中' : '保存' }}</button>
        </div>
      </form>
    </Modal>
  </section>
</template>

<style scoped>
.head { min-height: 38px; padding: 2px 12px 4px; }
.head__title { display: flex; align-items: baseline; flex-wrap: wrap; gap: 6px 10px; min-width: 0; }
.head h2 { margin: 0; font-family: var(--font-sans); font-size: 14px; font-weight: 600; color: var(--color-ink); letter-spacing: -.01em; }
.head__count { font-size: 12px; color: var(--color-muted); transition: color .2s ease; }
.head__count.is-complete { color: var(--color-accent-active); font-weight: 500; }
.ring {
  flex: 0 0 24px; width: 24px; height: 24px; display: grid; place-items: center;
  border-radius: 50%; transition: background-color 260ms var(--ease-kokonut), transform 260ms var(--ease-kokonut);
}
.ring.is-complete { background: var(--color-accent); transform: scale(1.06); }
.ring.is-pulse { animation: ring-pulse 280ms var(--ease-kokonut); }
@keyframes ring-pulse {
  0% { transform: scale(1); }
  45% { transform: scale(1.18); }
  100% { transform: scale(1); }
}
.ring svg { display: block; overflow: visible; }
.ring__bg,
.ring__seg-bg { fill: none; stroke: rgba(0, 0, 0, .1); stroke-width: 2.2; stroke-linecap: round; }
.ring__fg {
  fill: none; stroke: var(--color-accent); stroke-width: 2.4; stroke-linecap: round;
  transform: rotate(-90deg); transform-origin: 13px 13px;
  transition: stroke-dashoffset 380ms var(--ease-kokonut), opacity 200ms ease;
}
.ring__seg-fg {
  fill: none; stroke: var(--color-accent); stroke-width: 2.5; stroke-linecap: round;
  opacity: 0; transition: opacity 240ms var(--ease-kokonut), stroke-width 240ms var(--ease-kokonut);
}
.ring__seg-fg.is-lit { opacity: 1; }
.ring.is-complete .ring__bg,
.ring.is-complete .ring__fg,
.ring.is-complete .ring__seg-bg,
.ring.is-complete .ring__seg-fg { opacity: 0; }
.ring__check {
  fill: none; stroke: #fff; stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round;
  stroke-dasharray: 18; stroke-dashoffset: 18; opacity: 0;
  transition: stroke-dashoffset 320ms var(--ease-kokonut) 60ms, opacity 160ms ease 50ms;
}
.ring.is-complete .ring__check { stroke-dashoffset: 0; opacity: 1; }
.todo-undo { margin: 12px 0 2px; }
.intro { margin: 0 0 14px; line-height: 1.6; }
.quick { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
.quick__title { flex: 1 1 200px; min-width: 0; }
.quick__date { flex: 0 0 148px; }
.quick__time { flex: 0 0 108px; }
.quick .btn { min-height: 38px; padding: 0 18px; }
.todo-list { display: grid; gap: 2px; margin: 12px 0 0; padding: 0; list-style: none; }
.todo {
  display: flex; align-items: flex-start; gap: 11px; padding: 9px 10px;
  border-radius: 12px;
  transition: background-color 150ms var(--ease-kokonut), opacity 180ms ease;
}
.todo:hover { background: var(--ku-row-hover); }
.check {
  flex-shrink: 0; display: grid; place-items: center; width: 19px; height: 19px; margin-top: 2px;
  border: 1.5px solid rgba(0, 0, 0, .2); border-radius: 50%; background: #ffffff;
  transition: background-color 160ms var(--ease-kokonut), border-color 160ms ease, transform 160ms var(--ease-kokonut);
}
.check:hover { border-color: var(--color-accent); transform: scale(1.06); }
.check:active { transform: scale(0.92); }
.check.is-on, .check[aria-checked='true'] { border-color: var(--color-accent); background: var(--color-accent); transform: scale(1); }
.check svg { width: 12px; height: 12px; fill: none; stroke: #fff; stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round; }
.todo__main { flex: 1; min-width: 0; display: grid; gap: 2px; padding: 0; border: 0; background: none; text-align: left; cursor: pointer; }
.todo__title { color: var(--color-ink); font-size: 13.5px; font-weight: 500; line-height: 1.48; overflow-wrap: anywhere; }
.todo__meta { display: flex; gap: 8px; min-width: 0; }
.due { flex-shrink: 0; font-variant-numeric: tabular-nums; }
.due.is-soon { color: var(--color-accent-active); font-weight: 500; }
.due.is-overdue { color: var(--color-danger); font-weight: 500; }
.note { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.is-done .todo__title { color: var(--color-muted); text-decoration: line-through; }
.empty { margin: 14px 0 2px; }
.done { margin-top: 12px; padding-top: 12px; border-top: 1px solid rgba(0, 0, 0, .06); }
.done__head { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
.done__toggle { display: inline-flex; align-items: center; gap: 4px; padding: 2px 4px; border-radius: 8px; transition: color 150ms ease, background-color 150ms ease; }
.done__toggle:hover { color: var(--color-ink); background: var(--ku-row-hover); }
.done__chev { transition: transform 220ms var(--ease-kokonut); color: var(--color-muted); }
.done__chev.is-open { transform: rotate(90deg); }
.link { padding: 0; text-decoration: underline; text-underline-offset: 3px; }
.btn-sm { min-height: 30px; padding: 0 12px; }
.inline { display: flex; gap: 8px; align-items: center; }
.inline .text-input { flex: 1; min-width: 0; }
.modal-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 10px; }
.delete { margin-right: auto; }
@media (max-width: 560px) {
  .quick__date { flex: 1 1 140px; }
}
</style>
