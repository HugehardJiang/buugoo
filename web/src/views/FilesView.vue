<script setup lang="ts">
// 文件管理：聊天中上传的图片与文档、布谷运行代码生成的图片。可以多选删除、全选，或一键删除 7 天前的全部文件。
// 空间用满后不能再上传文件，删除一些文件即可恢复。
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError, type FileItem, type Usage } from '../api'
import { blobURL, download, forget } from '../blobs'
import Icon from '../Icon.vue'
import Modal from '../components/Modal.vue'
import RollingNumber from '../components/RollingNumber.vue'
import StackedEmptyState from '../components/StackedEmptyState.vue'
import TopBlur from '../components/TopBlur.vue'
import { dateTime, formatSize } from '../format'
import { openLightbox } from '../lightbox'
import { session } from '../session'
import { toast } from '../toast'

const PAGE = 60
const OLD_DAYS = 7

const router = useRouter()
const name = computed(() => session.meta?.name ?? '布谷')
const kind = ref<'' | 'image' | 'document'>('')
const files = ref<FileItem[]>([])
const total = ref(0)
const usage = ref<Usage | null>(null)
const loading = ref(true)
const loadingMore = ref(false)
const error = ref('')
const selected = ref<Set<number>>(new Set())
const confirm = ref<'selected' | 'old' | null>(null)
const deleting = ref(false)
const thumbs = ref<Record<number, string>>({})

interface PendingFilesDelete {
  ids: number[]
  timer: number
  seq: number
}
const pendingDelete = ref<PendingFilesDelete | null>(null)
let pendingSeq = 0

const pendingSet = computed(() => new Set(pendingDelete.value?.ids ?? []))
const visibleFiles = computed(() => files.value.filter((f) => !pendingSet.value.has(f.id)))
const displayedTotal = computed(() => Math.max(0, total.value - (pendingDelete.value?.ids.length ?? 0)))

const hasMore = computed(() => files.value.length < total.value)
const allSelected = computed(() => visibleFiles.value.length > 0 && visibleFiles.value.every((f) => selected.value.has(f.id)))
const someSelected = computed(() => selected.value.size > 0 && !allSelected.value)
const selectedBytes = computed(() => visibleFiles.value.reduce((n, f) => (selected.value.has(f.id) ? n + f.size : n), 0))
const percent = computed(() => {
  const u = usage.value
  if (!u || !u.quota_bytes) return 0
  return Math.min(100, (u.used_bytes / u.quota_bytes) * 100)
})
const level = computed(() => (usage.value?.full ? 'full' : percent.value >= 80 ? 'warn' : 'ok'))

// 4x4 Bayer 有序抖动空闲纹理 + 用户上传/工作区双段占比
const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5]
const FREE_DITHER = (() => {
  let rects = ''
  const on = Math.round(0.25 * 16)
  for (let y = 0; y < 4; y++) {
    for (let x = 0; x < 4; x++) {
      if (BAYER[y * 4 + x] < on) rects += `<rect x="${x}" y="${y}" width="1" height="1" fill="white"/>`
    }
  }
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4" shape-rendering="crispEdges">${rects}</svg>`
  const url = `url("data:image/svg+xml;utf8,${encodeURIComponent(svg)}")`
  return {
    maskImage: url,
    WebkitMaskImage: url,
    maskRepeat: 'repeat',
    WebkitMaskRepeat: 'repeat',
    maskSize: '8px 8px',
    WebkitMaskSize: '8px 8px',
  }
})()

const userPct = computed(() => {
  const u = usage.value
  if (!u || !u.quota_bytes) return 0
  const userBytes = Math.max(0, u.used_bytes - (u.workspace_bytes ?? 0))
  return Math.min(100, (userBytes / u.quota_bytes) * 100)
})
const wsPct = computed(() => {
  const u = usage.value
  if (!u || !u.quota_bytes) return 0
  const wsBytes = Math.max(0, u.workspace_bytes ?? 0)
  return Math.min(100 - userPct.value, (wsBytes / u.quota_bytes) * 100)
})

function fail(e: unknown, fallback: string) {
  return e instanceof ApiError ? e.message : fallback
}

