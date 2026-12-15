<script setup lang="ts">
// 管理后台 → 图床：上传、筛选、预览、复制链接并管理官网首页与文章使用的图片和附件。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ApiError, uploadCmsMedia, type CmsMedia, type CmsMediaList } from '../api'
import {
  copyMediaDirectUrl,
  copyMediaMarkdown,
  extractFilesFromDataTransfer,
  fileExtensionLabel,
} from '../cmsMedia'
import { dateTime, formatSize } from '../format'
import Icon from '../Icon.vue'
import { toast } from '../toast'
import Modal from './Modal.vue'

type KindFilter = '' | 'image' | 'file'

interface UploadTask {
  id: number
  name: string
  status: 'uploading' | 'done' | 'error'
  error?: string
}

const PAGE_SIZE = 60

const props = defineProps<{
  call: <T>(method: string, path: string, body?: unknown) => Promise<T>
  token: string
}>()

const items = ref<CmsMedia[] | null>(null)
const total = ref(0)
const stats = ref({ total: 0, totalBytes: 0, imageCount: 0, fileCount: 0 })
const loading = ref(false)
const loadingMore = ref(false)
const error = ref('')

const kind = ref<KindFilter>('')
const q = ref('')

const fileInput = ref<HTMLInputElement | null>(null)
const dragDepth = ref(0)
const isDragging = computed(() => dragDepth.value > 0)
const uploadTasks = ref<UploadTask[]>([])
let taskSeq = 0
const latestUploaded = ref<CmsMedia | null>(null)

const previewing = ref<CmsMedia | null>(null)
const removing = ref<CmsMedia | null>(null)
const deleting = ref(false)

const hasFilter = computed(() => Boolean(kind.value || q.value.trim()))
const uploadingCount = computed(() => uploadTasks.value.filter((t) => t.status === 'uploading').length)
const canLoadMore = computed(() => (items.value?.length ?? 0) < total.value)

async function load(append = false) {
  if (append) {
    if (loadingMore.value || !canLoadMore.value) return
    loadingMore.value = true
  } else {
    loading.value = true
  }
  try {
    const qs = new URLSearchParams()
    if (kind.value) qs.set('kind', kind.value)
    if (q.value.trim()) qs.set('q', q.value.trim())
    qs.set('limit', String(PAGE_SIZE))
    qs.set('offset', String(append ? items.value?.length ?? 0 : 0))
    const resp = await props.call<CmsMediaList>('GET', `/cms/media?${qs.toString()}`)
    const incoming = resp.items ?? []
    items.value = append && items.value ? [...items.value, ...incoming] : incoming
    total.value = resp.total ?? incoming.length
    stats.value = {
      total: (resp.image_count ?? 0) + (resp.file_count ?? 0) || (resp.total ?? 0),
      totalBytes: resp.total_bytes ?? 0,
      imageCount: resp.image_count ?? 0,
      fileCount: resp.file_count ?? 0,
    }
    error.value = ''
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : '加载图床列表失败'
  } finally {
    loading.value = false
    loadingMore.value = false
  }
}

let searchTimer: ReturnType<typeof setTimeout> | undefined
watch(kind, () => {
  clearTimeout(searchTimer)
  load(false)
})
watch(q, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    load(false)
  }, 260)
})

function openFilePicker() {
  fileInput.value?.click()
}

function onFilesPicked(e: Event) {
  const input = e.target as HTMLInputElement
  const picked = input.files ? Array.from(input.files) : []
  input.value = ''
  if (picked.length) enqueueUploads(picked)
}

function onDragEnter(e: DragEvent) {
  if (!e.dataTransfer?.types.includes('Files')) return
  dragDepth.value += 1
}

function onDragOver(e: DragEvent) {
  if (!e.dataTransfer?.types.includes('Files')) return
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
}

function onDragLeave(e: DragEvent) {
  if (!e.dataTransfer?.types.includes('Files')) return
  dragDepth.value = Math.max(0, dragDepth.value - 1)
}

