// 空间连续性动效辅助：把逻辑操作（如勾选待办完成）变成可追踪的物理轨迹粒子。

// launchOrbitDot 从起点元素向终点元素发射一颗橄榄绿微光轨迹点，沿弧线汇入目标后执行回调。
export function launchOrbitDot(
  fromEl: HTMLElement | null | undefined,
  toEl: HTMLElement | null | undefined,
  onArrive?: () => void,
) {
  if (typeof window === 'undefined' || typeof document === 'undefined' || !fromEl || !toEl) {
    onArrive?.()
    return
  }
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  if (reduced) {
    onArrive?.()
    return
  }

  const fromRect = fromEl.getBoundingClientRect()
  const toRect = toEl.getBoundingClientRect()
  if ((fromRect.width === 0 && fromRect.height === 0) || (toRect.width === 0 && toRect.height === 0)) {
    onArrive?.()
    return
  }

  const sx = fromRect.left + fromRect.width / 2
  const sy = fromRect.top + fromRect.height / 2
  const ex = toRect.left + toRect.width / 2
  const ey = toRect.top + toRect.height / 2
  const dist = Math.hypot(ex - sx, ey - sy)
  if (dist < 12 || typeof HTMLElement.prototype.animate !== 'function') {
    onArrive?.()
    return
  }

  const cx = sx + (ex - sx) * 0.42
  const cy = Math.min(sy, ey) - Math.max(24, Math.min(88, dist * 0.22))

  const dot = document.createElement('span')
  dot.setAttribute('aria-hidden', 'true')
  Object.assign(dot.style, {
    position: 'fixed',
    top: '0px',
    left: '0px',
    width: '9px',
    height: '9px',
    margin: '-4.5px 0 0 -4.5px',
    borderRadius: '50%',
    background: 'var(--color-accent, #5b7a4a)',
    boxShadow: '0 0 0 2px rgba(255, 255, 255, 0.92), 0 4px 12px rgba(91, 122, 74, 0.42)',
    pointerEvents: 'none',
    zIndex: '999',
    willChange: 'transform, opacity',
  })
  document.body.appendChild(dot)

  const frames: Keyframe[] = []
  const steps = 14
  for (let i = 0; i <= steps; i++) {
    const t = i / steps
    const inv = 1 - t
    const x = inv * inv * sx + 2 * inv * t * cx + t * t * ex
    const y = inv * inv * sy + 2 * inv * t * cy + t * t * ey
    const scale = t < 0.25 ? 0.85 + t * 1.1 : t > 0.8 ? 1.125 - (t - 0.8) * 2.6 : 1.125
    const opacity = t > 0.85 ? (1 - t) / 0.15 : 1
    frames.push({
      transform: `translate3d(${x.toFixed(1)}px, ${y.toFixed(1)}px, 0) scale(${scale.toFixed(3)})`,
      opacity: Number(opacity.toFixed(3)),
    })
  }

  let finished = false
  const settle = () => {
    if (finished) return
    finished = true
    dot.remove()
    onArrive?.()
  }

  const anim = dot.animate(frames, {
    duration: 380,
    easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
    fill: 'forwards',
  })
  anim.addEventListener('finish', settle, { once: true })
  setTimeout(settle, 460)
}
