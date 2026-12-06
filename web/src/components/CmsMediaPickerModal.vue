<script setup lang="ts">
// 可复用的图床选图与快速上传弹窗：支持直接上传、筛选搜索与网格点选。
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ApiError, uploadCmsMedia, type CmsMedia, type CmsMediaList } from '../api'
import { extractFilesFromDataTransfer, fileExtensionLabel, isImageFile } from '../cmsMedia'
import { formatSize } from '../format'
import Icon from '../Icon.vue'
import { toast } from '../toast'
import Modal from './Modal.vue'

type KindFilter = '' | 'image' | 'file'

const PAGE_SIZE = 60

const props = withDefaults(
  defineProps<{
    open: boolean
    call: <T>(method: string, path: string, body?: unknown) => Promise<T>
    token: string
    kind?: '' | 'image'
    title?: string
  }>(),
  {
    kind: '',
    title: '从图床选择',
  },
)

const emit = defineEmits<{
  close: []
  select: [item: CmsMedia]
}>()

const items = ref<CmsMedia[]>([])
const total = ref(0)
const loading = ref(false)
const loadingMore = ref(false)
const loadedOnce = ref(false)
const error = ref('')

const filterKind = ref<KindFilter>(props.kind === 'image' ? 'image' : '')
const q = ref('')
const selected = ref<CmsMedia | null>(null)
const justUploaded = ref<CmsMedia | null>(null)

const fileInput = ref<HTMLInputElement | null>(null)
const dragDepth = ref(0)
const isDragging = computed(() => dragDepth.value > 0)
const uploadingCount = ref(0)

const isImageOnly = computed(() => props.kind === 'image')
const effectiveKind = computed<KindFilter>(() => (isImageOnly.value ? 'image' : filterKind.value))
const canLoadMore = computed(() => items.value.length < total.value)

async function load(append = false) {
  if (append) {
    if (loadingMore.value || !canLoadMore.value) return
    loadingMore.value = true
  } else {
    loading.value = true
  }
  try {
    const qs = new URLSearchParams()
    if (effectiveKind.value) qs.set('kind', effectiveKind.value)
    if (q.value.trim()) qs.set('q', q.value.trim())
    qs.set('limit', String(PAGE_SIZE))
    qs.set('offset', String(append ? items.value.length : 0))
    const resp = await props.call<CmsMediaList>('GET', `/cms/media?${qs.toString()}`)
    const incoming = resp.items ?? []
    items.value = append ? [...items.value, ...incoming] : incoming
    total.value = resp.total ?? incoming.length
    loadedOnce.value = true
    error.value = ''
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : '加载图床列表失败'
  } finally {
    loading.value = false
    loadingMore.value = false
  }
}

let searchTimer: ReturnType<typeof setTimeout> | undefined
watch(
  () => props.open,
  (open) => {
    if (open) {
      filterKind.value = props.kind === 'image' ? 'image' : ''
      selected.value = null
      justUploaded.value = null
      error.value = ''
      dragDepth.value = 0
      window.addEventListener('paste', onModalPaste)
      load(false)
    } else {
      window.removeEventListener('paste', onModalPaste)
      clearTimeout(searchTimer)
    }
  },
)

watch(filterKind, () => {
  if (!props.open) return
  clearTimeout(searchTimer)
  load(false)
})

watch(q, () => {
  if (!props.open) return
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    load(false)
  }, 240)
})

function openFilePicker() {
  fileInput.value?.click()
}

function onFilesPicked(e: Event) {
  const input = e.target as HTMLInputElement
  const picked = input.files ? Array.from(input.files) : []
  input.value = ''
  if (picked.length) uploadFiles(picked)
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
  if (files.length) uploadFiles(files)
}

function onModalPaste(e: ClipboardEvent) {
  if (!props.open) return
  const files = extractFilesFromDataTransfer(e.clipboardData)
  if (!files.length) return
  e.preventDefault()
  uploadFiles(files)
}

async function uploadFiles(rawFiles: File[]) {
  const files = isImageOnly.value ? rawFiles.filter(isImageFile) : rawFiles
  if (isImageOnly.value && files.length < rawFiles.length) {
    toast(files.length ? '已自动跳过非图片文件' : '当前位置仅支持上传图片文件')
  }
  if (!files.length) return

  uploadingCount.value += files.length
  let lastUploaded: CmsMedia | null = null
  let lastErr = ''

  for (const file of files) {
    try {
      const media = await uploadCmsMedia(props.token, file)
      lastUploaded = media
    } catch (e) {
      lastErr = e instanceof ApiError ? e.message : '上传失败'
    } finally {
      uploadingCount.value = Math.max(0, uploadingCount.value - 1)
    }
  }

  if (lastUploaded) {
    justUploaded.value = lastUploaded
    selected.value = lastUploaded
    toast('上传成功，可点击「立即填入」或「确认选中」')
    await load(false)
  } else if (lastErr) {
    toast(lastErr)
  }
}