function onDrop(e: DragEvent) {
  dragDepth.value = 0
  const files = extractFilesFromDataTransfer(e.dataTransfer)
  if (files.length) enqueueUploads(files)
}

function onGlobalPaste(e: ClipboardEvent) {
  if (previewing.value || removing.value) return
  const files = extractFilesFromDataTransfer(e.clipboardData)
  // 若焦点在搜索框等输入控件且剪贴板只有纯文本，则不拦截原生粘贴。
  if (!files.length) return
  e.preventDefault()
  enqueueUploads(files)
}

async function enqueueUploads(files: File[]) {
  if (!files.length) return
  const newTasks: UploadTask[] = files.map((file) => ({
    id: ++taskSeq,
    name: file.name || '未命名文件',
    status: 'uploading',
  }))
  uploadTasks.value = [...newTasks, ...uploadTasks.value].slice(0, 12)

  let okCount = 0
  let lastError = ''
  await Promise.all(
    files.map(async (file, idx) => {
      const task = newTasks[idx]
      try {
        const media = await uploadCmsMedia(props.token, file)
        task.status = 'done'
        latestUploaded.value = media
        okCount += 1
      } catch (e) {
        task.status = 'error'
        const msg = e instanceof ApiError ? e.message : '上传失败'
        task.error = msg
        lastError = msg
      }
    }),
  )

  if (okCount > 0) {
    toast(okCount === 1 ? '已上传到图床' : `已上传 ${okCount} 个文件到图床`)
    await load(false)
  } else if (lastError) {
    toast(lastError)
  }

  // 短暂展示已完成状态后自动清理成功项，失败项保留以便查看原因。
  setTimeout(() => {
    uploadTasks.value = uploadTasks.value.filter((t) => t.status !== 'done')
  }, 2600)
}

function dismissTask(id: number) {
  uploadTasks.value = uploadTasks.value.filter((t) => t.id !== id)
}

async function confirmRemove() {
  const target = removing.value
  if (!target || deleting.value) return
  deleting.value = true
  try {
    await props.call('DELETE', `/cms/media/${target.id}`)
    removing.value = null
    if (previewing.value?.id === target.id) previewing.value = null
    if (latestUploaded.value?.id === target.id) latestUploaded.value = null
    toast(`已删除「${target.filename}」`)
    await load(false)
  } catch (e) {
    toast(e instanceof ApiError ? e.message : '删除失败')
  } finally {
    deleting.value = false
  }
}

function clearFilters() {
  kind.value = ''
  q.value = ''
}

onMounted(() => {
  load(false)
  window.addEventListener('paste', onGlobalPaste)
})

onBeforeUnmount(() => {
  clearTimeout(searchTimer)
  window.removeEventListener('paste', onGlobalPaste)
})
</script>

