<script setup lang="ts">
// 文章可视化所见即所得编辑器：基于 Tiptap v3，与 Markdown 双向同步，降低排版记忆门槛。
import { EditorContent, useEditor } from '@tiptap/vue-3'
import Image from '@tiptap/extension-image'
import Placeholder from '@tiptap/extension-placeholder'
import StarterKit from '@tiptap/starter-kit'
import { TableKit } from '@tiptap/extension-table'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import type { CmsMedia } from '../api'
import { extractFilesFromDataTransfer } from '../cmsMedia'
import { markdownToVisualHtml, prosemirrorToMarkdown } from '../cmsVisualCodec'

const CODE_LANG_OPTIONS = [
  { value: 'plaintext', label: '纯文本' },
  { value: 'bash', label: 'Shell / Bash' },
  { value: 'go', label: 'Go' },
  { value: 'typescript', label: 'TypeScript' },
  { value: 'javascript', label: 'JavaScript' },
  { value: 'python', label: 'Python' },
  { value: 'json', label: 'JSON' },
  { value: 'yaml', label: 'YAML' },
  { value: 'sql', label: 'SQL' },
  { value: 'html', label: 'HTML' },
  { value: 'css', label: 'CSS' },
  { value: 'markdown', label: 'Markdown' },
  { value: 'diff', label: 'Diff' },
]

const props = defineProps<{
  modelValue: string
  placeholder?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
  'paste-files': [files: File[]]
}>()

let lastEmittedMarkdown = props.modelValue

const showLinkBar = ref(false)
const linkUrl = ref('')
const linkLabel = ref('')
const linkUrlInput = ref<HTMLInputElement | null>(null)

const editor = useEditor({
  content: markdownToVisualHtml(props.modelValue),
  extensions: [
    StarterKit.configure({
      heading: { levels: [1, 2, 3, 4] },
      codeBlock: {
        defaultLanguage: 'plaintext',
        enableTabIndentation: true,
        tabSize: 2,
      },
      link: {
        openOnClick: false,
        autolink: true,
        linkOnPaste: true,
        HTMLAttributes: {
          rel: 'noopener noreferrer nofollow',
          target: '_blank',
        },
      },
    }),
    Image.configure({
      inline: true,
      allowBase64: false,
    }),
    TableKit.configure({
      table: {
        resizable: false,
      },
    }),
    Placeholder.configure({
      placeholder:
        props.placeholder ||
        '在这里直接撰写或排版正文，选中文字即可加粗、设标题、建表格；也可输入 # + 空格、- + 空格等快捷格式',
    }),
  ],
  editorProps: {
    attributes: {
      class: 'visual-prose__inner md',
      'aria-label': '文章可视化编辑区',
    },
    handleDrop(_view, event) {
      const files = extractFilesFromDataTransfer(event.dataTransfer)
      if (files.length > 0) {
        // 交由外层统一上传逻辑处理并调用 insertMediaItem，避免重复上传。
        return true
      }
      return false
    },
    handlePaste(_view, event) {
      const files = extractFilesFromDataTransfer(event.clipboardData)
      if (files.length > 0) {
        event.preventDefault()
        emit('paste-files', files)
        return true
      }
      return false
    },
  },
  onUpdate({ editor: ed }) {
    const md = prosemirrorToMarkdown(ed.getJSON())
    lastEmittedMarkdown = md
    emit('update:modelValue', md)
  },
})

watch(
  () => props.modelValue,
  (nextVal) => {
    const ed = editor.value
    if (!ed || nextVal === lastEmittedMarkdown) return
    lastEmittedMarkdown = nextVal
    ed.commands.setContent(markdownToVisualHtml(nextVal), { emitUpdate: false })
  },
)

onBeforeUnmount(() => {
  editor.value?.destroy()
})

const inCodeBlock = computed(() => editor.value?.isActive('codeBlock') ?? false)
const inTable = computed(() => editor.value?.isActive('table') ?? false)
const currentCodeLang = computed(() => {
  const raw = String(editor.value?.getAttributes('codeBlock')?.language ?? '').trim().toLowerCase()
  return raw || 'plaintext'
})
const hasCustomCodeLang = computed(
  () => currentCodeLang.value !== 'plaintext' && !CODE_LANG_OPTIONS.some((item) => item.value === currentCodeLang.value),
)

function isHeading(level: 2 | 3 | 4): boolean {
  return editor.value?.isActive('heading', { level }) ?? false
}

function setParagraph() {
  editor.value?.chain().focus().setParagraph().run()
}

function toggleHeading(level: 2 | 3 | 4) {
  editor.value?.chain().focus().toggleHeading({ level }).run()
}

