<script setup lang="ts">
// 记忆档案与心情（1:1 复刻 kokonutui/ai-memory）：
// Kokonut 双层嵌套托盘 + 书签头与 Rolling 计数 + 悬停圆形删除按钮 + 5 秒暗色悬浮 Undo 撤销条（5 秒内随时恢复，超时或离开页面再落库删除）。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError, type Memory } from '../api'
import EmotionPanel from '../components/EmotionPanel.vue'
import RollingNumber from '../components/RollingNumber.vue'
import StackedEmptyState from '../components/StackedEmptyState.vue'
import TopBlur from '../components/TopBlur.vue'
import { dateTime } from '../format'
import Icon from '../Icon.vue'
import { memoriesUnlocked, setMemoriesUnlocked } from '../memoryLock'
import { session } from '../session'
import { toast } from '../toast'

const PAGE = 30
const memories = ref<Memory[]>([])
const total = ref(0)
const page = ref(0)
const type = ref('')
const source = ref('')
const q = ref('')
const loading = ref(false)
const error = ref('')
const tab = ref<'emotion' | 'memory'>('emotion')

interface PendingMemDelete {
  item: Memory
  index: number
  timer: number
  seq: number
}
const pendingUndo = ref<PendingMemDelete | null>(null)
let undoSeq = 0

const typeOptions = [
  { v: '', l: '全部' },
  { v: 'semantic', l: '事实' },
  { v: 'episodic', l: '事件' },
]
const sourceOptions = [
  { v: '', l: '全部' },
  { v: 'stated', l: '你说过' },
  { v: 'inferred', l: '推测' },
]

const pages = computed(() => Math.max(1, Math.ceil(total.value / PAGE)))
const name = computed(() => session.meta?.name ?? '布谷')

async function commitPendingUndo(silent = false) {
  const p = pendingUndo.value
  if (!p) return
  clearTimeout(p.timer)
  pendingUndo.value = null
  try {
    await api.deleteMemory(p.item.id)
  } catch (e) {
    if (!silent) {
      const next = [...memories.value]
      next.splice(Math.min(p.index, next.length), 0, p.item)
      memories.value = next
      total.value += 1
      error.value = e instanceof ApiError ? e.message : '删除失败'
    }
  }
}

function undoDelete() {
  const p = pendingUndo.value
  if (!p) return
  clearTimeout(p.timer)
  pendingUndo.value = null
  const next = [...memories.value]
  next.splice(Math.min(p.index, next.length), 0, p.item)
  memories.value = next
  total.value += 1
}

async function load() {
  await commitPendingUndo(true)
  loading.value = true
  error.value = ''
  try {
    const r = await api.memories({ type: type.value, source: source.value, q: q.value, limit: PAGE, offset: page.value * PAGE })
    memories.value = r.memories
    total.value = r.total
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : '加载失败'
  } finally {
    loading.value = false
  }
}

let timer: ReturnType<typeof setTimeout> | undefined
watch([type, source], () => {
  page.value = 0
  load()
})
watch(q, () => {
  clearTimeout(timer)
  timer = setTimeout(() => {
    page.value = 0
    load()
  }, 300)
})
watch(page, load)

async function remove(id: number) {
  const idx = memories.value.findIndex((m) => m.id === id)
  if (idx < 0) return
  await commitPendingUndo()
  const [item] = memories.value.splice(idx, 1)
  total.value = Math.max(0, total.value - 1)
  pendingUndo.value = {
    item,
    index: idx,
    seq: ++undoSeq,
    timer: window.setTimeout(() => void commitPendingUndo(), 5000),
  }
}

const router = useRouter()

function hideAgain() {
  setMemoriesUnlocked(false)
  toast(`大脑皮层合上了。${name.value}的记忆和心情都还在，只是不再摊开给你看`)
  router.push('/')
}

function flushOnPageHide() {
  void commitPendingUndo(true)
}

onMounted(() => {
  if (memoriesUnlocked.value) load()
  else router.replace('/settings#memory')
  window.addEventListener('pagehide', flushOnPageHide)
})

onBeforeUnmount(() => {
  clearTimeout(timer)
  window.removeEventListener('pagehide', flushOnPageHide)
  void commitPendingUndo(true)
})
</script>