// 缩略图进入可视区域时才加载。
let observer: IntersectionObserver | null = null
const pendingThumbs = new Map<Element, number>()
function observeThumb(el: unknown, id: number) {
  if (!(el instanceof Element) || thumbs.value[id]) return
  if (!observer) {
    observer = new IntersectionObserver(
      (entries) => {
        for (const en of entries) {
          if (!en.isIntersecting) continue
          const fid = pendingThumbs.get(en.target)
          observer?.unobserve(en.target)
          pendingThumbs.delete(en.target)
          if (fid) blobURL(fid).then((u) => (thumbs.value = { ...thumbs.value, [fid]: u })).catch(() => {})
        }
      },
      { rootMargin: '200px' },
    )
  }
  if (!pendingThumbs.has(el)) {
    pendingThumbs.set(el, id)
    observer.observe(el)
  }
}
function flushOnPageHide() {
  void commitPendingDelete(true)
}

onBeforeUnmount(() => {
  observer?.disconnect()
  window.removeEventListener('pagehide', flushOnPageHide)
  void commitPendingDelete(true)
})

async function load(reset = true) {
  if (reset) {
    await commitPendingDelete(true)
    loading.value = true
    error.value = ''
  } else loadingMore.value = true
  try {
    const r = await api.files({ kind: kind.value, limit: PAGE, offset: reset ? 0 : files.value.length })
    files.value = reset ? r.files : [...files.value, ...r.files.filter((f) => !files.value.some((x) => x.id === f.id))]
    total.value = r.total
    usage.value = r.usage
    if (reset) selected.value = new Set()
  } catch (e) {
    error.value = fail(e, '加载失败')
  } finally {
    loading.value = false
    loadingMore.value = false
  }
}

function setKind(k: typeof kind.value) {
  if (kind.value === k) return
  kind.value = k
  load()
}

function toggle(id: number) {
  const s = new Set(selected.value)
  if (s.has(id)) s.delete(id)
  else s.add(id)
  selected.value = s
}

function toggleAll() {
  selected.value = allSelected.value ? new Set() : new Set(visibleFiles.value.map((f) => f.id))
}

async function commitPendingDelete(silent = false) {
  const batch = pendingDelete.value
  if (!batch) return
  clearTimeout(batch.timer)
  pendingDelete.value = null
  const before = usage.value?.used_bytes ?? 0
  try {
    const r = await api.deleteFiles({ ids: batch.ids })
    usage.value = r.usage
    const idSet = new Set(batch.ids)
    for (const id of batch.ids) forget(id)
    files.value = files.value.filter((f) => !idSet.has(f.id))
    total.value = Math.max(0, total.value - r.deleted)
    if (!silent) {
      const freed = Math.max(0, before - r.usage.used_bytes)
      if (freed) toast(`已永久释放 ${formatSize(freed)}`)
    }
  } catch (e) {
    if (!silent) {
      toast(fail(e, '删除失败'), { tone: 'danger' })
    }
  }
}

function undoPendingDelete() {
  const batch = pendingDelete.value
  if (!batch) return
  clearTimeout(batch.timer)
  pendingDelete.value = null
}

async function stageDeleteSelected() {
  const ids = [...selected.value]
  if (!ids.length) return
  selected.value = new Set()
  await commitPendingDelete(true)
  pendingDelete.value = {
    ids,
    seq: ++pendingSeq,
    timer: window.setTimeout(() => void commitPendingDelete(), 4500),
  }
}

function open(f: FileItem) {
  if (f.kind === 'image') openLightbox(f.id, f.filename)
  else download(f.id, f.filename).catch(() => toast('下载失败'))
}

function goConversation(f: FileItem) {
  if (f.conversation_id) router.push({ path: '/', query: { c: String(f.conversation_id) } })
}

async function doDelete() {
  if (!confirm.value) return
  deleting.value = true
  const which = confirm.value
  const before = usage.value?.used_bytes ?? 0
  try {
    const r =
      which === 'selected'
        ? await api.deleteFiles({ ids: [...selected.value] })
        : await api.deleteFiles({ older_than_days: OLD_DAYS })
    usage.value = r.usage
    confirm.value = null
    const freed = Math.max(0, before - r.usage.used_bytes)
    toast(r.deleted ? `删除了 ${r.deleted} 个文件${freed ? `，腾出 ${formatSize(freed)}` : ''}` : `没有 ${OLD_DAYS} 天前的文件`)
    if (which === 'selected') {
      for (const id of selected.value) forget(id)
      files.value = files.value.filter((f) => !selected.value.has(f.id))
      total.value = Math.max(0, total.value - r.deleted)
      selected.value = new Set()
    } else {
      await load()
    }
  } catch (e) {
    toast(fail(e, '删除失败'))
  } finally {
    deleting.value = false
  }
}