function setCodeLanguage(e: Event) {
  const val = (e.target as HTMLSelectElement).value
  editor.value?.chain().focus().updateAttributes('codeBlock', { language: val }).run()
}

function exitCodeBlock() {
  const ed = editor.value
  if (!ed) return
  if (!ed.commands.exitCode()) {
    ed.chain().focus().insertContentAt(ed.state.selection.$to.after(), { type: 'paragraph' }).run()
  }
}

function openLinkBar() {
  const ed = editor.value
  if (!ed) return
  if (showLinkBar.value) {
    showLinkBar.value = false
    return
  }
  const attrs = ed.getAttributes('link')
  const { from, to } = ed.state.selection
  linkUrl.value = String(attrs?.href ?? '')
  linkLabel.value = from !== to ? ed.state.doc.textBetween(from, to, '') : ''
  showLinkBar.value = true
  requestAnimationFrame(() => linkUrlInput.value?.focus())
}

function isSafeLinkUrl(raw: string): boolean {
  const trimmed = raw.trim()
  if (!trimmed) return false
  if (trimmed.startsWith('/') || trimmed.startsWith('#')) return true
  return /^https?:\/\//i.test(trimmed) || /^mailto:/i.test(trimmed)
}

function applyLink() {
  const ed = editor.value
  if (!ed) return
  const href = linkUrl.value.trim()
  if (!href) {
    ed.chain().focus().extendMarkRange('link').unsetLink().run()
    showLinkBar.value = false
    return
  }
  if (!isSafeLinkUrl(href)) return
  const text = linkLabel.value.trim()
  const { from, to } = ed.state.selection
  if (from === to) {
    ed.chain()
      .focus()
      .insertContent({
        type: 'text',
        text: text || href,
        marks: [{ type: 'link', attrs: { href } }],
      })
      .run()
  } else {
    ed.chain().focus().extendMarkRange('link').setLink({ href }).run()
  }
  showLinkBar.value = false
}

function removeLink() {
  editor.value?.chain().focus().extendMarkRange('link').unsetLink().run()
  showLinkBar.value = false
}

function insertTableBlock() {
  editor.value?.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()
}

function insertMediaItem(item: Pick<CmsMedia, 'kind' | 'filename' | 'url'>) {
  const ed = editor.value
  if (!ed) return
  if (item.kind === 'image') {
    ed.chain().focus().setImage({ src: item.url, alt: item.filename || '配图' }).run()
    return
  }
  const label = item.filename || '下载附件'
  ed.chain()
    .focus()
    .insertContent([
      {
        type: 'text',
        text: label,
        marks: [{ type: 'link', attrs: { href: item.url } }],
      },
      { type: 'text', text: ' ' },
    ])
    .run()
}

function focus() {
  editor.value?.commands.focus()
}

defineExpose({ insertMediaItem, focus })
</script>

