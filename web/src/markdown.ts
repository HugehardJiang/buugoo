// Markdown 渲染：文章正文、助手回复、备忘录与通知共用。代码块支持按需自适应语法高亮、一键复制与超长自动折叠。
import DOMPurify from 'dompurify'
import MarkdownIt from 'markdown-it'
import { copyText } from './cmsMedia'
import { codeHighlightReady, highlightCode } from './codeHighlight'
import { mathPlugin, mathReady } from './math'
import { toast } from './toast'

const CODE_COLLAPSE_LINE_LIMIT = 24
const copyResetTimers = new WeakMap<HTMLButtonElement, ReturnType<typeof setTimeout>>()
const copyFlashTimers = new WeakMap<HTMLElement, ReturnType<typeof setTimeout>>()
let markdownDelegationBound = false

function toggleCodeBlock(wrap: HTMLElement, fromBottomBar: boolean) {
  const willExpand = wrap.classList.contains('is-collapsed')
  wrap.classList.toggle('is-collapsed', !willExpand)
  wrap.classList.toggle('is-expanded', willExpand)

  const lines = wrap.getAttribute('data-lines') || ''
  const buttons = wrap.querySelectorAll('button[data-code-toggle]')
  buttons.forEach((btn) => {
    btn.setAttribute('aria-expanded', willExpand ? 'true' : 'false')
    btn.setAttribute('aria-label', willExpand ? '收起代码' : `展开全部 ${lines} 行代码`)
    if (btn.classList.contains('md-code__expand-bar')) {
      const labelEl = btn.querySelector('.md-code__expand-label')
      if (labelEl) {
        labelEl.textContent = willExpand ? '收起代码' : `展开全部代码（共 ${lines} 行）`
      }
    } else {
      btn.textContent = willExpand ? '收起' : '展开'
    }
  })

  if (!willExpand && fromBottomBar) {
    const rect = wrap.getBoundingClientRect()
    if (rect.top < 84) {
      const reduced = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
      window.scrollBy({ top: rect.top - 84, behavior: reduced ? 'auto' : 'smooth' })
    }
  }
}

function bindMarkdownInteractions() {
  if (markdownDelegationBound || typeof document === 'undefined') return
  markdownDelegationBound = true
  document.addEventListener('click', (ev) => {
    const target = ev.target
    if (!(target instanceof Element)) return

    const toggleBtn = target.closest('button[data-code-toggle]')
    if (toggleBtn instanceof HTMLButtonElement) {
      const wrap = toggleBtn.closest('.md-code')
      if (wrap instanceof HTMLElement) {
        toggleCodeBlock(wrap, toggleBtn.dataset.codeToggle === 'bar')
      }
      return
    }

    const btn = target.closest('button[data-code-copy]')
    if (!(btn instanceof HTMLButtonElement)) return
    const wrap = btn.closest('.md-code')
    const codeEl = wrap?.querySelector('.md-code__pre code')
    if (!codeEl) return
    const text = (codeEl.textContent ?? '').replace(/\r?\n$/, '')
    void copyText(text).then((ok) => {
      if (!ok) {
        toast('复制失败，请手动复制')
        return
      }
      const prev = copyResetTimers.get(btn)
      if (prev) clearTimeout(prev)
      if (wrap instanceof HTMLElement) {
        const prevFlash = copyFlashTimers.get(wrap)
        if (prevFlash) clearTimeout(prevFlash)
        wrap.classList.remove('is-copy-flash')
        void wrap.offsetWidth
        wrap.classList.add('is-copy-flash')
        copyFlashTimers.set(
          wrap,
          setTimeout(() => {
            wrap.classList.remove('is-copy-flash')
            copyFlashTimers.delete(wrap)
          }, 640),
        )
      }
      const labelEl = btn.querySelector('.md-code__copy-label')
      if (labelEl) labelEl.textContent = '已复制'
      else btn.textContent = '已复制'
      btn.classList.add('is-copied')
      btn.setAttribute('aria-label', '已复制代码')
      const timer = setTimeout(() => {
        if (labelEl) labelEl.textContent = '复制'
        else btn.textContent = '复制'
        btn.classList.remove('is-copied')
        btn.setAttribute('aria-label', '复制代码')
        copyResetTimers.delete(btn)
      }, 1800)
      copyResetTimers.set(btn, timer)
    })
  })
}

function escapeAttr(text: string): string {
  return text.replace(/[&<>"']/g, (ch) => {
    switch (ch) {
      case '&':
        return '&amp;'
      case '<':
        return '&lt;'
      case '>':
        return '&gt;'
      case '"':
        return '&quot;'
      default:
        return '&#39;'
    }
  })
}

