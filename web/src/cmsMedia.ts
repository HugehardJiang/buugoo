// 图床前端共用的剪贴板复制、Markdown 格式化与拖放/粘贴文件提取工具。
import type { CmsMedia } from './api'
import { toast } from './toast'

// escapeMdLabel 转义 Markdown alt 或链接文字中的换行与方括号。
export function escapeMdLabel(text: string, fallback = '图片'): string {
  const cleaned = text.replace(/[\r\n]+/g, ' ').trim()
  if (!cleaned) return fallback
  return cleaned.replace(/\[/g, '\\[').replace(/\]/g, '\\]')
}

// mediaToMarkdown 将图床条目格式化为图片或附件链接的 Markdown。
export function mediaToMarkdown(item: Pick<CmsMedia, 'kind' | 'filename' | 'url'>): string {
  if (item.kind === 'image') {
    return `![${escapeMdLabel(item.filename, '图片')}](${item.url})`
  }
  return `[${escapeMdLabel(item.filename, '附件')}](${item.url})`
}

// mediaDirectUrl 生成带当前站点的完整直链；非站内路径则原样返回。
export function mediaDirectUrl(url: string): string {
  if (url.startsWith('/') && typeof location !== 'undefined') {
    return `${location.origin}${url}`
  }
  return url
}

// copyText 复制文本到剪贴板，返回是否成功。
export async function copyText(text: string): Promise<boolean> {
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // 降级尝试 execCommand
    }
  }
  if (typeof document === 'undefined') return false
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.left = '-9999px'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    return ok
  } catch {
    return false
  }
}

// copyMediaDirectUrl 复制完整直链，失败时降级复制相对路径并提示。
export async function copyMediaDirectUrl(url: string): Promise<void> {
  const full = mediaDirectUrl(url)
  if (await copyText(full)) {
    toast('已复制直链')
    return
  }
  if (full !== url && (await copyText(url))) {
    toast(`已降级复制站内路径：${url}`)
    return
  }
  toast(`复制失败，请手动复制：${url}`)
}

// copyMediaMarkdown 复制资源的 Markdown 引用语法。
export async function copyMediaMarkdown(item: Pick<CmsMedia, 'kind' | 'filename' | 'url'>): Promise<void> {
  const md = mediaToMarkdown(item)
  if (await copyText(md)) {
    toast('已复制 Markdown')
    return
  }
  toast(`复制失败，内容为：${md}`)
}

// fileExtensionLabel 提取文件扩展名徽章文案。
export function fileExtensionLabel(filename: string, mime?: string): string {
  const idx = filename.lastIndexOf('.')
  if (idx > 0 && idx < filename.length - 1) {
    const ext = filename.slice(idx + 1).trim().toUpperCase()
    if (ext && ext.length <= 8) return ext
  }
  if (mime && mime.includes('/')) {
    const sub = mime.split('/')[1]?.split('+')[0]?.trim().toUpperCase()
    if (sub && sub.length <= 8) return sub
  }
  return 'FILE'
}

// extractFilesFromDataTransfer 从拖放或粘贴事件的数据对象中提取文件列表。
export function extractFilesFromDataTransfer(dt: DataTransfer | null): File[] {
  if (!dt) return []
  const out: File[] = []
  if (dt.items && dt.items.length > 0) {
    for (let i = 0; i < dt.items.length; i++) {
      const item = dt.items[i]
      if (item.kind === 'file') {
        const f = item.getAsFile()
        if (f) out.push(f)
      }
    }
    if (out.length > 0) return out
  }
  if (dt.files && dt.files.length > 0) {
    for (let i = 0; i < dt.files.length; i++) {
      const f = dt.files.item(i)
      if (f) out.push(f)
    }
  }
  return out
}

// isImageFile 判断文件是否为图片（兼顾无 MIME 时的扩展名兜底）。
export function isImageFile(file: File): boolean {
  if (file.type) return file.type.startsWith('image/')
  return /\.(png|jpe?g|gif|webp|avif|svg|bmp|ico)$/i.test(file.name)
}