<template>
  <section class="panel panel--inset media-panel">
    <div class="head">
      <div class="head__title">
        <h2>图床</h2>
        <div class="stats-pills" aria-label="图床容量统计">
          <span class="chip-meta stat-pill">共 {{ stats.total }} 项</span>
          <span class="chip-meta stat-pill">图片 {{ stats.imageCount }}</span>
          <span class="chip-meta stat-pill">附件 {{ stats.fileCount }}</span>
          <span class="chip-meta stat-pill">占用 {{ formatSize(stats.totalBytes) }}</span>
        </div>
      </div>
      <div class="head__btns">
        <button type="button" class="btn btn-sm btn-outline" :disabled="loading" @click="load(false)">
          {{ loading ? '刷新中' : '刷新' }}
        </button>
        <button type="button" class="btn btn-sm btn-primary" @click="openFilePicker">上传文件</button>
      </div>
    </div>

    <p class="muted intro">
      用于存放官网首页配图、文章插图和可供下载的附件。上传后会生成站内直链（如 <code>/media/...</code>），支持点击选择、拖拽上传或页面内直接 Ctrl+V 粘贴图片与文件。
    </p>

    <input ref="fileInput" type="file" multiple class="sr-input" @change="onFilesPicked" />

    <!-- 三合一上传区 -->
    <div
      class="dropzone"
      :class="{ 'is-dragging': isDragging, 'is-uploading': uploadingCount > 0 }"
      role="button"
      tabindex="0"
      aria-label="点击、拖拽或粘贴上传图片与文件"
      @click="openFilePicker"
      @keydown.enter.prevent="openFilePicker"
      @keydown.space.prevent="openFilePicker"
      @dragenter.prevent="onDragEnter"
      @dragover.prevent="onDragOver"
      @dragleave.prevent="onDragLeave"
      @drop.prevent="onDrop"
    >
      <div class="dropzone__icon">
        <Icon name="image" :size="22" />
      </div>
      <div class="dropzone__text">
        <p class="dropzone__title">
          {{
            isDragging
              ? '松开即可上传到图床'
              : uploadingCount > 0
                ? `正在上传 ${uploadingCount} 个文件…`
                : '点击选择文件、拖拽到这里，或直接按 Ctrl+V 粘贴'
          }}
        </p>
        <p class="caption dropzone__hint">支持一次多选图片（PNG、JPG、WebP、GIF 等）或文档压缩包附件，自动记录尺寸与大小</p>
      </div>
      <button type="button" class="btn btn-sm btn-tonal dropzone__btn" @click.stop="openFilePicker">选择文件</button>
    </div>

    <!-- 上传队列反馈 -->
    <div v-if="uploadTasks.length" class="queue-list" aria-live="polite">
      <div v-for="t in uploadTasks" :key="t.id" class="queue-item" :class="`is-${t.status}`">
        <span class="queue-item__name">{{ t.name }}</span>
        <span class="queue-item__state">
          <template v-if="t.status === 'uploading'">上传中…</template>
          <template v-else-if="t.status === 'done'">已完成</template>
          <template v-else>{{ t.error || '上传失败' }}</template>
        </span>
        <button
          v-if="t.status === 'error'"
          type="button"
          class="icon-btn queue-item__close"
          aria-label="关闭提示"
          @click="dismissTask(t.id)"
        >
          <Icon name="x" :size="14" />
        </button>
      </div>
    </div>

    <!-- 「刚刚上传」快捷条 -->
    <div v-if="latestUploaded" class="recent-bar">
      <div class="recent-bar__thumb">
        <img v-if="latestUploaded.kind === 'image'" :src="latestUploaded.url" :alt="latestUploaded.filename" />
        <span v-else class="ext-badge ext-badge--sm">{{ fileExtensionLabel(latestUploaded.filename, latestUploaded.mime) }}</span>
      </div>
      <div class="recent-bar__info">
        <div class="recent-bar__label">
          <span class="chip-note chip-compact">刚刚上传</span>
          <strong class="recent-bar__name">{{ latestUploaded.filename }}</strong>
        </div>
        <code class="recent-bar__url">{{ latestUploaded.url }}</code>
      </div>
      <div class="recent-bar__actions">
        <button type="button" class="btn btn-sm" @click="copyMediaDirectUrl(latestUploaded.url)">复制直链</button>
        <button type="button" class="btn btn-sm btn-tonal" @click="copyMediaMarkdown(latestUploaded)">复制 Markdown</button>
        <button type="button" class="icon-btn" aria-label="收起刚刚上传提示" @click="latestUploaded = null">
          <Icon name="x" :size="15" />
        </button>
      </div>
    </div>

    <!-- 筛选与搜索 -->
    <div class="filters">
      <div class="type-switch filter-switch" role="group" aria-label="按资源类型筛选">
        <button type="button" :class="{ 'is-active': kind === '' }" @click="kind = ''">全部</button>
        <button type="button" :class="{ 'is-active': kind === 'image' }" @click="kind = 'image'">图片</button>
        <button type="button" :class="{ 'is-active': kind === 'file' }" @click="kind = 'file'">其他文件</button>
      </div>
      <input
        v-model="q"
        class="text-input filter-search"
        type="search"
        placeholder="搜索文件名或路径"
        aria-label="搜索图床资源"
      />
      <button v-if="hasFilter" type="button" class="btn btn-sm btn-ghost" @click="clearFilters">清空筛选</button>
    </div>

    <p v-if="error" class="form-flash form-flash--error">{{ error }}</p>
    <div v-else-if="items === null" class="media-grid">
      <div v-for="n in 6" :key="n" class="skeleton skel-card" aria-hidden="true" />
    </div>
    <p v-else-if="!items.length" class="caption empty">
      {{ hasFilter ? '没有找到符合筛选条件的资源。' : '图床里还没有资源，可以拖拽、粘贴或点击上方上传区域添加第一个文件。' }}
    </p>

    <!-- 媒体网格 -->
    <template v-else>
      <div class="media-grid" :class="{ 'is-loading': loading }">
        <article v-for="item in items" :key="item.id" class="media-card">
          <button
            v-if="item.kind === 'image'"
            type="button"
            class="media-card__thumb"
            :aria-label="`预览大图 ${item.filename}`"
            @click="previewing = item"
          >
            <img :src="item.url" :alt="item.filename" loading="lazy" />
          </button>
          <div v-else class="media-card__file-head">
            <span class="ext-badge">{{ fileExtensionLabel(item.filename, item.mime) }}</span>
            <Icon name="file" :size="20" class="media-card__file-icon" />
          </div>

          <div class="media-card__body">
            <p class="media-card__name" :title="item.filename">{{ item.filename }}</p>
            <p class="caption media-card__meta">
              <template v-if="item.kind === 'image' && item.width > 0 && item.height > 0">
                <span>{{ item.width }} × {{ item.height }}</span>
                <span class="sep">·</span>
              </template>
              <span>{{ formatSize(item.size) }}</span>
              <span class="sep">·</span>
              <span>{{ dateTime(item.created_at) }}</span>
            </p>
            <code class="media-card__url" :title="item.url">{{ item.url }}</code>
          </div>

          <div class="media-card__actions">
            <button type="button" class="btn btn-sm" @click="copyMediaDirectUrl(item.url)">复制直链</button>
            <button type="button" class="btn btn-sm btn-tonal" @click="copyMediaMarkdown(item)">复制 MD</button>
            <a class="btn btn-sm btn-ghost" :href="item.url" target="_blank" rel="noopener noreferrer">新窗打开</a>
            <button type="button" class="btn btn-sm btn-danger-lite" @click="removing = item">删除</button>
          </div>
        </article>
      </div>

      <div v-if="canLoadMore" class="load-more">
        <button type="button" class="btn btn-outline" :disabled="loadingMore" @click="load(true)">
          {{ loadingMore ? '正在加载…' : `加载更多（已显示 ${items.length} / ${total}）` }}
        </button>
      </div>
    </template>

    <!-- 大图预览弹窗 -->
    <Modal
      :open="!!previewing"
      :title="previewing?.filename || '图片预览'"
      :subtitle="previewing ? `${previewing.width > 0 ? `${previewing.width} × ${previewing.height} · ` : ''}${formatSize(previewing.size)} · ${dateTime(previewing.created_at)}` : ''"
      wide
      @close="previewing = null"
    >
      <div v-if="previewing" class="preview-modal">
        <div class="preview-modal__stage">
          <img :src="previewing.url" :alt="previewing.filename" />
        </div>
        <div class="preview-modal__bar">
          <code class="preview-modal__url">{{ previewing.url }}</code>
          <div class="preview-modal__btns">
            <button type="button" class="btn btn-sm" @click="copyMediaDirectUrl(previewing.url)">复制直链</button>
            <button type="button" class="btn btn-sm btn-tonal" @click="copyMediaMarkdown(previewing)">复制 Markdown</button>
            <a class="btn btn-sm btn-outline" :href="previewing.url" target="_blank" rel="noopener noreferrer">新窗打开</a>
            <button type="button" class="btn btn-sm btn-danger-lite" @click="removing = previewing">删除</button>
          </div>
        </div>
      </div>
    </Modal>

    <!-- 删除确认弹窗 -->
    <Modal
      :open="!!removing"
      :title="`删除「${removing?.filename}」？`"
      subtitle="删除后文件会从服务器移除且无法恢复，已经引用这条链接的文章或首页模块将无法加载该资源。"
      @close="removing = null"
    >
      <div class="modal-actions">
        <button type="button" class="btn" :disabled="deleting" @click="removing = null">取消</button>
        <button type="button" class="btn btn-danger" :disabled="deleting" @click="confirmRemove">
          {{ deleting ? '正在删除' : '确认删除' }}
        </button>
      </div>
    </Modal>
  </section>
