// 文章可视化编辑器与 Markdown 之间的双向编解码工具：兼容标题、列表、引用、代码块、表格、图片与数学公式。
import type { JSONContent } from '@tiptap/core'
import DOMPurify from 'dompurify'
import MarkdownIt from 'markdown-it'

const visualMd = new MarkdownIt({ html: false, linkify: true, breaks: true })

function escapeHtml(text: string): string {
  return text.replace(/[&<>"]/g, (ch) => {
    switch (ch) {
      case '&':
        return '&amp;'
      case '<':
        return '&lt;'
      case '>':
        return '&gt;'
      default:
        return '&quot;'
    }
  })
}

// maskMathOutsideCode 保护非代码区域内的 $...$ 与 $$...$$ 公式，避免纯 Markdown 解析器将公式中的下划线或星号误识别为斜体/加粗。
function maskMathOutsideCode(src: string): { text: string; restore: (html: string) => string } {
  const mathTokens: string[] = []
  let out = ''
  let i = 0
  let atLineStart = true

  while (i < src.length) {
    // 跳过围栏代码块 ``` 或 ~~~
    if (atLineStart) {
      const rest = src.slice(i)
      const fenceMatch = rest.match(/^[ \t]{0,3}(`{3,}|~{3,})/)
      if (fenceMatch) {
        const fenceChar = fenceMatch[1][0]
        const fenceLen = fenceMatch[1].length
        const openEnd = src.indexOf('\n', i)
        if (openEnd === -1) {
          out += src.slice(i)
          break
        }
        let cursor = openEnd + 1
        let closeIdx = -1
        while (cursor < src.length) {
          const lineEnd = src.indexOf('\n', cursor)
          const line = lineEnd === -1 ? src.slice(cursor) : src.slice(cursor, lineEnd)
          const trimmed = line.replace(/^[ \t]{0,3}/, '')
          if (
            trimmed.startsWith(fenceChar.repeat(fenceLen)) &&
            trimmed.slice(fenceLen).replace(new RegExp(`^${fenceChar}*`), '').trim() === ''
          ) {
            closeIdx = lineEnd === -1 ? src.length : lineEnd + 1
            break
          }
          if (lineEnd === -1) break
          cursor = lineEnd + 1
        }
        const blockEnd = closeIdx === -1 ? src.length : closeIdx
        out += src.slice(i, blockEnd)
        i = blockEnd
        atLineStart = true
        continue
      }
    }

    // 跳过行内代码 `...`
    if (src[i] === '`') {
      let tickLen = 1
      while (src[i + tickLen] === '`') tickLen++
      const opener = '`'.repeat(tickLen)
      const closePos = src.indexOf(opener, i + tickLen)
      if (closePos !== -1) {
        const end = closePos + tickLen
        out += src.slice(i, end)
        i = end
        atLineStart = false
        continue
      }
    }

    // 转义 \$ 按原文保留
    if (src[i] === '\\' && src[i + 1] === '$') {
      out += '\\$'
      i += 2
      atLineStart = false
      continue
    }

    // 识别块级公式 $$...$$
    if (src[i] === '$' && src[i + 1] === '$') {
      const closePos = src.indexOf('$$', i + 2)
      if (closePos !== -1 && src[closePos - 1] !== '\\') {
        const idx = mathTokens.length
        mathTokens.push(src.slice(i, closePos + 2))
        out += `BUUGOOMATHTOKEN${idx}END`
        i = closePos + 2
        atLineStart = src[i - 1] === '\n'
        continue
      }
    }

    // 识别行内公式 $...$（不跨行且首尾不直接邻接空格）
    if (src[i] === '$' && src[i + 1] !== '$' && src[i + 1] && !/\s/.test(src[i + 1])) {
      let j = i + 1
      let closed = -1
      while (j < src.length && src[j] !== '\n') {
        if (src[j] === '\\' && j + 1 < src.length) {
          j += 2
          continue
        }
        if (src[j] === '$' && src[j + 1] !== '$' && !/\s/.test(src[j - 1])) {
          closed = j
          break
        }
        j++
      }
      if (closed !== -1) {
        const idx = mathTokens.length
        mathTokens.push(src.slice(i, closed + 1))
        out += `BUUGOOMATHTOKEN${idx}END`
        i = closed + 1
        atLineStart = false
        continue
      }
    }

    const ch = src[i]
    out += ch
    atLineStart = ch === '\n'
    i++
  }

  return {
    text: out,
    restore: (html: string) =>
      html.replace(/BUUGOOMATHTOKEN(\d+)END/g, (_, rawIdx) => {
        const token = mathTokens[Number(rawIdx)] ?? ''
        return escapeHtml(token)
      }),
  }
}

// markdownToVisualHtml 将 Markdown 转为适合 Tiptap 可视化编辑器的安全 HTML（保留公式原文与代码语言类）。
export function markdownToVisualHtml(markdown: string): string {
  const normalized = markdown.replace(/\r\n?/g, '\n')
  if (!normalized.trim()) return ''
  const { text, restore } = maskMathOutsideCode(normalized)
  const rawHtml = restore(visualMd.render(text))
  return DOMPurify.sanitize(rawHtml, {
    USE_PROFILES: { html: true },
    ADD_ATTR: ['target', 'rel', 'colspan', 'rowspan'],
  })
}

type InlineMark = NonNullable<JSONContent['marks']>[number]

const MARK_ORDER = ['link', 'bold', 'italic', 'strike'] as const
type OrderedMarkType = (typeof MARK_ORDER)[number]

function markSignature(mark: InlineMark): string {
  if (mark.type === 'link') {
    return `link:${String(mark.attrs?.href ?? '')}:${String(mark.attrs?.title ?? '')}`
  }
  return mark.type
}

function wrapWithSpacesOutside(content: string, open: string, close: string): string {
  if (!content) return ''
  const match = content.match(/^(\s*)([\s\S]*?)(\s*)$/)
  if (!match || !match[2]) return content
  return `${match[1]}${open}${match[2]}${close}${match[3]}`
}

function formatInlineCode(text: string): string {
  if (!text) return ''
  let maxRun = 0
  const matches = text.match(/`+/g)
  if (matches) {
    for (const run of matches) {
      if (run.length > maxRun) maxRun = run.length
    }
  }
  const fence = '`'.repeat(maxRun + 1)
  const needsPad = text.startsWith('`') || text.endsWith('`') || (text.startsWith(' ') && text.endsWith(' ') && text.trim() !== '')
  return needsPad ? `${fence} ${text} ${fence}` : `${fence}${text}${fence}`
}

function formatImage(attrs: Record<string, unknown> | undefined): string {
  const src = String(attrs?.src ?? '').trim()
  if (!src) return ''
  const alt = String(attrs?.alt ?? '').replace(/[\[\]\r\n]/g, ' ').trim()
  const title = String(attrs?.title ?? '').replace(/"/g, '\\"').trim()
  return title ? `![${alt}](${src} "${title}")` : `![${alt}](${src})`
}

function stripMarkType(nodes: JSONContent[], markType: OrderedMarkType, sig: string): JSONContent[] {
  return nodes.map((node) => {
    if (!node.marks?.length) return node
    return {
      ...node,
      marks: node.marks.filter((m) => !(m.type === markType && markSignature(m) === sig)),
    }
  })
}

function renderInlineLeaf(node: JSONContent, inTableCell: boolean): string {
  if (node.type === 'hardBreak') {
    return inTableCell ? '<br>' : '\n'
  }
  if (node.type === 'image') {
    return formatImage(node.attrs)
  }
  if (node.type !== 'text') {
    return ''
  }
  const raw = node.text ?? ''
  const hasCode = node.marks?.some((m) => m.type === 'code') ?? false
  if (hasCode) {
    return formatInlineCode(raw)
  }
  return inTableCell ? escapeTablePipes(raw) : raw
}

function escapeTablePipes(text: string): string {
  return text.replace(/\|/g, '\\|')
}

function renderInlineNodes(nodes: JSONContent[] | undefined, inTableCell = false, depth = 0): string {
  if (!nodes?.length) return ''
  if (depth >= MARK_ORDER.length) {
    return nodes.map((n) => renderInlineLeaf(n, inTableCell)).join('')
  }

  const markType = MARK_ORDER[depth]
  let out = ''
  let i = 0

  while (i < nodes.length) {
    const current = nodes[i]
    const targetMark = current.marks?.find((m) => m.type === markType)
    if (!targetMark) {
      let j = i + 1
      while (j < nodes.length && !nodes[j].marks?.some((m) => m.type === markType)) {
        j++
      }
      out += renderInlineNodes(nodes.slice(i, j), inTableCell, depth + 1)
      i = j
      continue
    }

    const sig = markSignature(targetMark)
    let j = i + 1
    while (j < nodes.length && nodes[j].marks?.some((m) => markSignature(m) === sig)) {
      j++
    }
    const stripped = stripMarkType(nodes.slice(i, j), markType, sig)
    const inner = renderInlineNodes(stripped, inTableCell, depth + 1)
    if (markType === 'bold') {
      out += wrapWithSpacesOutside(inner, '**', '**')
    } else if (markType === 'italic') {
      out += wrapWithSpacesOutside(inner, '*', '*')
    } else if (markType === 'strike') {
      out += wrapWithSpacesOutside(inner, '~~', '~~')
    } else if (markType === 'link') {
      const href = String(targetMark.attrs?.href ?? '').trim()
      const title = String(targetMark.attrs?.title ?? '').replace(/"/g, '\\"').trim()
      if (!href) {
        out += inner
      } else {
        out += title ? `[${inner}](${href} "${title}")` : `[${inner}](${href})`
      }
    }
    i = j
  }

  return out
}

function renderListItem(node: JSONContent, prefix: string, continuationIndent: string): string {
  const children = node.content ?? []
  if (children.length === 0) return prefix.trimEnd()

  const lines: string[] = []
  children.forEach((child, idx) => {
    if (child.type === 'paragraph') {
      const body = renderInlineNodes(child.content)
      if (idx === 0) {
        const subLines = body.split('\n')
        lines.push(`${prefix}${subLines[0] ?? ''}`)
        for (let k = 1; k < subLines.length; k++) {
          lines.push(subLines[k] ? `${continuationIndent}${subLines[k]}` : '')
        }
      } else {
        const block = renderBlocks([child]).replace(/\n/g, `\n${continuationIndent}`)
        lines.push('')
        lines.push(`${continuationIndent}${block}`)
      }
      return
    }

    if (child.type === 'bulletList' || child.type === 'orderedList') {
      const nested = renderBlock(child)
      const nestedLines = nested.split('\n').map((l) => (l ? `${continuationIndent}${l}` : ''))
      if (idx === 0) {
        lines.push(prefix.trimEnd())
      }
      lines.push(...nestedLines)
      return
    }

    const rendered = renderBlock(child)
    const indented = rendered
      .split('\n')
      .map((l) => (l ? `${continuationIndent}${l}` : ''))
      .join('\n')
    if (idx === 0) {
      lines.push(prefix.trimEnd())
    } else {
      lines.push('')
    }
    lines.push(indented)
  })

  return lines.join('\n')
}

function renderTable(node: JSONContent): string {
  const rows = (node.content ?? []).filter((r) => r.type === 'tableRow')
  if (rows.length === 0) return ''

  const matrix = rows.map((row) =>
    (row.content ?? []).map((cell) => {
      const cellBlocks = (cell.content ?? [])
        .map((blk) => {
          if (blk.type === 'paragraph') return renderInlineNodes(blk.content, true)
          if (blk.type === 'codeBlock') return formatInlineCode(collectPlainText(blk.content))
          return renderBlock(blk).replace(/\n+/g, '<br>')
        })
        .filter((part) => part !== '')
      return cellBlocks.join('<br>').replace(/\n/g, '<br>').trim()
    }),
  )

  const colCount = Math.max(1, ...matrix.map((r) => r.length))
  const padRow = (cells: string[]) => {
    const padded = [...cells]
    while (padded.length < colCount) padded.push('')
    return `| ${padded.join(' | ')} |`
  }

  const lines: string[] = []
  lines.push(padRow(matrix[0] ?? []))
  lines.push(`| ${Array.from({ length: colCount }, () => '---').join(' | ')} |`)
  for (let r = 1; r < matrix.length; r++) {
    lines.push(padRow(matrix[r]))
  }
  return lines.join('\n')
}

function collectPlainText(nodes: JSONContent[] | undefined): string {
  if (!nodes?.length) return ''
  return nodes
    .map((n) => {
      if (n.type === 'text') return n.text ?? ''
      if (n.type === 'hardBreak') return '\n'
      return collectPlainText(n.content)
    })
    .join('')
}

function renderBlock(node: JSONContent): string {
  switch (node.type) {
    case 'paragraph':
      return renderInlineNodes(node.content)
    case 'heading': {
      const rawLevel = Number(node.attrs?.level ?? 2)
      const level = Number.isFinite(rawLevel) ? Math.min(6, Math.max(1, Math.round(rawLevel))) : 2
      return `${'#'.repeat(level)} ${renderInlineNodes(node.content)}`.trimEnd()
    }
    case 'blockquote': {
      const inner = renderBlocks(node.content)
      if (!inner) return '>'
      return inner
        .split('\n')
        .map((line) => (line === '' ? '>' : `> ${line}`))
        .join('\n')
    }
    case 'bulletList': {
      const items = (node.content ?? []).filter((c) => c.type === 'listItem')
      return items.map((item) => renderListItem(item, '- ', '  ')).join('\n')
    }
    case 'orderedList': {
      const startNum = Number(node.attrs?.start ?? 1)
      const base = Number.isFinite(startNum) && startNum > 0 ? Math.floor(startNum) : 1
      const items = (node.content ?? []).filter((c) => c.type === 'listItem')
      return items
        .map((item, idx) => {
          const marker = `${base + idx}. `
          return renderListItem(item, marker, ' '.repeat(marker.length))
        })
        .join('\n')
    }
    case 'codeBlock': {
      const lang = String(node.attrs?.language ?? '').trim()
      const code = collectPlainText(node.content).replace(/\r\n?/g, '\n').replace(/\n$/, '')
      let maxRun = 0
      const matches = code.match(/`+/g)
      if (matches) {
        for (const run of matches) {
          if (run.length > maxRun) maxRun = run.length
        }
      }
      const fence = '`'.repeat(Math.max(3, maxRun + 1))
      return `${fence}${lang}\n${code}\n${fence}`
    }
    case 'horizontalRule':
      return '---'
    case 'image':
      return formatImage(node.attrs)
    case 'table':
      return renderTable(node)
    default:
      if (node.content?.length) {
        return renderBlocks(node.content)
      }
      return ''
  }
}

function renderBlocks(nodes: JSONContent[] | undefined): string {
  if (!nodes?.length) return ''
  if (nodes.length === 1 && nodes[0].type === 'paragraph' && !(nodes[0].content?.length)) {
    return ''
  }
  const parts: string[] = []
  for (let i = 0; i < nodes.length; i++) {
    const rendered = renderBlock(nodes[i])
    // 跳过末尾因 ProseMirror trailing node 产生的单个空段落，但保留正文中刻意插入的空段落之外的结构
    if (i === nodes.length - 1 && rendered === '' && nodes[i].type === 'paragraph' && parts.length > 0) {
      continue
    }
    parts.push(rendered)
  }
  return parts.join('\n\n')
}

// prosemirrorToMarkdown 将 Tiptap 文档 JSON 序列化为规范的 Markdown 字符串。
export function prosemirrorToMarkdown(doc: JSONContent | null | undefined): string {
  if (!doc || !doc.content?.length) return ''
  return renderBlocks(doc.content).replace(/\n{3,}/g, '\n\n').trimEnd()
}
