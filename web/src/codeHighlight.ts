// 按需懒加载 highlight.js 核心引擎：仅在文档包含代码块时加载独立 chunk，支持显式语言与自适应识别高亮。
import type { HLJSApi } from 'highlight.js'
import { ref } from 'vue'

let hljs: HLJSApi | null = null
let loading = false
export const codeHighlightReady = ref(false)

const LANG_ALIASES: Record<string, string> = {
  sh: 'bash',
  shell: 'bash',
  zsh: 'bash',
  bash: 'bash',
  c: 'c',
  h: 'c',
  cc: 'cpp',
  cpp: 'cpp',
  'c++': 'cpp',
  hpp: 'cpp',
  hh: 'cpp',
  cs: 'csharp',
  csharp: 'csharp',
  css: 'css',
  diff: 'diff',
  patch: 'diff',
  docker: 'dockerfile',
  dockerfile: 'dockerfile',
  go: 'go',
  golang: 'go',
  ini: 'ini',
  toml: 'ini',
  conf: 'ini',
  env: 'ini',
  dotenv: 'ini',
  java: 'java',
  js: 'javascript',
  jsx: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  javascript: 'javascript',
  json: 'json',
  jsonc: 'json',
  json5: 'json',
  kt: 'kotlin',
  kts: 'kotlin',
  kotlin: 'kotlin',
  lua: 'lua',
  mk: 'makefile',
  makefile: 'makefile',
  md: 'markdown',
  markdown: 'markdown',
  nginx: 'nginx',
  php: 'php',
  plain: 'plaintext',
  plaintext: 'plaintext',
  text: 'plaintext',
  txt: 'plaintext',
  ps: 'powershell',
  ps1: 'powershell',
  pwsh: 'powershell',
  powershell: 'powershell',
  py: 'python',
  python3: 'python',
  python: 'python',
  rb: 'ruby',
  ruby: 'ruby',
  rs: 'rust',
  rust: 'rust',
  scss: 'scss',
  sql: 'sql',
  swift: 'swift',
  ts: 'typescript',
  tsx: 'typescript',
  mts: 'typescript',
  cts: 'typescript',
  typescript: 'typescript',
  html: 'xml',
  htm: 'xml',
  vue: 'xml',
  svg: 'xml',
  xhtml: 'xml',
  xml: 'xml',
  yml: 'yaml',
  yaml: 'yaml',
}

const DISPLAY_LABELS: Record<string, string> = {
  bash: 'Shell',
  c: 'C',
  cpp: 'C++',
  csharp: 'C#',
  css: 'CSS',
  diff: 'Diff',
  dockerfile: 'Dockerfile',
  go: 'Go',
  ini: 'INI',
  java: 'Java',
  javascript: 'JavaScript',
  json: 'JSON',
  kotlin: 'Kotlin',
  lua: 'Lua',
  makefile: 'Makefile',
  markdown: 'Markdown',
  nginx: 'Nginx',
  php: 'PHP',
  plaintext: 'Text',
  powershell: 'PowerShell',
  python: 'Python',
  ruby: 'Ruby',
  rust: 'Rust',
  scss: 'SCSS',
  sql: 'SQL',
  swift: 'Swift',
  typescript: 'TypeScript',
  xml: 'XML',
  yaml: 'YAML',
}

const RAW_LABELS: Record<string, string> = {
  bash: 'Bash',
  zsh: 'Zsh',
  sh: 'Shell',
  shell: 'Shell',
  html: 'HTML',
  htm: 'HTML',
  vue: 'Vue',
  svg: 'SVG',
  jsx: 'JSX',
  tsx: 'TSX',
  toml: 'TOML',
  env: 'ENV',
  dotenv: 'ENV',
}

const AUTO_DETECT_LANGS = [
  'bash',
  'c',
  'cpp',
  'csharp',
  'css',
  'diff',
  'dockerfile',
  'go',
  'ini',
  'java',
  'javascript',
  'json',
  'kotlin',
  'lua',
  'makefile',
  'markdown',
  'nginx',
  'php',
  'powershell',
  'python',
  'ruby',
  'rust',
  'scss',
  'sql',
  'swift',
  'typescript',
  'xml',
  'yaml',
]

