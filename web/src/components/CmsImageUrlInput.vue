<script setup lang="ts">
// 官网首页编排共用的图片地址输入条：支持手动输入、直传图片、拖放/粘贴上传与从图床挑选。
import { computed, ref, watch } from 'vue'
import { ApiError, uploadCmsMedia } from '../api'
import { extractFilesFromDataTransfer, isImageFile } from '../cmsMedia'
import { toast } from '../toast'

const props = withDefaults(
  defineProps<{
    modelValue: string
    token: string
    inputId?: string
    placeholder?: string
    maxlength?: number
  }>(),
  {
    inputId: undefined,
    placeholder: '支持 https:// 或 / 开头的站内路径',
    maxlength: 512,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  pick: []
}>()

const fileInput = ref<HTMLInputElement | null>(null)
const uploading = ref(false)
const dragDepth = ref(0)
const isDragging = computed(() => dragDepth.value > 0)
const previewFailed = ref(false)

const trimmedUrl = computed(() => props.modelValue.trim())
const canPreview = computed(() => {
  const u = trimmedUrl.value
  if (!u) return false
  if (u.startsWith('/') && !u.startsWith('//')) return true
  return /^https?:\/\//i.test(u)
})

watch(trimmedUrl, () => {
  previewFailed.value = false
})

function onInput(e: Event) {
  emit('update:modelValue', (e.target as HTMLInputElement).value)
}

function triggerUpload() {
  fileInput.value?.click()
}

function onFilePicked(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) void handleUpload(file)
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
  const image = files.find(isImageFile)
  if (!image) {
    if (files.length) toast('此处仅支持图片文件')
    return
  }
  void handleUpload(image)
}

function onPaste(e: ClipboardEvent) {
  const files = extractFilesFromDataTransfer(e.clipboardData)
  if (!files.length) return
  e.preventDefault()
  const image = files.find(isImageFile)
  if (!image) {
    toast('此处仅支持粘贴图片文件')
    return
  }
  void handleUpload(image)
}

async function handleUpload(file: File) {
  if (!isImageFile(file)) {
    toast('此处仅支持图片文件')
    return
  }
  if (uploading.value) return
  uploading.value = true
  try {
    const media = await uploadCmsMedia(props.token, file)
    emit('update:modelValue', media.url)
    previewFailed.value = false
    toast('图片已上传并填入')
  } catch (e) {
    toast(e instanceof ApiError ? e.message : '图片上传失败')
  } finally {
    uploading.value = false
  }
}
</script>

<template>
  <div
    class="img-field"
    :class="{ 'is-dragging': isDragging }"
    @dragenter.prevent="onDragEnter"
    @dragover.prevent="onDragOver"
    @dragleave.prevent="onDragLeave"
    @drop.prevent="onDrop"
    @paste="onPaste"
  >
    <input ref="fileInput" type="file" accept="image/*" class="sr-input" @change="onFilePicked" />
    <div class="img-field__row">
      <input
        :id="inputId"
        :value="modelValue"
        class="text-input mono img-field__input"
        :maxlength="maxlength"
        :placeholder="placeholder"
        @input="onInput"
      />
      <button type="button" class="btn btn-sm" :disabled="uploading" @click="triggerUpload">
        {{ uploading ? '上传中' : '上传' }}
      </button>
      <button type="button" class="btn btn-sm btn-outline" @click="emit('pick')">图床</button>
    </div>

    <div v-if="canPreview" class="img-field__preview">
      <img
        v-if="!previewFailed"
        :src="trimmedUrl"
        alt="配图预览"
        class="img-field__thumb"
        @error="previewFailed = true"
      />
      <span v-else class="caption">预览失败</span>
      <code class="img-field__url">{{ trimmedUrl }}</code>
      <button type="button" class="btn btn-sm btn-ghost" @click="emit('update:modelValue', '')">清除</button>
    </div>
  </div>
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
.img-field {
  display: grid;
  gap: 6px;
  padding: 4px;
  margin: -4px;
  border-radius: 14px;
  border: 1.5px dashed transparent;
  transition: border-color var(--motion-fast) var(--md-ease), background-color var(--motion-fast) var(--md-ease);
}
.img-field.is-dragging {
  border-color: var(--color-accent);
  background: var(--md-primary-container);
}
.img-field__row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.img-field__input {
  flex: 1 1 180px;
}
.mono {
  font-family: var(--font-mono);
  font-size: 13px;
}
.img-field__preview {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 10px;
  background: var(--md-surface-container-low);
}
.img-field__thumb {
  width: 48px;
  height: 32px;
  flex: 0 0 48px;
  border-radius: 6px;
  object-fit: cover;
  display: block;
  background: var(--md-surface-container);
}
.img-field__url {
  flex: 1;
  min-width: 0;
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (prefers-reduced-motion: reduce) {
  .img-field {
    transition: none;
  }
}
</style>