function escapeText(text: string): string {
  return text.replace(/[&<>]/g, (ch) => (ch === '&' ? '&amp;' : ch === '<' ? '&lt;' : '&gt;'))
}

const md = new MarkdownIt({ html: false, linkify: true, breaks: true }).use(mathPlugin)

md.renderer.rules.fence = (tokens, idx) => {
  const token = tokens[idx]
  const rawInfo = token.info ? md.utils.unescapeAll(token.info).trim() : ''
  const rawLang = rawInfo.split(/\s+/)[0] ?? ''
  const code = token.content.replace(/\r?\n$/, '')
  const lineCount = code ? code.split('\n').length : 1
  const collapsible = lineCount > CODE_COLLAPSE_LINE_LIMIT
  const { html, label, lang } = highlightCode(code, rawLang)
  const safeLang = escapeAttr(lang || 'plaintext')
  const safeLabel = escapeText(label || 'Text')
  const cardCls = collapsible ? 'md-code is-collapsible is-collapsed' : 'md-code'
  const linesBadge = collapsible ? `<span class="md-code__lines">${lineCount} 行</span>` : ''
  const toggleBtn = collapsible
    ? `<button type="button" class="md-code__toggle" data-code-toggle aria-expanded="false" aria-label="展开全部 ${lineCount} 行代码">展开</button>`
    : ''
  const fadeMask = collapsible ? '<div class="md-code__fade" aria-hidden="true"></div>' : ''
  const expandBar = collapsible
    ? `<button type="button" class="md-code__expand-bar" data-code-toggle="bar" aria-expanded="false" aria-label="展开全部 ${lineCount} 行代码"><span class="md-code__expand-label">展开全部代码（共 ${lineCount} 行）</span><span class="md-code__chevron" aria-hidden="true"></span></button>`
    : ''
  return `<div class="${cardCls}" data-lang="${safeLang}" data-lines="${lineCount}"><div class="md-code__head"><div class="md-code__meta"><span class="md-code__lang">${safeLabel}</span>${linesBadge}</div><div class="md-code__actions">${toggleBtn}<button type="button" class="md-code__copy" data-code-copy aria-label="复制代码"><span class="md-code__copy-ico" aria-hidden="true"><svg class="ico-copy" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg><svg class="ico-check" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg></span><span class="md-code__copy-label">复制</span></button></div></div><div class="md-code__body"><pre class="md-code__pre"><code class="hljs language-${safeLang}">${html}</code></pre>${fadeMask}</div>${expandBar}</div>\n`
}

// renderMarkdown 渲染 Markdown，支持公式与代码高亮的按需懒加载重渲，并经过 DOMPurify 清理。
export function renderMarkdown(src: string): string {
  // 读取响应式就绪标志：KaTeX 或 highlight.js 加载完成后触发当前内容自动重渲。
  void mathReady.value
  void codeHighlightReady.value
  bindMarkdownInteractions()
  return DOMPurify.sanitize(md.render(wrapBareLatex(src)), {
    ADD_TAGS: ['svg', 'path', 'rect'],
    ADD_ATTR: [
      'data-code-copy',
      'data-code-toggle',
      'data-lang',
      'data-lines',
      'aria-label',
      'aria-expanded',
      'aria-hidden',
      'viewBox',
      'fill',
      'stroke',
      'stroke-width',
      'stroke-linecap',
      'stroke-linejoin',
      'x',
      'y',
      'width',
      'height',
      'rx',
      'd',
    ],
  })
}

// 模型偶尔把 LaTeX 公式直接写成一行、忘了用 $ 包起来（满屏反斜杠）。一整行都是公式时（有 LaTeX 命令、
// 没有 $、没有中文），当成单独一行的公式渲染。代码块里的不动。
const latexCmd = /\\(frac|dfrac|int|iint|oint|sum|prod|sqrt|lim|cdot|times|quad|qquad|ge|le|geq|leq|neq|infty|partial|alpha|beta|gamma|delta|theta|lambda|mu|sigma|tau|omega|pi|mathrm|mathbf|left|right|begin)(?![a-zA-Z])/
const cjk = /[\u3400-\u9fff\uff00-\uffef]/
export function wrapBareLatex(src: string): string {
  if (!src.includes('\\')) return src
  let fence = false
  return src
    .split('\n')
    .map((line) => {
      const t = line.trim()
      if (t.startsWith('```')) fence = !fence
      if (fence || !t || t.includes('$') || t.startsWith('`') || cjk.test(t) || !latexCmd.test(t)) return line
      return `$$${t}$$`
    })
    .join('\n')
}
