// Markdown 渲染：文章正文、助手回复、备忘录与通知共用。代码块支持按需自适应语法高亮与全局一键复制。
import DOMPurify from 'dompurify'
import MarkdownIt from 'markdown-it'
import { copyText } from './cmsMedia'
import { codeHighlightReady, highlightCode } from './codeHighlight'
import { mathPlugin, mathReady } from './math'
import { toast } from './toast'

const copyResetTimers = new WeakMap<HTMLButtonElement, ReturnType<typeof setTimeout>>()
let copyDelegationBound = false

function bindCodeCopyDelegation() {
  if (copyDelegationBound || typeof document === 'undefined') return
  copyDelegationBound = true
  document.addEventListener('click', (ev) => {
    const target = ev.target
    if (!(target instanceof Element)) return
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
      btn.textContent = '已复制'
      btn.classList.add('is-copied')
      btn.setAttribute('aria-label', '已复制代码')
      const timer = setTimeout(() => {
        btn.textContent = '复制'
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
  const { html, label, lang } = highlightCode(code, rawLang)
  const safeLang = escapeAttr(lang || 'plaintext')
  const safeLabel = escapeText(label || 'Text')
  return `<div class="md-code" data-lang="${safeLang}"><div class="md-code__head"><span class="md-code__lang">${safeLabel}</span><button type="button" class="md-code__copy" data-code-copy aria-label="复制代码">复制</button></div><pre class="md-code__pre"><code class="hljs language-${safeLang}">${html}</code></pre></div>\n`
}

// renderMarkdown 渲染 Markdown，支持公式与代码高亮的按需懒加载重渲，并经过 DOMPurify 清理。
export function renderMarkdown(src: string): string {
  // 读取响应式就绪标志：KaTeX 或 highlight.js 加载完成后触发当前内容自动重渲。
  void mathReady.value
  void codeHighlightReady.value
  bindCodeCopyDelegation()
  return DOMPurify.sanitize(md.render(wrapBareLatex(src)), {
    ADD_ATTR: ['data-code-copy', 'data-lang', 'aria-label'],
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