function escapeHtml(text: string): string {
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

function loadHighlighter() {
  if (loading || hljs) return
  loading = true
  Promise.all([
    import('highlight.js/lib/core'),
    import('highlight.js/lib/languages/bash'),
    import('highlight.js/lib/languages/c'),
    import('highlight.js/lib/languages/cpp'),
    import('highlight.js/lib/languages/csharp'),
    import('highlight.js/lib/languages/css'),
    import('highlight.js/lib/languages/diff'),
    import('highlight.js/lib/languages/dockerfile'),
    import('highlight.js/lib/languages/go'),
    import('highlight.js/lib/languages/ini'),
    import('highlight.js/lib/languages/java'),
    import('highlight.js/lib/languages/javascript'),
    import('highlight.js/lib/languages/json'),
    import('highlight.js/lib/languages/kotlin'),
    import('highlight.js/lib/languages/lua'),
    import('highlight.js/lib/languages/makefile'),
    import('highlight.js/lib/languages/markdown'),
    import('highlight.js/lib/languages/nginx'),
    import('highlight.js/lib/languages/php'),
    import('highlight.js/lib/languages/plaintext'),
    import('highlight.js/lib/languages/powershell'),
    import('highlight.js/lib/languages/python'),
    import('highlight.js/lib/languages/ruby'),
    import('highlight.js/lib/languages/rust'),
    import('highlight.js/lib/languages/scss'),
    import('highlight.js/lib/languages/sql'),
    import('highlight.js/lib/languages/swift'),
    import('highlight.js/lib/languages/typescript'),
    import('highlight.js/lib/languages/xml'),
    import('highlight.js/lib/languages/yaml'),
  ])
    .then(
      ([
        coreMod,
        bashMod,
        cMod,
        cppMod,
        csharpMod,
        cssMod,
        diffMod,
        dockerfileMod,
        goMod,
        iniMod,
        javaMod,
        javascriptMod,
        jsonMod,
        kotlinMod,
        luaMod,
        makefileMod,
        markdownMod,
        nginxMod,
        phpMod,
        plaintextMod,
        powershellMod,
        pythonMod,
        rubyMod,
        rustMod,
        scssMod,
        sqlMod,
        swiftMod,
        typescriptMod,
        xmlMod,
        yamlMod,
      ]) => {
        const core = coreMod.default
        const pairs: [string, typeof bashMod.default][] = [
          ['bash', bashMod.default],
          ['c', cMod.default],
          ['cpp', cppMod.default],
          ['csharp', csharpMod.default],
          ['css', cssMod.default],
          ['diff', diffMod.default],
          ['dockerfile', dockerfileMod.default],
          ['go', goMod.default],
          ['ini', iniMod.default],
          ['java', javaMod.default],
          ['javascript', javascriptMod.default],
          ['json', jsonMod.default],
          ['kotlin', kotlinMod.default],
          ['lua', luaMod.default],
          ['makefile', makefileMod.default],
          ['markdown', markdownMod.default],
          ['nginx', nginxMod.default],
          ['php', phpMod.default],
          ['plaintext', plaintextMod.default],
          ['powershell', powershellMod.default],
          ['python', pythonMod.default],
          ['ruby', rubyMod.default],
          ['rust', rustMod.default],
          ['scss', scssMod.default],
          ['sql', sqlMod.default],
          ['swift', swiftMod.default],
          ['typescript', typescriptMod.default],
          ['xml', xmlMod.default],
          ['yaml', yamlMod.default],
        ]
        for (const [name, def] of pairs) {
          core.registerLanguage(name, def)
        }
        hljs = core
        codeHighlightReady.value = true
      },
    )
    .catch(() => {
      loading = false
    })
}

export function highlightCode(
  code: string,
  rawLang: string,
): { html: string; label: string; lang: string; ready: boolean } {
  const normalized = rawLang.trim().toLowerCase()
  const canonical = normalized ? (LANG_ALIASES[normalized] ?? '') : ''
  const rawDisplay = RAW_LABELS[normalized] || (canonical ? DISPLAY_LABELS[canonical] : rawLang.trim()) || 'Text'

  if (!hljs) {
    loadHighlighter()
    return {
      html: escapeHtml(code),
      label: rawDisplay,
      lang: canonical || 'plaintext',
      ready: false,
    }
  }

  if (canonical === 'plaintext') {
    return {
      html: escapeHtml(code),
      label: RAW_LABELS[normalized] || 'Text',
      lang: 'plaintext',
      ready: true,
    }
  }

  if (canonical) {
    try {
      const res = hljs.highlight(code, { language: canonical, ignoreIllegals: true })
      return {
        html: res.value,
        label: rawDisplay,
        lang: canonical,
        ready: true,
      }
    } catch {
      return {
        html: escapeHtml(code),
        label: rawDisplay,
        lang: canonical,
        ready: true,
      }
    }
  }

  // 未指定语言或非标准标识时触发自适应语言检测，相关度达标再染色，避免纯文本误高亮。
  if (code.trim().length > 0) {
    try {
      const auto = hljs.highlightAuto(code, AUTO_DETECT_LANGS)
      if (auto.language && auto.relevance >= 4) {
        return {
          html: auto.value,
          label: DISPLAY_LABELS[auto.language] || auto.language,
          lang: auto.language,
          ready: true,
        }
      }
    } catch {
      // 自适应识别失败时回退安全纯文本
    }
  }

  return {
    html: escapeHtml(code),
    label: rawLang.trim() || 'Text',
    lang: 'plaintext',
    ready: true,
  }
}
