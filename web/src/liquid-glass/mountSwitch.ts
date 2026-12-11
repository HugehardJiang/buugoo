// WebGL2 膨胀透镜开关适配器（忠实移植自 bilalgursen/liquid-glass controls/Switch.tsx，MIT）
import { drawTrack, scaleOptics } from './controls/glass/draw'
import { PRESS, pressedLens, saturate, sliderOptics, stepSpring, type Spring } from './controls/glass/physics'
import { getGlassRuntime, type GlassViewHandle } from './controls/glass/runtime'
import { getGlassEngine } from './engine'

const TRACK = { w: 137, h: 60 }
const KNOB = { w: 81, h: 51 }
const PAD = (TRACK.h - KNOB.h) / 2
const MARGIN = { x: 60, top: 50, bottom: 130 }
const HEIGHT_PX = 26
const FLICK = { speed: 0.11, window: 80 }

export function mountGlassSwitch(host: HTMLElement): () => void {
  if (!getGlassEngine()) return () => {}

  const unit = HEIGHT_PX / TRACK.h
  const w = TRACK.w * unit
  const h = TRACK.h * unit
  const travel = TRACK.w - KNOB.w - PAD * 2

  const isOn = () => host.classList.contains('is-on') || host.getAttribute('aria-checked') === 'true'
  const isDisabled = () => host.matches(":disabled, [aria-disabled='true']")

  const sim = {
    pos: { x: isOn() ? 1 : 0, v: 0 } as Spring,
    press: { x: 0, v: 0 } as Spring,
    pressed: false,
    dragPos: null as number | null,
  }

  let drag: { id: number; startX: number; startPos: number; moved: boolean; trail: { x: number; t: number }[] } | null = null
  let suppressClick = false
  let disposed = false
  let handle: GlassViewHandle | null = null

  const canvas = document.createElement('canvas')
  canvas.setAttribute('aria-hidden', 'true')
  Object.assign(canvas.style, {
    position: 'absolute',
    pointerEvents: 'none',
    zIndex: '2',
    left: `${(-MARGIN.x * unit).toFixed(2)}px`,
    top: `${(-MARGIN.top * unit).toFixed(2)}px`,
    width: `${((TRACK.w + MARGIN.x * 2) * unit).toFixed(2)}px`,
    height: `${((TRACK.h + MARGIN.top + MARGIN.bottom) * unit).toFixed(2)}px`,
  })

  const prevWidth = host.style.width
  const prevHeight = host.style.height
  const prevTouchAction = host.style.touchAction
  host.style.width = `${w.toFixed(1)}px`
  host.style.height = `${h.toFixed(1)}px`
  host.style.touchAction = 'none'
  host.insertBefore(canvas, host.firstChild)

  const localX = (e: PointerEvent) => e.clientX - host.getBoundingClientRect().left

  const onPointerDown = (e: PointerEvent) => {
    if (isDisabled() || e.button !== 0 || drag) return
    host.setPointerCapture(e.pointerId)
    sim.pressed = true
    drag = {
      id: e.pointerId,
      startX: localX(e),
      startPos: isOn() ? 1 : 0,
      moved: false,
      trail: [{ x: localX(e), t: e.timeStamp }],
    }
    handle?.invalidate()
  }

  const onPointerMove = (e: PointerEvent) => {
    if (!drag || e.pointerId !== drag.id) return
    drag.trail.push({ x: localX(e), t: e.timeStamp })
    while (drag.trail.length > 2 && e.timeStamp - drag.trail[0].t > FLICK.window) drag.trail.shift()
    const dx = localX(e) - drag.startX
    if (!drag.moved && Math.abs(dx) < 3) return
    drag.moved = true
    sim.dragPos = saturate(drag.startPos + dx / (travel * unit))
    handle?.invalidate()
  }

  const onPointerUp = (e: PointerEvent) => {
    if (drag && e.pointerId !== drag.id) return
    const d = drag
    drag = null
    sim.pressed = false
    if (!d) return
    if (e.type === 'pointercancel') {
      sim.dragPos = null
      handle?.invalidate()
      return
    }
    if (d.moved) {
      const first = d.trail[0]
      const span = e.timeStamp - first.t
      const speed = span > 0 && span <= FLICK.window * 2 ? (localX(e) - first.x) / span : 0
      const next = Math.abs(speed) >= FLICK.speed ? speed > 0 : (sim.dragPos ?? 0) > 0.5
      sim.dragPos = null
      if (next !== isOn()) {
        suppressClick = true
        host.click()
      } else {
        // 拖回原位未改状态时，拦截紧随其后的 click，防止误切换。
        suppressClick = true
        requestAnimationFrame(() => {
          suppressClick = false
        })
      }
      handle?.invalidate()
      return
    }
    sim.dragPos = null
    handle?.invalidate()
  }

  const onClickCapture = (e: MouseEvent) => {
    if (!suppressClick) return
    suppressClick = false
    // 只有未变化回弹才吞掉 click；实际 state 变更的 click 由 pointerup 直接驱动 Vue 回调。
    if (!drag) {
      // 保留给同一状态拖回取消的拦截窗口
    }
    void e
  }

  // 更准确的拦截：记录需要吞掉 click 的时间戳
  let swallowUntil = 0
  const onPointerUpClean = (e: PointerEvent) => {
    if (drag && e.pointerId !== drag.id) return
    const d = drag
    drag = null
    sim.pressed = false
    if (!d) return
    if (e.type === 'pointercancel') {
      sim.dragPos = null
      handle?.invalidate()
      return
    }
    if (d.moved) {
      const first = d.trail[0]
      const span = e.timeStamp - first.t
      const speed = span > 0 && span <= FLICK.window * 2 ? (localX(e) - first.x) / span : 0
      const next = Math.abs(speed) >= FLICK.speed ? speed > 0 : (sim.dragPos ?? 0) > 0.5
      sim.dragPos = null
      swallowUntil = performance.now() + 80
      if (next !== isOn()) {
        swallowUntil = 0
        host.click()
      }
      handle?.invalidate()
      return
    }
    sim.dragPos = null
    handle?.invalidate()
  }

  const guardClick = (e: MouseEvent) => {
    if (swallowUntil > performance.now()) {
      swallowUntil = 0
      e.preventDefault()
      e.stopImmediatePropagation()
    }
  }
  void onClickCapture
  void onPointerUp

  host.addEventListener('click', guardClick, { capture: true })
  host.addEventListener('pointerdown', onPointerDown)
  host.addEventListener('pointermove', onPointerMove)
  host.addEventListener('pointerup', onPointerUpClean)
  host.addEventListener('pointercancel', onPointerUpClean)

  const mo = new MutationObserver(() => {
    if (!disposed && host.isConnected && canvas.parentElement !== host) {
      host.insertBefore(canvas, host.firstChild)
    }
    handle?.invalidate()
  })
  mo.observe(host, { childList: true, attributes: true, attributeFilter: ['class', 'aria-checked', 'disabled'] })

  void getGlassRuntime()
    .then((runtime) =>
      runtime.createView(canvas, () => ({
        width: (TRACK.w + MARGIN.x * 2) * unit,
        height: (TRACK.h + MARGIN.top + MARGIN.bottom) * unit,
        unit,
        cursorLight: true,
        step(dt, reduced) {
          const target = sim.dragPos ?? (isOn() ? 1 : 0)
          if (reduced) {
            sim.pos = { x: target, v: 0 }
            sim.press = { x: sim.pressed ? 1 : 0, v: 0 }
            return false
          }
          const travelling = sim.dragPos === null && Math.abs(sim.pos.x - target) > 0.08
          const a =
            sim.dragPos !== null
              ? stepSpring(sim.pos, target, 40, 1, dt)
              : stepSpring(sim.pos, target, 15, 0.7, dt)
          const b = stepSpring(sim.press, sim.pressed || travelling ? 1 : 0, PRESS.omega, PRESS.zeta, dt)
          return a || b
        },
        draw(bg, _fg, tokens) {
          drawTrack(bg, {
            x: MARGIN.x * unit,
            y: (MARGIN.top + TRACK.h / 2) * unit,
            length: w,
            height: h,
            fillEnd: (MARGIN.x + TRACK.w) * unit,
            track: tokens.track,
            accent: '#5b7a4a',
            fillOpacity: saturate(sim.pos.x),
          })
          const k = (KNOB.h * 1.55) / 120
          const o = { ...scaleOptics(sliderOptics, k), refraction: 26, cornerRadius: 999 }
          const lens = pressedLens(sim.press.x, KNOB, { w: KNOB.w * 1.55, h: KNOB.h * 1.55 }, 1, o)
          return {
            ...lens,
            x: MARGIN.x + PAD + KNOB.w / 2 + sim.pos.x * travel,
            y: MARGIN.top + TRACK.h / 2,
            stretchX: 1,
            stretchY: 1,
            shiftX: 0,
            frostCenter: '#ffffff',
            frostEdge: '#e9ebef',
          }
        },
      })),
    )
    .then((view) => {
      if (disposed) {
        view.dispose()
        return
      }
      handle = view
      host.dataset.glassSwitchReady = ''
      view.invalidate()
    })
    .catch(() => {
      canvas.remove()
    })

  return () => {
    disposed = true
    handle?.dispose()
    handle = null
    canvas.remove()
    mo.disconnect()
    host.removeEventListener('click', guardClick, { capture: true })
    host.removeEventListener('pointerdown', onPointerDown)
    host.removeEventListener('pointermove', onPointerMove)
    host.removeEventListener('pointerup', onPointerUpClean)
    host.removeEventListener('pointercancel', onPointerUpClean)
    delete host.dataset.glassSwitchReady
    host.style.width = prevWidth
    host.style.height = prevHeight
    host.style.touchAction = prevTouchAction
  }
}
