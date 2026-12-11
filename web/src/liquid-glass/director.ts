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
  '.back-pill--glass',
  '.back-pill',
  '.pill-btn--outline',
  '.btn-outline',
  '.toc-fab',
  '.jump',
  '.undo-bar',
].join(',')

const NESTED_HOST_SELECTOR =
  '[data-glass-card], [data-glass-group], [data-glass="card"], [data-glass="card-live"], [data-glass="popover"], [data-glass="group"]'

function resolveKind(el: HTMLElement): string | null {
  if (el.hasAttribute('data-glass-off') || el.closest('[data-glass-skip]')) return null
  // 严禁玻璃套玻璃（Glass-on-glass）：卡片/弹窗/组合工具栏内部的按钮保持洁净平面态。
  if (el.parentElement?.closest(NESTED_HOST_SELECTOR)) return null

  const explicit = el.dataset.glass
  if (explicit) return explicit
  if (el.hasAttribute('data-glass-group') || el.classList.contains('glass-group')) return 'group'
  if (el.classList.contains('switch')) return 'switch'
  if (el.classList.contains('type-switch') || el.classList.contains('dm-nav') || el.classList.contains('subtabs')) return 'lens'
  if (el.classList.contains('undo-bar')) return 'dark-pill'
  if (el.classList.contains('btn-ghost')) return null
  if (
    el.classList.contains('dm-pill--hero-glass') ||
    el.classList.contains('back-pill--glass') ||
    el.classList.contains('toc-fab') ||
    el.classList.contains('jump')
  ) {
    return 'clear'
  }
  if (
    el.classList.contains('btn-primary') ||
    el.classList.contains('btn-danger') ||
    el.classList.contains('dm-pill--ink') ||
    el.classList.contains('pill-btn--ink') ||
    el.classList.contains('composer__send')
  ) {
    return 'tinted'
  }
  if (
    el.classList.contains('btn-tonal') ||
    el.classList.contains('btn-danger-lite') ||
    el.classList.contains('dm-pill--glass') ||
    el.classList.contains('pill-btn--outline') ||
    el.classList.contains('back-pill') ||
    el.classList.contains('btn-outline') ||
    el.classList.contains('btn')
  ) {
    return 'tinted-soft'
  }
  return null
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
      dispose = mountGlassLayer(el, { material: 'tinted', swell: false, pull: false, optics: GROUP_OPTICS })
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
        tint: 0.82,
        blur: 10.25,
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