<template>
  <div class="visual-editor">
    <div class="visual-toolbar" role="toolbar" aria-label="文章排版工具栏">
      <div class="vtool-group">
        <button
          type="button"
          class="vtool-btn"
          title="撤销"
          :disabled="!editor?.can().chain().focus().undo().run()"
          @click="editor?.chain().focus().undo().run()"
        >
          撤销
        </button>
        <button
          type="button"
          class="vtool-btn"
          title="重做"
          :disabled="!editor?.can().chain().focus().redo().run()"
          @click="editor?.chain().focus().redo().run()"
        >
          重做
        </button>
      </div>

      <span class="vtool-sep" aria-hidden="true" />

      <div class="vtool-group">
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': editor?.isActive('paragraph') }"
          @click="setParagraph"
        >
          正文
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': isHeading(2) }"
          title="一级小节标题"
          @click="toggleHeading(2)"
        >
          H2
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': isHeading(3) }"
          title="二级小节标题"
          @click="toggleHeading(3)"
        >
          H3
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': isHeading(4) }"
          title="三级小节标题"
          @click="toggleHeading(4)"
        >
          H4
        </button>
      </div>

      <span class="vtool-sep" aria-hidden="true" />

      <div class="vtool-group">
        <button
          type="button"
          class="vtool-btn vtool-btn--bold"
          :class="{ 'is-active': editor?.isActive('bold') }"
          @click="editor?.chain().focus().toggleBold().run()"
        >
          粗体
        </button>
        <button
          type="button"
          class="vtool-btn vtool-btn--italic"
          :class="{ 'is-active': editor?.isActive('italic') }"
          @click="editor?.chain().focus().toggleItalic().run()"
        >
          斜体
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': editor?.isActive('strike') }"
          @click="editor?.chain().focus().toggleStrike().run()"
        >
          删除线
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': editor?.isActive('code') }"
          @click="editor?.chain().focus().toggleCode().run()"
        >
          行内代码
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': showLinkBar || editor?.isActive('link') }"
          @click="openLinkBar"
        >
          链接
        </button>
      </div>

      <span class="vtool-sep" aria-hidden="true" />

      <div class="vtool-group">
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': editor?.isActive('bulletList') }"
          @click="editor?.chain().focus().toggleBulletList().run()"
        >
          无序列表
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': editor?.isActive('orderedList') }"
          @click="editor?.chain().focus().toggleOrderedList().run()"
        >
          有序列表
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': editor?.isActive('blockquote') }"
          @click="editor?.chain().focus().toggleBlockquote().run()"
        >
          引用
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': inCodeBlock }"
          @click="editor?.chain().focus().toggleCodeBlock().run()"
        >
          代码块
        </button>
        <button
          type="button"
          class="vtool-btn"
          @click="editor?.chain().focus().setHorizontalRule().run()"
        >
          分割线
        </button>
        <button
          type="button"
          class="vtool-btn"
          :class="{ 'is-active': inTable }"
          @click="insertTableBlock"
        >
          表格
        </button>
      </div>
    </div>

    <div v-if="showLinkBar" class="visual-subbar visual-subbar--link">
      <input
        ref="linkUrlInput"
        v-model="linkUrl"
        class="text-input vsub-input"
        type="url"
        placeholder="输入链接地址（如 https://... 或 /posts/...）"
        @keydown.enter.prevent.stop="applyLink"
      />
      <input
        v-model="linkLabel"
        class="text-input vsub-input vsub-input--label"
        type="text"
        placeholder="显示文字（可选）"
        @keydown.enter.prevent.stop="applyLink"
      />
      <div class="vsub-actions">
        <button type="button" class="btn btn-sm btn-primary" :disabled="!!linkUrl.trim() && !isSafeLinkUrl(linkUrl)" @click="applyLink">
          应用
        </button>
        <button v-if="editor?.isActive('link')" type="button" class="btn btn-sm" @click="removeLink">
          取消链接
        </button>
        <button type="button" class="btn btn-sm" @click="showLinkBar = false">收起</button>
      </div>
    </div>

    <div v-if="inCodeBlock" class="visual-subbar">
      <label class="vsub-label" for="v-code-lang">代码语言</label>
      <select id="v-code-lang" class="select-input vsub-select" :value="currentCodeLang" @change="setCodeLanguage">
        <option v-for="opt in CODE_LANG_OPTIONS" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
        <option v-if="hasCustomCodeLang" :value="currentCodeLang">{{ currentCodeLang }}</option>
      </select>
      <button type="button" class="btn btn-sm" @click="exitCodeBlock">跳出代码块</button>
      <span class="vsub-hint t-micro">超长代码（超过 24 行）在前台会自动折叠显示</span>
    </div>

    <div v-if="inTable" class="visual-subbar">
      <span class="vsub-label">表格操作</span>
      <button type="button" class="btn btn-sm" @click="editor?.chain().focus().addRowAfter().run()">下方加行</button>
      <button type="button" class="btn btn-sm" @click="editor?.chain().focus().deleteRow().run()">删行</button>
      <button type="button" class="btn btn-sm" @click="editor?.chain().focus().addColumnAfter().run()">右侧加列</button>
      <button type="button" class="btn btn-sm" @click="editor?.chain().focus().deleteColumn().run()">删列</button>
      <button type="button" class="btn btn-sm btn-danger" @click="editor?.chain().focus().deleteTable().run()">删表</button>
    </div>

    <EditorContent :editor="editor" class="visual-prose" />
  </div>
</template>

<style scoped>
.visual-editor {
  display: flex;
  flex-direction: column;
  min-height: 440px;
  border-radius: 16px;
  border: 1px solid rgba(20, 20, 19, 0.1);
  background: var(--md-surface-container-lowest, #ffffff);
  overflow: hidden;
}

.visual-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 10px 12px;
  border-bottom: 1px solid rgba(20, 20, 19, 0.08);
  background: var(--md-surface-container-low);
}

.vtool-group {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}

.vtool-sep {
  width: 1px;
  height: 18px;
  margin: 0 2px;
  background: rgba(20, 20, 19, 0.12);
}

.vtool-btn {
  appearance: none;
  -webkit-appearance: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 30px;
  padding: 4px 10px;
  border: 1px solid transparent;
  border-radius: 9999px;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1;
  cursor: pointer;
  white-space: nowrap;
  transition:
    background-color 160ms var(--md-ease),
    color 160ms ease,
    border-color 160ms var(--md-ease);
}