// 今年的文件不显示年份，卡片窄时也放得下。
function shortDate(iso: string) {
  const d = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  const md = `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
  return d.getFullYear() === new Date().getFullYear() ? md : `${d.getFullYear()}-${md}`
}

function sourceLabel(f: FileItem) {
  return f.source === 'generated' ? '代码生成' : '上传'
}

function ext(f: FileItem) {
  const i = f.filename.lastIndexOf('.')
  return i > 0 ? f.filename.slice(i + 1).toUpperCase().slice(0, 5) : 'FILE'
}

onMounted(() => {
  window.addEventListener('pagehide', flushOnPageHide)
  load()
})
</script>

<template>
  <main class="main">
    <header class="topbar">
      <TopBlur />
      <div class="topbar__titles">
        <h1>文件</h1>
      </div>
    </header>

    <div class="page">
      <div class="page__inner wide">
        <section v-if="usage" class="ku-tray usage-tray" :class="`is-${level}`">
          <div class="ku-tray__card usage">
            <div class="usage__head">
              <div>
                <p class="usage__label">文件空间</p>
                <p class="usage__value">
                  {{ formatSize(usage.used_bytes) }}
                  <span v-if="usage.quota_bytes" class="muted">/ {{ formatSize(usage.quota_bytes) }}</span>
                  <span v-else class="muted">· 不限空间</span>
                </p>
              </div>
              <button class="btn btn-danger-lite" :disabled="loading || !total" @click="confirm = 'old'">
                <Icon name="trash" :size="15" />删除 {{ OLD_DAYS }} 天前的文件
              </button>
            </div>
            <div v-if="usage.quota_bytes" class="bayer-bar usage__bar" role="progressbar" :aria-valuenow="Math.round(percent)" aria-valuemin="0" aria-valuemax="100">
              <div class="bayer-bar__free" :style="FREE_DITHER" />
              <div v-if="userPct > 0" class="bayer-bar__seg is-user" :style="{ width: `${userPct}%` }" />
              <div v-if="wsPct > 0" class="bayer-bar__seg is-ws" :style="{ width: `${wsPct}%` }" />
            </div>
            <p v-if="usage.workspace_bytes" class="caption usage__ws">
              其中 {{ formatSize(usage.workspace_bytes) }} 是{{ name }}运行代码时在对话里保存的文件，删除对应的对话就会清掉
            </p>
            <Transition name="fade">
              <p v-if="usage.full" class="usage__note usage__note--full">
                空间已经用满，现在不能上传文件，{{ name }}运行代码画的图也不会保存。删除一些不需要的文件就能恢复。
              </p>
              <p v-else-if="level === 'warn'" class="usage__note">空间快用完了。用满后将不能上传文件，可以先清理一些旧文件。</p>
              <p v-else class="usage__note muted">聊天时上传的图片和文档、{{ name }}运行代码画的图都在这里。删除后聊天记录里会显示「文件已删除」。</p>
            </Transition>
          </div>
        </section>

        <div class="toolbar">
          <div class="type-switch filter" role="group" aria-label="文件类型">
            <button type="button" :class="{ 'is-active': kind === '' }" @click="setKind('')">全部</button>
            <button type="button" :class="{ 'is-active': kind === 'image' }" @click="setKind('image')">图片</button>
            <button type="button" :class="{ 'is-active': kind === 'document' }" @click="setKind('document')">文档</button>
          </div>
          <span class="spacer" />
          <span v-if="!loading" class="caption count">共 <RollingNumber :value="displayedTotal" /> 个</span>
        </div>

        <Transition name="morph" mode="out-in">
          <div v-if="pendingDelete" :key="`undo-${pendingDelete.seq}`" class="undo-bar select-undo" role="status">
            <span class="undo-bar__text">已删除 <RollingNumber :value="pendingDelete.ids.length" /> 个文件</span>
            <button type="button" class="undo-bar__btn" @click="undoPendingDelete">撤销</button>
            <button type="button" class="undo-bar__flush" aria-label="立即永久删除" title="立即删除" @click="commitPendingDelete()">
              <Icon name="trash" :size="14" />
            </button>
            <span class="undo-bar__timer" aria-hidden="true" />
          </div>
          <div v-else key="selectbar" class="selectbar" :class="{ 'is-active': selected.size > 0 }">
            <label class="selectall">
              <input
                type="checkbox"
                :checked="allSelected"
                :indeterminate.prop="someSelected"
                :disabled="!visibleFiles.length"
                @change="toggleAll"
              />
              <span>全选<template v-if="hasMore && visibleFiles.length">（已加载的 {{ visibleFiles.length }} 个）</template></span>
            </label>
            <Transition name="morph" mode="out-in">
              <span v-if="selected.size" key="n" class="selectbar__info">已选 <RollingNumber :value="selected.size" /> 个 · {{ formatSize(selectedBytes) }}</span>
              <span v-else key="hint" class="selectbar__info caption">勾选文件后可以批量删除</span>
            </Transition>
            <span class="spacer" />
            <button v-if="selected.size" class="btn btn-ghost" @click="selected = new Set()">取消选择</button>
            <button class="btn btn-danger" :disabled="!selected.size" @click="stageDeleteSelected">
              <Icon name="trash" :size="15" />删除所选
            </button>
          </div>
        </Transition>

        <p v-if="error" class="form-flash form-flash--error">{{ error }}</p>

        <div v-if="loading" class="grid" aria-hidden="true">
          <div v-for="i in 8" :key="i" class="card card--skel"><div class="skeleton card__thumb" /><div class="skeleton line" /><div class="skeleton line short" /></div>
        </div>

        <StackedEmptyState
          v-else-if="!visibleFiles.length && !error"
          icon="folder"
          tint="sky"
          :title="kind === 'image' ? '还没有图片' : kind === 'document' ? '还没有文档' : '还没有文件'"
          :description="`在聊天里点回形针上传图片或文档，或者让${name}画张图，文件就会出现在这里`"
        />

        <TransitionGroup v-else tag="div" name="list" class="grid">
          <article
            v-for="f in visibleFiles"
            :key="f.id"
            class="card"
            :class="{ 'is-selected': selected.has(f.id) }"
          >
            <button
              type="button"
              class="card__thumb"
              :class="{ 'is-doc': f.kind !== 'image', 'is-loading': f.kind === 'image' && !thumbs[f.id] }"
              :aria-label="f.kind === 'image' ? `查看 ${f.filename}` : `下载 ${f.filename}`"
              @click="open(f)"
            >
              <img v-if="f.kind === 'image' && thumbs[f.id]" :src="thumbs[f.id]" :alt="f.filename" />
              <span v-else-if="f.kind === 'image'" :ref="(el) => observeThumb(el, f.id)" class="thumb-sentinel" />
              <span v-else class="doc"><Icon name="file" :size="26" /><b>{{ ext(f) }}</b></span>
            </button>
            <label class="card__check" :aria-label="`选择 ${f.filename}`" @click.stop>
              <input type="checkbox" :checked="selected.has(f.id)" @change="toggle(f.id)" />
              <span class="box"><Icon name="check" :size="13" /></span>
            </label>
            <div class="card__body" @click="toggle(f.id)">
              <p class="card__name" :title="f.filename">{{ f.filename }}</p>
              <p class="card__meta">
                <span>{{ formatSize(f.size) }}</span><span>·</span><span class="card__date" :title="dateTime(f.created_at)">{{ shortDate(f.created_at) }}</span>
              </p>
              <p class="card__meta">
                <span class="tag" :class="{ 'tag--gen': f.source === 'generated' }">{{ sourceLabel(f) }}</span>
                <button
                  v-if="f.conversation_id"
                  type="button"
                  class="conv-link"
                  :title="`打开对话：${f.conversation_title || '新对话'}`"
                  @click.stop="goConversation(f)"
                >
                  {{ f.conversation_title || '新对话' }}
                </button>
              </p>
            </div>
          </article>
        </TransitionGroup>

        <div v-if="hasMore && !loading" class="more">
          <button class="btn" :disabled="loadingMore" @click="load(false)">{{ loadingMore ? '正在加载' : '加载更多' }}</button>
        </div>
      </div>
    </div>

    <Modal
      :open="confirm === 'selected'"
      :title="`删除 ${selected.size} 个文件？`"
      subtitle="删除后不能恢复，会腾出相应的空间。聊天记录会保留，原来的位置显示「文件已删除」。"
      @close="confirm = null"
    >
      <div class="modal-actions">
        <button class="btn" @click="confirm = null">取消</button>
        <button class="btn btn-danger" :disabled="deleting" @click="doDelete">{{ deleting ? '正在删除' : '删除' }}</button>
      </div>
    </Modal>
    <Modal
      :open="confirm === 'old'"
      :title="`删除 ${OLD_DAYS} 天前的所有文件？`"
      :subtitle="`${OLD_DAYS} 天之前上传的图片、文档和代码生成的图片都会被删除，不能恢复。最近 ${OLD_DAYS} 天的文件不受影响。`"
      @close="confirm = null"
    >
      <div class="modal-actions">
        <button class="btn" @click="confirm = null">取消</button>
        <button class="btn btn-danger" :disabled="deleting" @click="doDelete">{{ deleting ? '正在删除' : '全部删除' }}</button>
      </div>
    </Modal>
  </main>
</template>

<style scoped>
.wide { max-width: 1240px; }
.usage-tray { margin-bottom: 22px; }
.usage { padding: 18px 20px; border: 0; }
.usage__head { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
.usage__label { margin: 0 0 4px; color: var(--color-muted); font-size: 12px; font-weight: 500; letter-spacing: .06em; }
.usage__value { margin: 0; font-size: 24px; font-family: var(--font-sans); font-weight: 500; letter-spacing: -.025em; font-variant-numeric: tabular-nums; }
.usage__value .muted { font-size: 15px; font-weight: 400; font-family: var(--font-sans); letter-spacing: 0; }
.bayer-bar {
  position: relative; display: flex; gap: 2px; height: 12px; margin: 16px 0 10px;
  border-radius: 6px; overflow: hidden; background: #fafafa;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, .06);
}
.bayer-bar__free {
  position: absolute; inset: 0; pointer-events: none; background: rgba(24, 24, 27, .16);
}
.bayer-bar__seg {
  position: relative; height: 100%;
  transition: width 520ms var(--ease-kokonut), background-color 280ms ease;
}
.bayer-bar__seg.is-user { background: var(--color-ink); }
.bayer-bar__seg.is-ws { background: var(--color-accent); }
.is-warn .bayer-bar__seg.is-user { background: var(--color-warning); }
.is-full .bayer-bar__seg.is-user,
.is-full .bayer-bar__seg.is-ws { background: var(--color-danger); }
.is-full .usage { background: var(--color-danger-tint); }
.usage__ws { margin: -2px 0 0; }
.usage__note { margin: 10px 0 0; font-size: 13px; line-height: 1.65; }
.is-warn .usage__note { color: var(--color-warning); }
.usage__note--full { color: var(--color-danger); }

.toolbar { display: flex; align-items: center; gap: 12px; margin-bottom: 12px; }
.filter { width: 256px; flex-shrink: 0; }
.filter button { white-space: nowrap; }
.spacer { flex: 1; }
.count { white-space: nowrap; }

.selectbar,
.select-undo {
  position: sticky; top: 68px; z-index: 5; margin: 0 0 18px;
}
.selectbar {
  display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; min-height: 46px;
  padding: 8px 12px 8px 18px; border: 0; border-radius: 20px;
  background: rgba(242, 240, 232, .88); -webkit-backdrop-filter: blur(12px); backdrop-filter: blur(12px);
  transition: background-color var(--motion-fast) var(--md-ease), box-shadow var(--motion-fast) var(--md-ease);
}
.selectbar.is-active { background: rgba(255, 255, 255, .96); box-shadow: var(--md-elev-2), 0 0 0 1px rgba(20, 20, 19, .06); }
.selectall { display: inline-flex; align-items: center; gap: 8px; color: var(--color-ink); font-size: 14px; font-weight: 500; cursor: pointer; user-select: none; }
.selectall input { width: 16px; height: 16px; }
.selectbar__info { color: var(--color-text-secondary); font-size: 13px; font-variant-numeric: tabular-nums; }

.grid { position: relative; display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 14px; }
.card {
  position: relative; display: flex; flex-direction: column; overflow: hidden;
  border: 0; border-radius: 20px; background: var(--md-surface-container-low);
  transition: background-color var(--motion-fast) var(--md-ease), box-shadow var(--motion-fast) var(--md-ease), transform var(--motion-fast) var(--md-ease);
}
.card:hover { background: var(--md-surface-container); box-shadow: var(--md-elev-1); transform: translateY(-2px); }
.card.is-selected { background: var(--md-primary-container); box-shadow: 0 0 0 2px var(--color-accent), var(--md-elev-1); }
.card--skel { padding-bottom: 12px; }
.card--skel .line { height: 12px; margin: 12px 12px 0; }
.card--skel .line.short { width: 50%; }
.card__thumb {
  display: flex; aspect-ratio: 4 / 3; align-items: center; justify-content: center; overflow: hidden; padding: 0;
  background: var(--md-surface-container); cursor: zoom-in;
}
.card__thumb.is-doc { cursor: pointer; }
.card__thumb.is-loading { background: linear-gradient(90deg, var(--color-canvas-soft) 0%, var(--color-surface-hover) 40%, var(--color-canvas-soft) 80%); background-size: 200% 100%; animation: shimmer 1.3s infinite linear; }
.card__thumb img { width: 100%; height: 100%; object-fit: cover; animation: img-in 280ms ease; transition: transform 420ms var(--ease-editorial); }
.card:hover .card__thumb img { transform: scale(1.03); }
@keyframes img-in { from { opacity: 0; } }
.thumb-sentinel { width: 1px; height: 1px; }
.doc { display: grid; justify-items: center; gap: 6px; color: var(--color-text-secondary); }
.doc b { font-size: 12px; letter-spacing: .08em; color: var(--color-muted); }
.card__check { position: absolute; top: 10px; left: 10px; display: inline-flex; cursor: pointer; }
.card__check input { position: absolute; opacity: 0; width: 1px; height: 1px; }
.card__check .box {
  display: inline-flex; width: 24px; height: 24px; align-items: center; justify-content: center; border: 1.5px solid rgba(255, 255, 255, .95);
  border-radius: var(--radius-pill); background: rgba(20, 20, 19, .32); color: transparent; box-shadow: 0 1px 3px rgba(20, 20, 19, .22);
  opacity: 0; transform: scale(.86);
  transition: opacity var(--motion-fast) ease, transform 240ms var(--ease-bounce), background-color var(--motion-fast) ease, color var(--motion-fast) ease;
}
.card:hover .box, .card__check input:focus-visible + .box, .is-selected .box, .selectbar.is-active ~ .grid .box { opacity: 1; transform: none; }
.card__check input:focus-visible + .box { outline: 2px solid var(--color-ink); outline-offset: 2px; }
.is-selected .box { border-color: var(--color-accent); background: var(--color-accent); color: #fff; }
.card__body { display: grid; gap: 5px; padding: 12px 14px 14px; cursor: pointer; }
.card__name { margin: 0; overflow: hidden; color: var(--color-ink); font-size: 14px; font-weight: 500; text-overflow: ellipsis; white-space: nowrap; }
.card__meta { display: flex; align-items: center; gap: 6px; min-width: 0; margin: 0; color: var(--color-muted); font-size: 12px; white-space: nowrap; }
.card__date { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.tag { flex-shrink: 0; padding: 1px 8px; border-radius: 9999px; background: var(--md-surface-container-lowest); color: var(--color-text-secondary); font-size: 11px; font-weight: 500; }
.tag--gen { background: var(--md-primary-container); color: var(--md-on-primary-container); }
.conv-link { min-width: 0; overflow: hidden; padding: 0; color: var(--color-muted); font-size: 12px; text-align: left; text-overflow: ellipsis; white-space: nowrap; }
.conv-link:hover { color: var(--color-accent-active); text-decoration: underline; text-underline-offset: 2px; }
.more { margin-top: 24px; text-align: center; }
.empty { padding: 64px 16px; text-align: center; }
.empty__icon {
  display: inline-flex; width: 58px; height: 58px; align-items: center; justify-content: center; margin-bottom: 16px;
  border-radius: 50%; background: var(--md-surface-container-low); color: var(--color-muted); border: 0;
}
.empty h2 { margin-bottom: 8px; font-size: 22px; font-weight: 500; letter-spacing: -.02em; }
.empty p { max-width: 400px; margin: 0 auto; font-size: 14px; line-height: 1.65; }
@media (hover: none) { .box { opacity: 1 !important; transform: none !important; } }
@media (max-width: 767px) {
  .select-undo { top: 60px; }
  .selectbar { top: 60px; padding: 8px 10px 8px 14px; border-radius: 18px; }
  .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
  .filter { width: 210px; }
  .usage__head .btn { width: 100%; }
}
</style>
