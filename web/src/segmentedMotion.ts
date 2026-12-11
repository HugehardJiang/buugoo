// 分段切换胶囊自动滑块引擎：为全站 .type-switch 计算当前激活项位置并驱动底部纯白指示胶囊弹性滑动。
let initialized = false

const observedSwitches = new WeakSet<HTMLElement>()
const switchRo =
  typeof ResizeObserver !== 'undefined'
    ? new ResizeObserver((entries) => {
        for (const entry of entries) {
          if (entry.target instanceof HTMLElement) {
            scheduleMeasure(entry.target)
          }
        }
      })
    : null

const pendingFrames = new WeakMap<HTMLElement, number>()

function measureSwitch(el: HTMLElement) {
  const active = el.querySelector<HTMLElement>(':scope > button.is-active, :scope > a.is-active')
  const width = el.offsetWidth
  if (!active || width <= 0 || active.offsetWidth <= 0) {
    el.style.setProperty('--seg-on', '0')
    el.classList.remove('is-ready')
    return
  }

  const cs = getComputedStyle(el)
  const bl = parseFloat(cs.borderLeftWidth) || 0
  const bt = parseFloat(cs.borderTopWidth) || 0
  const x = active.offsetLeft - bl
  const y = active.offsetTop - bt
  const w = active.offsetWidth
  const h = active.offsetHeight

  const prevContainerW = el.dataset.segContainerW
  const resized = prevContainerW !== undefined && prevContainerW !== String(width)
  el.dataset.segContainerW = String(width)
  const wasReady = el.classList.contains('is-ready')
  if (resized && wasReady) {
    // 视口宽度变化时立即对齐，避免从旧坐标播放滑出边框的位移动画
    el.classList.remove('is-ready')
  }
  el.classList.add('has-slider')
  el.style.setProperty('--seg-x', `${x}px`)
  el.style.setProperty('--seg-y', `${y}px`)
  el.style.setProperty('--seg-w', `${w}px`)
  el.style.setProperty('--seg-h', `${h}px`)
  el.style.setProperty('--seg-on', '1')

  if (!wasReady || resized) {
    requestAnimationFrame(() => {
      if (el.isConnected && el.style.getPropertyValue('--seg-on') === '1') {
        el.classList.add('is-ready')
      }
    })
  }
}

function scheduleMeasure(el: HTMLElement) {
  const prev = pendingFrames.get(el)
  if (prev) cancelAnimationFrame(prev)
  const raf = requestAnimationFrame(() => {
    pendingFrames.delete(el)
    if (el.isConnected) measureSwitch(el)
  })
  pendingFrames.set(el, raf)
}

function registerSwitch(el: HTMLElement) {
  if (!observedSwitches.has(el)) {
    observedSwitches.add(el)
    switchRo?.observe(el)
  }
  scheduleMeasure(el)
}

function scanSwitches(root: ParentNode = document) {
  if (root instanceof HTMLElement && root.classList.contains('type-switch')) {
    registerSwitch(root)
  }
  root.querySelectorAll?.<HTMLElement>('.type-switch').forEach(registerSwitch)
}

export function initSegmentedSwitches() {
  if (initialized || typeof document === 'undefined') return
  initialized = true

  scanSwitches()

  const mo = new MutationObserver((mutations) => {
    for (const m of mutations) {
      if (m.type === 'attributes') {
        const target = m.target
        if (target instanceof HTMLElement) {
          const sw = target.closest('.type-switch')
          if (sw instanceof HTMLElement) registerSwitch(sw)
        }
        continue
      }
      for (const node of m.addedNodes) {
        if (node instanceof HTMLElement) scanSwitches(node)
      }
    }
  })

  mo.observe(document.body, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ['class', 'aria-selected'],
  })

  window.addEventListener('resize', () => scanSwitches(), { passive: true })
}