.vtool-btn--bold {
  font-weight: 700;
}

.vtool-btn--italic {
  font-style: italic;
}

.vtool-btn:hover:not(:disabled) {
  background: rgba(20, 20, 19, 0.06);
  color: var(--color-ink);
}

.vtool-btn:disabled {
  opacity: 0.36;
  cursor: not-allowed;
}

.vtool-btn.is-active {
  background: var(--color-ink);
  color: var(--color-surface);
}

.visual-subbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-bottom: 1px solid rgba(20, 20, 19, 0.08);
  background: rgba(240, 239, 233, 0.65);
}

.vsub-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--color-ink);
}

.vsub-input {
  flex: 1 1 220px;
  min-height: 34px;
  padding: 6px 12px;
  font-size: 13px;
}

.vsub-input--label {
  flex: 0 1 160px;
}

.vsub-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.vsub-select {
  min-width: 148px;
  min-height: 32px;
  padding: 4px 28px 4px 10px;
  font-size: 12.5px;
}

.vsub-hint {
  color: var(--color-muted);
}

.visual-prose {
  flex: 1;
  min-height: 360px;
  max-height: 540px;
  overflow-y: auto;
  cursor: text;
}

.visual-prose :deep(.visual-prose__inner) {
  min-height: 360px;
  padding: 18px 22px;
  outline: none;
  font-size: 15px;
  line-height: 1.78;
  color: var(--color-ink);
}

.visual-prose :deep(p.is-editor-empty:first-child::before) {
  content: attr(data-placeholder);
  float: left;
  height: 0;
  color: var(--color-muted);
  pointer-events: none;
}

.visual-prose :deep(h1),
.visual-prose :deep(h2),
.visual-prose :deep(h3),
.visual-prose :deep(h4) {
  margin: 1.15em 0 0.48em;
  font-weight: 600;
  line-height: 1.32;
  letter-spacing: -0.02em;
}

.visual-prose :deep(h1:first-child),
.visual-prose :deep(h2:first-child),
.visual-prose :deep(h3:first-child),
.visual-prose :deep(h4:first-child) {
  margin-top: 0;
}

.visual-prose :deep(h2) {
  font-size: 1.4em;
}

.visual-prose :deep(h3) {
  font-size: 1.18em;
}

.visual-prose :deep(h4) {
  font-size: 1.05em;
}

.visual-prose :deep(p) {
  margin: 0.72em 0;
}

.visual-prose :deep(p:first-child) {
  margin-top: 0;
}

.visual-prose :deep(blockquote) {
  margin: 1em 0;
  padding: 10px 14px;
  border-left: 3px solid var(--color-accent);
  border-radius: 0 10px 10px 0;
  background: var(--md-surface-container-low);
  color: var(--color-text-secondary);
}

.visual-prose :deep(pre) {
  margin: 1em 0;
  padding: 14px 16px;
  border-radius: 12px;
  background: #181a1f;
  color: #eceae3;
  font-family: var(--font-mono);
  font-size: 13px;
  line-height: 1.65;
  overflow-x: auto;
}

.visual-prose :deep(pre code) {
  background: none;
  padding: 0;
  color: inherit;
  font-size: inherit;
}

.visual-prose :deep(hr) {
  border: 0;
  height: 1px;
  margin: 1.6em 0;
  background: rgba(20, 20, 19, 0.14);
}

.visual-prose :deep(img) {
  max-width: 100%;
  height: auto;
  border-radius: 12px;
  margin: 10px 0;
  display: block;
}

.visual-prose :deep(table) {
  width: 100%;
  margin: 1em 0;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 13.5px;
}

.visual-prose :deep(th),
.visual-prose :deep(td) {
  min-width: 72px;
  padding: 8px 10px;
  border: 1px solid rgba(20, 20, 19, 0.16);
  vertical-align: top;
}

.visual-prose :deep(th) {
  font-weight: 600;
  background: var(--md-surface-container-low);
}

.visual-prose :deep(.selectedCell) {
  background: rgba(91, 122, 74, 0.12);
}

@media (max-width: 767px) {
  .visual-editor {
    min-height: 320px;
  }
  .visual-toolbar {
    padding: 8px;
    gap: 4px;
  }
  .vtool-sep {
    display: none;
  }
  .visual-prose {
    min-height: 240px;
    max-height: 380px;
  }
  .visual-prose :deep(.visual-prose__inner) {
    min-height: 240px;
    padding: 14px;
  }
}
</style>