<template>
  <main class="main">
    <header class="topbar">
      <TopBlur />
      <div class="topbar__titles">
        <h1>{{ name }}的大脑皮层</h1>
      </div>
      <div class="head-actions">
        <button class="btn btn-ghost" @click="hideAgain">重新藏起来</button>
      </div>
    </header>

    <div class="page">
      <div class="page__inner memories-wrap">
        <div class="type-switch tabs" role="tablist" aria-label="大脑皮层">
          <button type="button" role="tab" :aria-selected="tab === 'emotion'" :class="{ 'is-active': tab === 'emotion' }" @click="tab = 'emotion'">心情</button>
          <button type="button" role="tab" :aria-selected="tab === 'memory'" :class="{ 'is-active': tab === 'memory' }" @click="tab = 'memory'">记忆 · <RollingNumber :value="total" /></button>
        </div>
        <EmotionPanel v-if="tab === 'emotion'" />
        <template v-else>
          <p class="muted intro">
            {{ name }}从聊天里记下的事都在这里。「你说过」是你亲口提到的，「推测」是{{ name }}自己的判断，可能不准。删除后有 5 秒可以撤销。
          </p>

          <div class="filters">
            <input v-model="q" class="text-input search" placeholder="搜索记忆" aria-label="搜索记忆" />
            <div class="type-switch" role="group" aria-label="类型">
              <button v-for="o in typeOptions" :key="o.v" type="button" :class="{ 'is-active': type === o.v }" @click="type = o.v">{{ o.l }}</button>
            </div>
            <div class="type-switch" role="group" aria-label="来源">
              <button v-for="o in sourceOptions" :key="o.v" type="button" :class="{ 'is-active': source === o.v }" @click="source = o.v">{{ o.l }}</button>
            </div>
          </div>

          <p v-if="error" class="form-flash form-flash--error">{{ error }}</p>

          <section class="ku-tray mem-tray">
            <header class="ku-tray__head mem-tray__head">
              <span class="mem-tray__brand">
                <span class="mem-tray__mark" aria-hidden="true">
                  <svg width="14" height="14" viewBox="0 0 16 16" fill="none">
                    <path d="M4 2.5h8a1 1 0 0 1 1 1v10.2l-5-3.1-5 3.1V3.5a1 1 0 0 1 1-1z" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" />
                  </svg>
                </span>
                <strong>已记住的片段</strong>
              </span>
              <span class="mem-tray__count">共 <RollingNumber :value="total" /> 条</span>
            </header>

            <div class="ku-tray__card mem-tray__card">
              <div v-if="loading" class="mem-skel" aria-hidden="true">
                <div class="skeleton line" /><div class="skeleton line short" />
              </div>
              <StackedEmptyState
                v-else-if="!memories.length"
                icon="brain"
                tint="violet"
                :title="q || type || source ? '没有符合条件的记忆' : '还没有记下相关记忆'"
                :description="q || type || source ? '换个关键词或筛选条件试试' : `和${name}多聊几句日常偏好、经历与习惯，重要信息会沉淀在这里`"
              />
              <TransitionGroup v-else tag="div" name="list" class="records">
                <article v-for="m in memories" :key="m.id" class="record">
                  <div class="record__main">
                    <p class="content">{{ m.content }}</p>
                    <div class="facts">
                      <span class="badge-pill" :class="{ 'is-stated': m.source === 'stated' }">{{ m.source === 'stated' ? '你说过' : '推测' }}</span>
                      <span class="badge-pill">{{ m.type === 'semantic' ? '事实' : '事件' }}</span>
                      <span class="caption">重要性 {{ m.importance }} · {{ dateTime(m.created_at) }}<template v-if="m.access_count"> · 想起 {{ m.access_count }} 次</template></span>
                    </div>
                  </div>
                  <button
                    type="button"
                    class="record__del"
                    aria-label="删除这条记忆"
                    title="删除（5 秒内可撤销）"
                    @click="remove(m.id)"
                  >
                    <Icon name="trash" :size="14" />
                  </button>
                </article>
              </TransitionGroup>
            </div>
          </section>

          <Transition name="mem-undo">
            <div v-if="pendingUndo" :key="pendingUndo.seq" class="mem-undo" role="status">
              <span class="mem-undo__dot" aria-hidden="true" />
              <span class="mem-undo__text">已移除「{{ pendingUndo.item.content.slice(0, 18) }}{{ pendingUndo.item.content.length > 18 ? '…' : '' }}」</span>
              <button type="button" class="mem-undo__btn" @click="undoDelete">撤销</button>
              <button type="button" class="mem-undo__close" aria-label="立即彻底删除" title="立即彻底删除" @click="commitPendingUndo()">
                <Icon name="x" :size="13" />
              </button>
              <span class="mem-undo__bar" aria-hidden="true" />
            </div>
          </Transition>

          <div v-if="pages > 1" class="pager">
            <button class="btn" :disabled="page === 0" @click="page--">上一页</button>
            <span class="caption">{{ page + 1 }} / {{ pages }}</span>
            <button class="btn" :disabled="page + 1 >= pages" @click="page++">下一页</button>
          </div>
        </template>
      </div>
    </div>
  </main>
</template>

