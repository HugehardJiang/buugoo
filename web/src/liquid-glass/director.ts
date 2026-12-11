// Liquid Glass 全站自动统筹器：懒加载 WebGL2 渲染管线并自动挂载、维护与释放全站控件的液态玻璃实例。
import { getGlassEngine } from './engine'
import {
  CARD_OPTICS,
  CLEAR_OPTICS,
  DARK_PILL_OPTICS,
  GROUP_OPTICS,
  POPOVER_OPTICS,
  PRIMARY_OPTICS,
  SECONDARY_OPTICS,
  mountGlassLayer,
} from './mountLayer'
import { mountGlassLens } from './mountLens'
import { mountGlassSwitch } from './mountSwitch'

type MountEntry = {
  kind: string
  dispose: () => void
}

let started = false
const mounts = new WeakMap<HTMLElement, MountEntry>()
const activeHosts = new Set<HTMLElement>()

const TARGET_SELECTOR = [
  '[data-glass]',
  '[data-glass-group]',
  '.glass-group',
  '.dm-pager',
  '.picker__panel',
  '.more-menu__panel',
  '.dm-drawer',
  '.savebar',
  '.post-card',
  '.related-card',
  '.type-switch',
  '.dm-nav',
  '.subtabs',
  '.switch',
  '.btn',
  '.btn-primary',
  '.btn-tonal',
  '.btn-danger',
  '.btn-danger-lite',
  '.dm-pill--ink',
  '.pill-btn--ink',
  '.composer__send',
  '.dm-pill--glass',
  '.dm-pill--hero-glass',
  '.dm-pill--dark-glass',
  '.dm-pill--outline',
  '.dm-pill--light',
  '.back-pill--glass',
  '.back-pill',
  '.pill-btn--glass',
  '.pill-btn--outline',
  '.btn-outline',
  '.filter-pill',
  '.msg-action',
  '.persona-chip',
  '.steps-summary',
  '.nav-toggle',
  '.dm-menu-btn',
  '.toc-fab',
  '.jump',
  '.undo-bar',
].join(',')

const NESTED_HOST_SELECTOR =
  '[data-glass-card], [data-glass-group], [data-glass="card"], [data-glass="card-live"], [data-glass="popover"], [data-glass="group"]'

function resolveKind(el: HTMLElement): string | null {
  if (el.hasAttribute('data-glass-off') || el.closest('[data-glass-skip]')) return null

  let kind: string | null = el.dataset.glass || null
  if (!kind) {
    if (el.hasAttribute('data-glass-group') || el.classList.contains('glass-group') || el.classList.contains('dm-pager')) {
      kind = 'group'
    } else if (
      el.classList.contains('picker__panel') ||
      el.classList.contains('more-menu__panel') ||
      el.classList.contains('dm-drawer') ||
      el.classList.contains('savebar')
    ) {
      kind = 'popover'
    } else if (el.classList.contains('post-card') || el.classList.contains('related-card')) {
      kind = 'card'
    } else if (el.classList.contains('switch')) {
      kind = 'switch'
    } else if (el.classList.contains('type-switch') || el.classList.contains('dm-nav') || el.classList.contains('subtabs')) {
      kind = 'lens'
    } else if (el.classList.contains('undo-bar')) {
      kind = 'dark-pill'
    } else if (el.classList.contains('btn-ghost')) {
      kind = null
    } else if (
      el.classList.contains('dm-pill--hero-glass') ||
      el.classList.contains('dm-pill--dark-glass') ||
      el.classList.contains('back-pill--glass') ||
      el.classList.contains('pill-btn--glass') ||
      el.classList.contains('toc-fab') ||
      el.classList.contains('jump') ||
      el.classList.contains('nav-toggle') ||
      el.classList.contains('dm-menu-btn') ||
      el.classList.contains('persona-chip') ||
      el.classList.contains('steps-summary')
    ) {
      kind = 'clear'
    } else if (
      el.classList.contains('btn-primary') ||
      el.classList.contains('btn-danger') ||
      el.classList.contains('dm-pill--ink') ||
      el.classList.contains('pill-btn--ink') ||
      el.classList.contains('composer__send')
    ) {
      kind = 'tinted'
    } else if (
      el.classList.contains('btn-tonal') ||
      el.classList.contains('btn-danger-lite') ||
      el.classList.contains('dm-pill--glass') ||
      el.classList.contains('dm-pill--outline') ||
      el.classList.contains('dm-pill--light') ||
      el.classList.contains('pill-btn--outline') ||
      el.classList.contains('back-pill') ||
      el.classList.contains('btn-outline') ||
      el.classList.contains('filter-pill') ||
      el.classList.contains('msg-action') ||
      el.classList.contains('btn')
    ) {
      kind = 'tinted-soft'
    }
  }
  if (!kind) return null

  // 严禁玻璃套玻璃（Glass-on-glass）：卡片/弹窗/组合工具栏内部的按钮保持洁净平面态；
  // 独立浮出的 popover 浮层（如模型选择器）悬在触发器外部上方，允许正常挂载。
  if (kind !== 'popover' && el.parentElement?.closest(NESTED_HOST_SELECTOR)) return null
  return kind
}