function pickAndClose(item: CmsMedia) {
  emit('select', item)
  emit('close')
}

function confirmSelected() {
  if (!selected.value) return
  pickAndClose(selected.value)
}

onBeforeUnmount(() => {
  window.removeEventListener('paste', onModalPaste)
  clearTimeout(searchTimer)
})
</script>

<template>
  <Modal
    :open="open"
    :title="title"
    :subtitle="isImageOnly ? '点击下方图片即可选中，也可以直接拖放、选择或 Ctrl+V 粘贴新图片上传。' : '点击下方资源即可选中，也可以直接拖放、选择或 Ctrl+V 粘贴新文件上传。'"
    wide
    @close="emit('close')"
  >
    <div class="picker">
      <input
        ref="fileInput"
        type="file"
        :accept="isImageOnly ? 'image/*' : undefined"
        multiple
        class="sr-input"
        @change="onFilesPicked"
      />

      <!-- 顶部上传条 -->
      <div
        class="picker-drop"
        :class="{ 'is-dragging': isDragging }"
        role="button"
        tabindex="0"
        @click="openFilePicker"
        @keydown.enter.prevent="openFilePicker"
        @keydown.space.prevent="openFilePicker"
        @dragenter.prevent="onDragEnter"
        @dragover.prevent="onDragOver"
        @dragleave.prevent="onDragLeave"
        @drop.prevent="onDrop"
      >
        <Icon name="image" :size="18" class="picker-drop__icon" />
        <span class="picker-drop__text">
          {{
            isDragging
              ? '松开即可上传'
              : uploadingCount > 0
                ? `正在上传 ${uploadingCount} 个文件…`
                : isImageOnly
                  ? '拖放图片到这里，Ctrl+V 粘贴，或点击选择图片上传'
                  : '拖放文件到这里，Ctrl+V 粘贴，或点击选择文件上传'
          }}
        </span>
        <button type="button" class="btn btn-sm btn-tonal" :disabled="uploadingCount > 0" @click.stop="openFilePicker">
          选择上传
        </button>
      </div>

      <!-- 上传完一键填入条 -->
      <div v-if="justUploaded" class="just-bar">
        <div class="just-bar__thumb">
          <img v-if="justUploaded.kind === 'image'" :src="justUploaded.url" :alt="justUploaded.filename" />
          <span v-else class="ext-mini">{{ fileExtensionLabel(justUploaded.filename, justUploaded.mime) }}</span>
        </div>
        <div class="just-bar__info">
          <span class="just-bar__name">{{ justUploaded.filename }}</span>
          <code class="just-bar__url">{{ justUploaded.url }}</code>
        </div>
        <button type="button" class="btn btn-sm btn-primary" @click="pickAndClose(justUploaded)">立即填入</button>
      </div>

      <!-- 搜索与筛选 -->
      <div class="picker-filters">
        <div v-if="!isImageOnly" class="type-switch picker-switch" role="group" aria-label="筛选资源类型">
          <button type="button" :class="{ 'is-active': filterKind === '' }" @click="filterKind = ''">全部</button>
          <button type="button" :class="{ 'is-active': filterKind === 'image' }" @click="filterKind = 'image'">图片</button>
          <button type="button" :class="{ 'is-active': filterKind === 'file' }" @click="filterKind = 'file'">附件</button>
        </div>
        <input
          v-model="q"
          class="text-input picker-search"
          type="search"
          placeholder="搜索文件名或路径"
          aria-label="搜索图床资源"
        />
      </div>

      <p v-if="error" class="form-flash form-flash--error">{{ error }}</p>
      <div v-else-if="loading && !loadedOnce" class="picker-grid">
        <div v-for="n in 8" :key="n" class="skeleton picker-skel" aria-hidden="true" />
      </div>
      <p v-else-if="!items.length" class="caption picker-empty">
        {{ q.trim() ? '没有找到匹配的图床资源。' : '图床里还没有可用的资源，可以先上传一个。' }}
      </p>

      <div v-else class="picker-grid" :class="{ 'is-loading': loading }">
        <button
          v-for="item in items"
          :key="item.id"
          type="button"
          class="picker-card"
          :class="{ 'is-selected': selected?.id === item.id }"
          @click="selected = item"
          @dblclick="pickAndClose(item)"
        >
          <div class="picker-card__media">
            <img v-if="item.kind === 'image'" :src="item.url" :alt="item.filename" loading="lazy" />
            <div v-else class="picker-card__ext">
              <span>{{ fileExtensionLabel(item.filename, item.mime) }}</span>
            </div>
            <span v-if="selected?.id === item.id" class="picker-card__check" aria-hidden="true">
              <Icon name="check" :size="14" />
            </span>
          </div>
          <div class="picker-card__meta">
            <span class="picker-card__name" :title="item.filename">{{ item.filename }}</span>
            <span class="caption picker-card__sub">
              <template v-if="item.kind === 'image' && item.width > 0 && item.height > 0">{{ item.width }}×{{ item.height }} · </template>
              {{ formatSize(item.size) }}
            </span>
          </div>
        </button>
      </div>

      <div v-if="canLoadMore" class="picker-more">
        <button type="button" class="btn btn-sm btn-outline" :disabled="loadingMore" @click="load(true)">
          {{ loadingMore ? '正在加载…' : `加载更多（${items.length} / ${total}）` }}
        </button>
      </div>

      <div class="modal-actions">
        <button type="button" class="btn" @click="emit('close')">取消</button>
        <button type="button" class="btn btn-primary" :disabled="!selected" @click="confirmSelected">确认选中</button>
      </div>
    </div>
  </Modal>