</template>

<style scoped>
.media-panel {
  border-radius: 24px;
  border: 0;
  background: var(--md-surface-container-low);
}
.sr-input {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px 16px;
  flex-wrap: wrap;
}
.head__title {
  display: flex;
  align-items: center;
  gap: 10px 12px;
  flex-wrap: wrap;
}
.head h2 {
  margin: 0;
  font-size: 20px;
  font-weight: 500;
  letter-spacing: -.02em;
}
.stats-pills {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.stat-pill {
  flex-shrink: 0;
  height: 26px;
  padding: 0 11px;
  background: var(--md-surface-container);
  font-size: 12px;
  white-space: nowrap;
}
.head__btns {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.intro {
  margin: 8px 0 16px;
  font-size: 14px;
  line-height: 1.65;
}

.dropzone {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 18px 20px;
  margin-bottom: 14px;
  border: 1.5px dashed rgba(20, 20, 19, .2);
  border-radius: 18px;
  background: var(--md-surface-container);
  cursor: pointer;
  transition: border-color var(--motion-fast) var(--md-ease), background-color var(--motion-fast) var(--md-ease), box-shadow var(--motion-fast) var(--md-ease);
}
.dropzone:hover {
  border-color: var(--color-accent);
  background: var(--md-surface-container-high);
}
.dropzone.is-dragging {
  border-style: dashed;
  border-color: var(--color-accent);
  background: var(--md-primary-container);
  box-shadow: 0 0 0 3px rgba(91, 122, 74, .18);
}
.dropzone.is-uploading {
  border-color: var(--color-accent);
}
.dropzone__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 42px;
  height: 42px;
  flex: 0 0 42px;
  border-radius: 14px;
  background: var(--md-surface-container-lowest);
  color: var(--color-accent);
}
.dropzone__text {
  flex: 1;
  min-width: 0;
}
.dropzone__title {
  margin: 0;
  color: var(--color-ink);
  font-size: 14px;
  font-weight: 500;
  line-height: 1.45;
}
.dropzone__hint {
  margin: 2px 0 0;
}
.dropzone__btn {
  flex: 0 0 auto;
}

.queue-list {
  display: grid;
  gap: 6px;
  margin-bottom: 14px;
}
.queue-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
  border-radius: 12px;
  background: var(--md-surface-container);
  font-size: 13px;
}
.queue-item.is-done {
  background: var(--md-primary-container);
  color: var(--md-on-primary-container);
}
.queue-item.is-error {
  background: var(--color-danger-tint);
  color: var(--color-danger);
}
.queue-item__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 500;
}
.queue-item__state {
  flex: 0 0 auto;
  font-size: 12px;
}
.queue-item__close {
  width: 26px;
  height: 26px;
  flex: 0 0 26px;
}