function attach(el: HTMLElement) {
  const kind = resolveKind(el)
  const existing = mounts.get(el)
  if (existing && existing.kind === kind) return
  if (existing) {
    existing.dispose()
    mounts.delete(el)
    activeHosts.delete(el)
  }
  if (!kind) return

  let dispose: () => void
  switch (kind) {
    case 'lens':
      dispose = mountGlassLens(el)
      break
    case 'switch':
      dispose = mountGlassSwitch(el)
      break
    case 'group':
      dispose = mountGlassLayer(el, { material: 'clear', tint: 0.54, blur: 6, swell: false, pull: false, optics: GROUP_OPTICS })
      break
    case 'tinted':
      dispose = mountGlassLayer(el, { material: 'tinted', swell: true, pull: true, optics: PRIMARY_OPTICS })
      break
    case 'tinted-soft':
      dispose = mountGlassLayer(el, { material: 'tinted', swell: true, pull: true, optics: SECONDARY_OPTICS })
      break
    case 'clear':
      dispose = mountGlassLayer(el, { material: 'clear', tint: 0.62, blur: 2, swell: true, pull: true, optics: CLEAR_OPTICS })
      break
    case 'card':
      dispose = mountGlassLayer(el, {
        material: 'clear',
        tint: 0.82,
        blur: 10,
        swell: false,
        pull: false,
        card: true,
        optics: CARD_OPTICS,
      })
      break
    case 'card-live':
      dispose = mountGlassLayer(el, {
        material: 'clear',
        tint: 0.8,
        blur: 10,
        live: true,
        swell: false,
        pull: false,
        card: true,
        optics: CARD_OPTICS,
      })
      break
    case 'popover':
      dispose = mountGlassLayer(el, {
        material: 'clear',
        tint: 0.88,
        blur: 14,
        swell: false,
        pull: false,
        card: true,
        optics: POPOVER_OPTICS,
      })
      break
    case 'dark-pill':
      dispose = mountGlassLayer(el, {
        material: 'clear',
        tint: 0.78,
        blur: 10,
        swell: false,
        pull: false,
        optics: DARK_PILL_OPTICS,
      })
      break
    default:
      return
  }

  mounts.set(el, { kind, dispose })
  activeHosts.add(el)
}

function detachSubtree(node: Node) {
  if (!(node instanceof HTMLElement)) return
  const own = mounts.get(node)
  if (own) {
    own.dispose()
    mounts.delete(node)
    activeHosts.delete(node)
  }
  node.querySelectorAll<HTMLElement>(TARGET_SELECTOR).forEach((child) => {
    const entry = mounts.get(child)
    if (entry) {
      entry.dispose()
      mounts.delete(child)
      activeHosts.delete(child)
    }
  })
}

function scanSubtree(root: ParentNode = document) {
  if (root instanceof HTMLElement && root.matches(TARGET_SELECTOR)) {
    attach(root)
  }
  root.querySelectorAll?.<HTMLElement>(TARGET_SELECTOR).forEach(attach)
}

function pruneDisconnected() {
  for (const el of activeHosts) {
    if (!el.isConnected) {
      const entry = mounts.get(el)
      entry?.dispose()
      mounts.delete(el)
      activeHosts.delete(el)
    }
  }
}

export function initLiquidGlass() {
  if (started || typeof window === 'undefined' || typeof document === 'undefined') return
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)')
  if (reduced?.matches) return
  if (!getGlassEngine()) return
  started = true

  scanSubtree(document.body)

  const mo = new MutationObserver((mutations) => {
    let removedAny = false
    for (const m of mutations) {
      if (m.type === 'attributes') {
        if (m.target instanceof HTMLElement) attach(m.target)
        continue
      }
      for (const n of m.removedNodes) {
        detachSubtree(n)
        removedAny = true
      }
      for (const n of m.addedNodes) {
        if (n instanceof HTMLElement) scanSubtree(n)
      }
    }
    if (removedAny) pruneDisconnected()
  })

  mo.observe(document.body, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ['class', 'data-glass', 'data-glass-off'],
  })
}