</template>

<style scoped>
.sr-input {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}
.picker {
  display: grid;
  gap: 12px;
}
.picker-drop {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  border: 1.5px dashed rgba(20, 20, 19, .2);
  border-radius: 16px;
  background: var(--md-surface-container-low);
  cursor: pointer;
  transition: border-color var(--motion-fast) var(--md-ease), background-color var(--motion-fast) var(--md-ease);
}
.picker-drop:hover,
.picker-drop.is-dragging {
  border-color: var(--color-accent);
  background: var(--md-primary-container);
}
.picker-drop__icon {
  color: var(--color-accent);
  flex: 0 0 auto;
}
.picker-drop__text {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  color: var(--color-ink);
}
.just-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 14px;
  background: var(--md-primary-container);
  color: var(--md-on-primary-container);
}
.just-bar__thumb {
  width: 40px;
  height: 30px;
  flex: 0 0 40px;
  border-radius: 8px;
  overflow: hidden;
  background: var(--md-surface-container-lowest);
  display: flex;
  align-items: center;
  justify-content: center;
}
.just-bar__thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.ext-mini {
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 600;
}
.just-bar__info {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 2px;
}
.just-bar__name {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.just-bar__url {
  opacity: .85;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-filters {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.picker-switch {
  min-width: 210px;
}
.picker-search {
  flex: 1 1 200px;
  min-height: 38px;
  padding: 6px 14px;
  border: 0;
  border-radius: 9999px;
  background: var(--md-surface-container-low);
}
.picker-search:focus {
  background: var(--md-surface-container-lowest);
  box-shadow: var(--md-elev-1), 0 0 0 2px rgba(91, 122, 74, .22);
}

.picker-empty {
  margin: 14px 0;
  text-align: center;
}
.picker-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  gap: 10px;
  max-height: 46dvh;
  overflow-y: auto;
  padding: 2px;
}
.picker-grid.is-loading {
  opacity: .65;
}
.picker-skel {
  height: 152px;
  border-radius: 14px;
}
.picker-card {
  display: flex;
  flex-direction: column;
  padding: 0;
  border: 2px solid transparent;
  border-radius: 14px;
  background: var(--md-surface-container-low);
  text-align: left;
  overflow: hidden;
  transition: border-color var(--motion-fast) var(--md-ease), box-shadow var(--motion-fast) var(--md-ease), background-color var(--motion-fast) var(--md-ease);
}
.picker-card:hover {
  background: var(--md-surface-container);
}
.picker-card.is-selected {
  border-color: var(--color-accent);
  background: var(--md-surface-container-lowest);
  box-shadow: var(--md-elev-1);
}
.picker-card__media {
  position: relative;
  width: 100%;
  aspect-ratio: 16 / 10;
  background: var(--md-surface-container);
  overflow: hidden;
}
.picker-card__media img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.picker-card__ext {
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-family: var(--font-mono);
  font-size: 13px;
  font-weight: 600;
  color: var(--color-ink);
}
.picker-card__check {
  position: absolute;
  top: 8px;
  right: 8px;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: var(--color-accent);
  color: #fff;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  box-shadow: var(--md-elev-1);
}
.picker-card__meta {
  padding: 8px 10px;
  display: grid;
  gap: 2px;
  min-width: 0;
}
.picker-card__name {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--color-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.picker-card__sub {
  font-size: 11.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.picker-more {
  display: flex;
  justify-content: center;
}

@media (max-width: 767px) {
  .picker-drop {
    flex-wrap: wrap;
  }
  .picker-switch {
    width: 100%;
  }
  .picker-grid {
    grid-template-columns: repeat(auto-fill, minmax(132px, 1fr));
  }
}

@media (prefers-reduced-motion: reduce) {
  .picker-drop,
  .picker-card {
    transition: none;
  }
}
</style>