.recent-bar {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  margin-bottom: 16px;
  border-radius: 16px;
  background: var(--md-surface-container-lowest);
  box-shadow: var(--md-elev-1);
  flex-wrap: wrap;
}
.recent-bar__thumb {
  width: 48px;
  height: 36px;
  flex: 0 0 48px;
  border-radius: 10px;
  overflow: hidden;
  background: var(--md-surface-container);
  display: flex;
  align-items: center;
  justify-content: center;
}
.recent-bar__thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.recent-bar__info {
  flex: 1 1 200px;
  min-width: 0;
  display: grid;
  gap: 3px;
}
.recent-bar__label {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.chip-compact {
  flex-shrink: 0;
  height: 22px;
  padding: 0 9px;
  font-size: 11.5px;
  white-space: nowrap;
}
.recent-bar__name {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--color-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.recent-bar__url {
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.recent-bar__actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.filters {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 16px;
  flex-wrap: wrap;
}
.filter-switch {
  min-width: 228px;
}
.filter-search {
  flex: 1 1 220px;
  min-height: 40px;
  padding: 6px 16px;
  border: 0;
  border-radius: 9999px;
  background: var(--md-surface-container-high);
}
.filter-search:hover {
  border: 0;
  background: var(--md-surface-container-highest);
}
.filter-search:focus {
  border: 0;
  background: var(--md-surface-container-lowest);
  box-shadow: var(--md-elev-1), 0 0 0 2px rgba(91, 122, 74, .22);
}

.empty {
  margin: 12px 0 4px;
}
.media-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 12px;
}
.media-grid.is-loading {
  opacity: .65;
  transition: opacity .15s ease;
}
.skel-card {
  height: 248px;
  border-radius: 18px;
}
.media-card {
  display: flex;
  flex-direction: column;
  border-radius: 18px;
  background: var(--md-surface-container-lowest);
  overflow: hidden;
  transition: box-shadow var(--motion-fast) var(--md-ease);
}
.media-card:hover {
  box-shadow: var(--md-elev-1);
}
.media-card__thumb {
  position: relative;
  display: block;
  width: 100%;
  aspect-ratio: 16 / 10;
  padding: 0;
  background: var(--md-surface-container);
  overflow: hidden;
  cursor: zoom-in;
}
.media-card__thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
  transition: transform .25s var(--md-ease);
}
.media-card__thumb:hover img {
  transform: scale(1.03);
}
.media-card__file-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  aspect-ratio: 16 / 10;
  padding: 16px 18px;
  background: var(--md-surface-container);
  color: var(--color-text-secondary);
}
.media-card__file-icon {
  opacity: .55;
}
.ext-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 30px;
  padding: 0 12px;
  border-radius: 10px;
  background: var(--md-surface-container-lowest);
  color: var(--color-ink);
  font-family: var(--font-mono);
  font-size: 13px;
  font-weight: 600;
  letter-spacing: .04em;
}
.ext-badge--sm {
  min-height: 22px;
  padding: 0 6px;
  border-radius: 6px;
  font-size: 10.5px;
}
.media-card__body {
  padding: 12px 14px 8px;
  display: grid;
  gap: 4px;
  min-width: 0;
}
.media-card__name {
  margin: 0;
  color: var(--color-ink);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.4;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.media-card__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  margin: 0;
}
.sep {
  color: var(--color-tertiary);
}
.media-card__url {
  padding: 2px 8px;
  border-radius: 8px;
  background: var(--md-surface-container-low);
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.media-card__actions {
  margin-top: auto;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 14px 12px;
  flex-wrap: wrap;
}
.media-card__actions .btn {
  min-height: 28px;
  padding: 0 10px;
  font-size: 12px;
}

.load-more {
  display: flex;
  justify-content: center;
  margin-top: 18px;
}

.preview-modal {
  display: grid;
  gap: 14px;
}
.preview-modal__stage {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 220px;
  max-height: 62dvh;
  padding: 12px;
  border-radius: 18px;
  background: var(--md-surface-container-low);
  overflow: hidden;
}
.preview-modal__stage img {
  max-width: 100%;
  max-height: 58dvh;
  border-radius: 12px;
  object-fit: contain;
  display: block;
}
.preview-modal__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px 14px;
  flex-wrap: wrap;
}
.preview-modal__url {
  flex: 1 1 220px;
  padding: 7px 12px;
  border-radius: 10px;
  background: var(--md-surface-container-low);
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}
.preview-modal__btns {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

@media (max-width: 767px) {
  .media-panel {
    border-radius: 20px;
  }
  .dropzone {
    flex-wrap: wrap;
    padding: 14px 14px;
  }
  .dropzone__btn {
    width: 100%;
  }
  .filter-switch {
    width: 100%;
  }
  .filter-search {
    flex: 1 1 100%;
  }
  .media-grid {
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    gap: 10px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dropzone,
  .media-card,
  .media-card__thumb img,
  .media-grid.is-loading {
    transition: none;
  }
}
</style>