<style scoped>
.memories-wrap { max-width: 1080px; padding-bottom: 64px; }
.head-actions { display: flex; align-items: center; gap: 8px; }
@media (max-width: 767px) { .head-actions .chip-meta { display: none; } }
.tabs { max-width: 280px; margin-bottom: 22px; }
.intro { margin: 0 0 20px; font-size: 14.5px; line-height: 1.7; }
.filters { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: 10px; margin-bottom: 20px; align-items: center; }
.filters .search {
  border: 0; border-radius: 9999px; padding-left: 16px; padding-right: 16px;
  background: var(--md-surface-container-high);
  transition: background-color var(--motion-fast) var(--md-ease), box-shadow var(--motion-fast) var(--md-ease);
}
.filters .search:focus { background: var(--md-surface-container-lowest); box-shadow: var(--md-elev-1); }
.filters .type-switch { min-width: 220px; }
@media (max-width: 820px) {
  .filters { grid-template-columns: 1fr; }
  .filters .type-switch { min-width: 0; }
}
.mem-tray__head { min-height: 36px; padding: 4px 12px 6px; }
.mem-tray__brand { display: inline-flex; align-items: center; gap: 8px; font-size: 13.5px; color: var(--color-ink); white-space: nowrap; }
.mem-tray__mark {
  display: inline-grid; place-items: center; flex-shrink: 0; width: 24px; height: 24px; border-radius: 7px;
  background: #ffffff; color: #7c3aed; box-shadow: 0 1px 2px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .05);
}
.mem-tray__count { flex-shrink: 0; font-size: 12px; color: var(--color-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
.mem-tray__card { padding: 6px; overflow: hidden; }
.mem-skel { display: grid; gap: 10px; padding: 18px; }
.mem-skel .line { height: 18px; }
.mem-skel .short { width: 60%; }
.records { display: grid; gap: 2px; }
.record {
  display: flex; align-items: flex-start; gap: 12px;
  padding: 14px 16px; border-radius: 14px;
  transition: background-color 140ms var(--ease-kokonut);
}
.record:hover { background: var(--ku-row-hover, rgba(24, 24, 27, .035)); }
.record__main { flex: 1; min-width: 0; }
.content { margin: 0 0 8px; font-size: 15px; line-height: 1.68; color: var(--color-ink); overflow-wrap: anywhere; }
.facts { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.badge-pill.is-stated { background: var(--md-primary-container); color: var(--md-on-primary-container); }
.record__del {
  display: inline-grid; place-items: center; flex: 0 0 30px; width: 30px; height: 30px;
  border-radius: 9999px; color: var(--color-muted); opacity: 0;
  transition: opacity 140ms ease, background-color 140ms ease, color 140ms ease, transform 140ms var(--ease-kokonut);
}
.record:hover .record__del,
.record:focus-within .record__del { opacity: 1; }
.record__del:hover { background: #fff1f2; color: var(--color-danger); }
.record__del:active { transform: scale(.92); }
@media (hover: none) { .record__del { opacity: .78; } }
/* 5 秒暗色悬浮 Undo 条 */
.mem-undo {
  position: fixed; left: 50%; bottom: calc(22px + env(safe-area-inset-bottom)); z-index: 50;
  transform: translateX(-50%);
  display: inline-flex; align-items: center; gap: 10px; max-width: calc(100vw - 28px);
  height: 44px; padding: 0 10px 0 14px; overflow: hidden;
  border-radius: 9999px; background: #18181b; color: #fafafa;
  box-shadow: 0 12px 30px rgba(0, 0, 0, .22), 0 0 0 1px rgba(255, 255, 255, .1);
  font-size: 13px;
}
.mem-undo__dot { width: 6px; height: 6px; border-radius: 9999px; background: #a78bfa; flex-shrink: 0; }
.mem-undo__text { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mem-undo__btn {
  flex-shrink: 0; height: 28px; padding: 0 12px; border-radius: 9999px;
  background: rgba(255, 255, 255, .14); color: #ffffff; font-size: 12.5px; font-weight: 600; white-space: nowrap;
  transition: background-color 140ms ease;
}
.mem-undo__btn:hover { background: rgba(255, 255, 255, .24); }
.mem-undo__close {
  display: inline-grid; place-items: center; flex-shrink: 0; width: 26px; height: 26px;
  border-radius: 9999px; color: #a1a1aa;
  transition: color 140ms ease, background-color 140ms ease;
}
.mem-undo__close:hover { color: #ffffff; background: rgba(255, 255, 255, .1); }
.mem-undo__bar {
  position: absolute; left: 14px; right: 14px; bottom: 0; height: 2px; border-radius: 9999px;
  background: rgba(167, 139, 250, .85); transform-origin: left center;
  animation: mem-undo-shrink 5s linear forwards;
}
@keyframes mem-undo-shrink {
  from { transform: scaleX(1); }
  to { transform: scaleX(0); }
}
.mem-undo-enter-active, .mem-undo-leave-active {
  transition: opacity 200ms var(--ease-kokonut), transform 200ms var(--ease-kokonut), filter 200ms var(--ease-kokonut);
}
.mem-undo-enter-from, .mem-undo-leave-to {
  opacity: 0; transform: translate(-50%, 10px); filter: blur(3px);
}
.pager { display: flex; justify-content: center; align-items: center; gap: 14px; margin-top: 22px; }
@media (max-width: 767px) {
  .record { padding: 12px 12px; }
}
@media (prefers-reduced-motion: reduce) {
  .record, .record__del, .mem-undo-enter-active, .mem-undo-leave-active { transition: none; }
  .mem-undo__bar { animation: none; }
}
</style>
