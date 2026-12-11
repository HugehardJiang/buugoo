// Liquid Glass 宿主层适配器（忠实移植自 bilalgursen/liquid-glass glass-layer.tsx / glass-card.tsx，MIT）
import { drawAround, drawDom } from './dom-snapshot'
import {
  DESIGN_HEIGHT,
  PULL,
  SPRINGS,
  clamp,
  cohesionSoftness,
  getGlassEngine,
  lerp,
  mixRgb,
  rgbCss,
  smooth,
  stepSpring,
  surfaceColorOf,
  type GlassView,
  type Rgb,
  type Spring,
} from './engine'

export type GlassMaterial = 'clear' | 'tinted'
export type GlassDroplet = 'none' | 'apart' | 'merged'

export type GlassLayerControl = {
  dispose: () => void
  setDroplet: (next: GlassDroplet) => void
  pulse: (holdSeconds?: number) => void
  poke: () => void
}

export type GlassOptics = {
  tintColor?: string
  borderColor?: string
  borderAlpha?: number
  borderWidth?: number
  outlineColor?: string
  outlineAlpha?: number
  outlineWidth?: number
  frostMix?: number
  frostEdge?: number
  saturation?: number
  refraction?: number
  magnify?: number
  dispersion?: number
  clearBlur?: number
  clearBlurEdge?: number
  bevel?: number
  bendMode?: 'bezel' | 'radial'
  bendDepth?: number
  bendCurve?: number
  zoom?: number
  light?: number
  cursorLight?: boolean
  rim?: number
  rimWidth?: number
  rimShine?: number
  fresnel?: number
  inner?: number
  reflection?: number
  caustic?: number
  mirror?: number
  shadow?: number
  shadowSoftness?: number
  shadowOffset?: number
  shadowFlush?: boolean
  dark?: {
    tint?: number
    tintColor?: string
    borderColor?: string
    borderAlpha?: number
    outlineColor?: string
    outlineAlpha?: number
  }
}

export type MountLayerOptions = {
  material: GlassMaterial
  tint?: number
  blur?: number
  live?: boolean
  swell?: boolean
  pull?: boolean
  card?: boolean
  droplet?: GlassDroplet
  except?: string
  optics?: GlassOptics
}

// 与官方 GlassCard / GlassDialog 一致的精确光学参数（暖象牙通透玻璃基底，左上折射高光棱边，顶部零暗反射）。
export const CARD_OPTICS: GlassOptics = {
  tintColor: '#fbfaf6',
  bendMode: 'bezel',
  bendDepth: 16,
  refraction: 0.85,
  dispersion: 0.05,
  rimShine: 0.58,
  borderColor: '#141413',
  borderAlpha: 0.085,
  borderWidth: 0.5,
  outlineColor: '#000000',
  outlineAlpha: 0,
  outlineWidth: 0.1,
  frostMix: 1,
  frostEdge: 1,
  saturation: 1.4,
  magnify: 0,
  reflection: 0,
  inner: 0,
  caustic: 0.05,
  light: 0,
  cursorLight: false,
  shadow: 0,
}

export const CLEAR_OPTICS: GlassOptics = {
  tintColor: '#fbfaf6',
  bendMode: 'bezel',
  bendDepth: 12,
  refraction: 1,
  dispersion: 0.1,
  rimShine: 0.76,
  borderColor: '#141413',
  borderAlpha: 0.09,
  borderWidth: 0.5,
  reflection: 0,
  inner: 0,
  caustic: 0.08,
  rim: 0.65,
  shadow: 0.12,
}

// 与官方 GlassButton 主行动按钮匹配：利落微棱边与收敛高度投影，关闭顶部暗反射确保上下受光均衡。
export const PRIMARY_OPTICS: GlassOptics = {
  bevel: 0.52,
  rim: 0.72,
  fresnel: 0.55,
  reflection: 0,
  inner: 0.06,
  caustic: 0.12,
  shadow: 0.22,
  shadowSoftness: 0.6,
  shadowOffset: 0.28,
}

// 次级/描边/筛选胶囊按钮融入暖纸画布：清爽左上受光与克制着地感，绝不上面暗下面亮。
export const SECONDARY_OPTICS: GlassOptics = {
  borderColor: '#141413',
  borderAlpha: 0.09,
  borderWidth: 0.5,
  bevel: 0.4,
  rim: 0.58,
  fresnel: 0.45,
  reflection: 0,
  inner: 0.03,
  caustic: 0.08,
  shadow: 0.06,
  shadowSoftness: 0.55,
  shadowOffset: 0.18,
}

// 统一合并工具条（GlassButtonGroup / 轮播切换条）：真实背景折射 + 左上亮边 + 柔和暖象牙微染。
export const GROUP_OPTICS: GlassOptics = {
  tintColor: '#fbfaf6',
  bendMode: 'bezel',
  bendDepth: 11,
  refraction: 0.9,
  dispersion: 0.08,
  rimShine: 0.72,
  borderColor: '#141413',
  borderAlpha: 0.09,
  borderWidth: 0.5,
  reflection: 0,
  inner: 0,
  caustic: 0.06,
  rim: 0.55,
  fresnel: 0.4,
  shadow: 0.08,
  shadowSoftness: 0.55,
  shadowOffset: 0.2,
}

// 悬浮弹出菜单与选择器浮层光学参数。
export const POPOVER_OPTICS: GlassOptics = {
  tintColor: '#fbfaf6',
  bendMode: 'bezel',
  bendDepth: 12,
  borderColor: '#141413',
  borderAlpha: 0.09,
  borderWidth: 0.5,
  frostMix: 1,
  frostEdge: 1,
  saturation: 1.35,
  refraction: 0.85,
  dispersion: 0.04,
  rimShine: 0.65,
  magnify: 0,
  reflection: 0,
  inner: 0,
  caustic: 0.04,
  light: 0,
  cursorLight: false,
  shadow: 0,
}

// 与官方 GlassToast 匹配的深墨玻璃胶囊光学参数。
export const DARK_PILL_OPTICS: GlassOptics = {
  tintColor: '#1b1b19',
  borderColor: '#ffffff',
  borderAlpha: 0.24,
  borderWidth: 0.55,
  frostMix: 0.89,
  frostEdge: 1.15,
  saturation: 1.45,
  refraction: 1,
  bendMode: 'radial',
  bendDepth: 0.7,
  bendCurve: 12,
  dispersion: 0,
  magnify: 0,
  reflection: 0,
  inner: 0,
  caustic: 0.04,
  light: 0.4,
  cursorLight: false,
  shadow: 0.55,
}

// 与官方 GlassToast 匹配的轻透磨砂液态玻璃光学参数（显式锚定浅底，高可读性）。
export const TOAST_OPTICS: GlassOptics = {
  tintColor: '#fbfaf6',
  bendMode: 'bezel',
  bendDepth: 12,
  borderColor: '#141413',
  borderAlpha: 0.08,
  borderWidth: 0.4,
  frostMix: 0.9,
  frostEdge: 1.1,
  saturation: 1.45,
  refraction: 0.85,
  dispersion: 0.05,
  rimShine: 0.55,
  magnify: 0,
  reflection: 0,
  inner: 0,
  caustic: 0.04,
  light: 0,
  cursorLight: false,
  shadow: 0,
}

const PRESS_SCALE = 1.08
const HOVER_SCALE = 1.04
const HOVER_GROW = 0.08
const MAX_GROW_PX = 6
const DROPLET_GAP = 0.25
const PULSE = 0.16
const NOD_AT = 0.15
const PULSE_KICK = { x: 24, y: 20 }
const PULSE_BEND = { amount: 0.5, in: 30, out: 5, even: 4, back: 12 }

// 从当前父级向上合成半透明背景（如 Modal 暗色遮罩），还原真实合成后的浅底色。
function resolveOpaqueSurface(
  start: Element | null,
  engine: NonNullable<ReturnType<typeof getGlassEngine>>,
): Rgb {
  const stack: { rgb: Rgb; a: number }[] = []
  let cur: Element | null = start
  while (cur) {
    const bg = getComputedStyle(cur).backgroundColor
    if (bg && bg !== 'transparent') {
      const c = engine.resolveColor(bg)
      if (c[3] > 0.01) {
        stack.push({ rgb: [c[0], c[1], c[2]], a: c[3] })
        if (c[3] >= 0.98) break
      }
    }
    cur = cur.parentElement
  }
  const base = engine.resolveColor(surfaceColorOf(document.body))
  let out: Rgb = base[3] >= 0.98 ? [base[0], base[1], base[2]] : [250 / 255, 249 / 255, 245 / 255]
  for (let i = stack.length - 1; i >= 0; i--) {
    out = mixRgb(out, stack[i].rgb, stack[i].a)
  }
  return out
}

const noopControl: GlassLayerControl = {
  dispose: () => {},
  setDroplet: () => {},
  pulse: () => {},
  poke: () => {},
}

export function mountGlassLayer(host: HTMLElement, options: MountLayerOptions): () => void {
  return mountGlassLayerControl(host, options).dispose
}

export function mountGlassLayerControl(host: HTMLElement, options: MountLayerOptions): GlassLayerControl {
  const engine = getGlassEngine()
  if (!engine) return noopControl

  const {
    material,
    tint = 0.6,
    blur = 0,
    live = false,
    swell = true,
    pull = true,
    card = false,
    droplet: initialDroplet = 'none',
    except,
    optics: o,
  } = options

  let dropletMode: GlassDroplet = initialDroplet
  let hasDroplet = false

  const clear = material === 'clear'
  const canvas = document.createElement('canvas')
  canvas.setAttribute('aria-hidden', 'true')
  Object.assign(canvas.style, {
    position: 'absolute',
    zIndex: '-1',
    maxWidth: 'none',
    pointerEvents: 'none',
    width: '0px',
    height: '0px',
  })

  host.dataset.glassHost = ''
  if (card) host.dataset.glassCard = ''
  host.insertBefore(canvas, host.firstChild)

  const ctx = canvas.getContext('2d')
  if (!ctx) {
    canvas.remove()
    delete host.dataset.glassHost
    delete host.dataset.glassCard
    return noopControl
  }

  let w = 0
  let h = 0
  let corner: number | null = null
  let corners: [number, number, number, number] | null = null
  let surface: Rgb = [1, 1, 1]
  let color: [Rgb, Rgb] = [
    [1, 1, 1],
    [1, 1, 1],
  ]
  let border: [Rgb, Rgb] | null = null
  let borderAlpha = 1
  let outline: { color: Rgb; alpha: number } | null = null
  let darkGlass = false
  let colorT = 1
  let unpaintable = false
  let sampled = false
  let pressed = false
  let hovered = false
  let ready = false

  const page = {
    canvas: document.createElement('canvas'),
    ctx: null as CanvasRenderingContext2D | null,
    key: '',
    at: 0,
    stale: true,
    fill: '',
    size: '',
    lx: 0,
    ly: 0,
    sx: 0,
    sy: 0,
    pinned: [] as Element[],
    painted: [] as Element[],
    pins: [] as { left: number; top: number; right: number; bottom: number }[],
    rigid: false,
    scrolled: false,
  }

  const press: Spring = { x: 0, v: 0 }
  const growX: Spring = { x: 0, v: 0 }
  const growY: Spring = { x: 0, v: 0 }
  const scale: Spring = { x: 1, v: 0 }
  const drop: Spring = { x: initialDroplet === 'apart' ? 1 : 0, v: 0 }
  let closing = initialDroplet === 'apart' ? 0 : 1
  let settle = 0
  let nod = 0
  let nodDue = false
  let bend = 0
  let bendFrom = 0
  let bent = ''
  const setBend = (next: string) => {
    if (bent === next) return
    bent = next
    if (next) host.style.setProperty('--glass-bend', next)
    else host.style.removeProperty('--glass-bend')
  }
  const playNod = () => {
    nodDue = false
    if (hovered) {
      growX.v += PULSE_KICK.x
      growY.v += PULSE_KICK.y
    } else {
      nod = PULSE
    }
  }
  let unstretched = ''
  let unstretchedAt = ''

  const maxScale = () => 1 + (2 * MAX_GROW_PX) / Math.max(w, 1)

  const dirty = () => {
    view.dirty = true
    engine.wake()
  }

  const view: GlassView = {
    canvas,
    ctx,
    dirty: true,
    visible: false,
    button: swell,
    pull: pull && swell,
    grow: 1,
    step: (dt, still) => {
      if (still) {
        press.x = growX.x = growY.x = press.v = growX.v = growY.v = 0
        drop.x = hasDroplet && dropletMode === 'apart' ? 1 : 0
        drop.v = 0
        closing = drop.x ? 0 : 1
        bendFrom = hovered ? 1 : 0
        settle = nod = bend = 0
        nodDue = false
        setBend('')
        scale.x = 1
        view.grow = 1
        if (colorT !== 1) view.dirty = true
        colorT = 1
        return false
      }
      const greeting = settle > 0
      settle = Math.max(0, settle - dt)
      const nodding = nod > 0
      nod = Math.max(0, nod - dt)
      const hov = hovered || greeting || nodding ? 1 : 0
      const down = pressed || (swell && view.held === true) || greeting
      const target = down ? Math.min(PRESS_SCALE, maxScale()) : hov ? Math.min(HOVER_SCALE, maxScale()) : 1
      const a = stepSpring(press, down ? 1 : 0, SPRINGS.press, dt)
      const b = stepSpring(growX, hov, SPRINGS.hoverX, dt)
      const c = stepSpring(growY, hov, SPRINGS.hoverY, dt)
      const d = stepSpring(scale, target, SPRINGS.press, dt)
      const apart = dropletMode === 'apart' && view.visible && !pressed
      const e = hasDroplet ? stepSpring(drop, apart ? 1 : 0, apart ? SPRINGS.dropletOut : SPRINGS.dropletIn, dt) : false
      closing = clamp(closing + (apart ? -1 : 1) * dt * 12)
      if (nodDue && (apart || drop.x < NOD_AT)) playNod()
      bend = clamp(bend + ((greeting ? 1 : 0) - bend) * Math.min(1, dt * (greeting ? PULSE_BEND.in : PULSE_BEND.out)))
      if (!greeting && bend < 0.004) bend = 0
      bendFrom = clamp(bendFrom + (hov - bendFrom) * Math.min(1, dt * (hov > bendFrom ? PULSE_BEND.even : PULSE_BEND.back)))
      const by = bend * PULSE_BEND.amount * 2 * HOVER_GROW
      setBend(bend ? `${(1 + (by * (growX.x - bendFrom) * h) / Math.max(w, 1)).toFixed(4)} ${(1 + by * (growY.x - bendFrom)).toFixed(4)}` : '')
      view.grow = scale.x
      const fading = 1 - colorT > 0.004
      colorT = fading ? colorT + (1 - colorT) * Math.min(1, dt * 14) : 1
      return a || b || c || d || e || greeting || nodding || nodDue || bend > 0 || fading || (clear && live && view.visible)
    },
    lens: (refresh) => {
      if (refresh) {
        w = host.offsetWidth
        h = host.offsetHeight
        const style = getComputedStyle(host)
        const pxOf = (rounding: string) =>
          rounding.endsWith('%') ? (Math.min(w, h) * parseFloat(rounding)) / 100 : parseFloat(rounding) || 0
        const px = pxOf(style.borderTopLeftRadius)
        corner = px >= Math.min(w, h) / 2 - 0.5 ? null : px
        const four: [number, number, number, number] = [
          px,
          pxOf(style.borderTopRightRadius),
          pxOf(style.borderBottomRightRadius),
          pxOf(style.borderBottomLeftRadius),
        ]
        corners = corner !== null && four.some((r) => Math.abs(r - px) > 0.01) ? four : null
        const hadDrop = hasDroplet
        hasDroplet =
          dropletMode !== 'none' && [...host.children].some((child) => child.hasAttribute('data-glass-drop'))
        if (hasDroplet !== hadDrop) engine.wake()

        surface = resolveOpaqueSurface(host.parentElement, engine)

        if (clear) {
          const luminance = 0.2126 * surface[0] + 0.7152 * surface[1] + 0.0722 * surface[2]
          const custom =
            o?.tintColor ||
            getComputedStyle(host).getPropertyValue('--glass-tint').trim() ||
            (luminance > 0.5 ? '' : (o?.dark?.tintColor ?? ''))
          const t = custom ? engine.resolveColor(custom) : null
          const tc: Rgb = t ? [t[0], t[1], t[2]] : luminance > 0.5 ? [1, 1, 1] : [0, 0, 0]
          const tone = 0.2126 * tc[0] + 0.7152 * tc[1] + 0.0722 * tc[2] > 0.5 ? 'light' : 'dark'
          if (host.dataset.glassTone !== tone) host.dataset.glassTone = tone
          darkGlass = tone === 'dark'
          color = [tc, tc]
          const line = darkGlass ? { ...o, ...o?.dark } : o
          const bc = line?.borderColor && (line.borderAlpha ?? 0) > 0 ? engine.resolveColor(line.borderColor) : null
          border = bc ? [[bc[0], bc[1], bc[2]], [bc[0], bc[1], bc[2]]] : null
          borderAlpha = bc ? clamp((line?.borderAlpha ?? 0) * bc[3]) : 1
          const oc = (line?.outlineAlpha ?? 0) > 0 ? engine.resolveColor(line?.outlineColor || '#000000') : null
          outline = oc ? { color: [oc[0], oc[1], oc[2]], alpha: clamp((line?.outlineAlpha ?? 0) * oc[3]) } : null
          colorT = 1
          sampled = true
          unpaintable = false
        } else {
          const had = 'glassReady' in host.dataset
          const transition = host.style.transition
          host.style.transition = 'none'
          if (had) delete host.dataset.glassReady
          const st = getComputedStyle(host)
          const fill = engine.resolveColor(st.backgroundColor)
          const bw = st.borderTopStyle === 'solid' ? parseFloat(st.borderTopWidth) || 0 : 0
          const bc = engine.resolveColor(st.borderTopColor)
          const cannot = st.backgroundImage !== 'none' || (st.borderTopStyle !== 'solid' && st.borderTopStyle !== 'none')
          if (had) {
            host.dataset.glassReady = ''
            void getComputedStyle(host).backgroundColor
          }
          host.style.transition = transition
          const next = mixRgb(surface, [fill[0], fill[1], fill[2]], fill[3])
          const nextBorder: Rgb | null = bw > 0 && bc[3] > 0.02 ? mixRgb(next, [bc[0], bc[1], bc[2]], bc[3]) : null
          unpaintable = cannot || (fill[3] < 0.02 && !nextBorder)
          const now = sampled ? mixRgb(color[0], color[1], colorT) : next
          const nowBorder = sampled && border ? mixRgb(border[0], border[1], colorT) : (nextBorder ?? next)
          const changed = sampled && (now.some((v, i) => Math.abs(v - next[i]) > 0.004) || !!border !== !!nextBorder)
          color = [now, next]
          border = nextBorder ? [nowBorder, nextBorder] : null
          colorT = changed ? 0 : 1
          sampled = true
          if (changed) engine.wake()
        }
      }
      if (w < 2 || h < 2) return null
      if (unpaintable) {
        if (ready) {
          ready = false
          delete host.dataset.glassReady
        }
        return null
      }

      const p = clamp(press.x, -0.12, 1.15)
      const s = Math.max(0.5, scale.x)
      const k = lerp(1, Math.min(PRESS_SCALE, maxScale()), p) / s
      const grow = (h * HOVER_GROW) / s
      const t = hasDroplet ? clamp(drop.x, 0, 1.06) : 0
      const pullLen = h * (1 + DROPLET_GAP) * t
      const sh = Math.max(1, h)
      const hy = (h / 2) * k + grow * growY.x
      const dropX = (w / 2 - h / 2) * k + grow * lerp(growX.x - growY.x, growX.x * 0.5, smooth(0, 0.15, t))
      const reach = Math.max((w / 2) * k + grow * growX.x, t > 0.001 ? dropX + hy : 0)
      const px = view.pulled?.sx ?? 1
      const py = view.pulled?.sy ?? 1
      const most = px === 1 && py === 1 ? 0 : Math.max(w, h) <= PULL.smallUntil ? PULL.smallStretchMax : PULL.stretchMax
      const melt = swell ? Math.ceil(cohesionSoftness(h) / 4) + 3 : 0
      const cast = (o?.shadow ?? 1) > 0
      const softly = (swell ? 34 : 34 * 0.6) * Math.max(0.05, o?.shadowSoftness ?? 1) * 1.5
      const below = ((swell ? 22 : 22 * 0.5) * Math.max(0, o?.shadowOffset ?? 1) * 1.6 + softly) / DESIGN_HEIGHT
      const beside = cast && (o?.shadowSoftness ?? 1) > 1 ? Math.ceil((sh * softly) / DESIGN_HEIGHT) + 8 : 0
      const padX = Math.max(8, Math.ceil(reach * (1 + most) - w / 2 + 2), melt, beside)
      const above = Math.max(10, Math.ceil(hy * (1 + most) - h / 2 + 2), melt, Math.ceil(beside / 3))
      const padBottom = !cast ? above : Math.round(sh * Math.max(0.8, below + 0.08) + 4)

      const origin = `${padX + w / 2}px ${above + h / 2}px`
      const undo = px === 1 && py === 1 ? '' : `${(1 / px).toFixed(6)} ${(1 / py).toFixed(6)}`
      if (undo !== unstretched || (undo && origin !== unstretchedAt)) {
        canvas.style.transformOrigin = unstretchedAt = origin
        canvas.style.scale = unstretched = undo
      }

      const rect = host.getBoundingClientRect()
      const pc = clamp(press.x)
      const unit = sh / DESIGN_HEIGHT
      const bevel = lerp(DESIGN_HEIGHT * 0.42, 62, pc)
      const radius = corner === null ? 999 : corner * (hy / (h / 2))
      const each = corners ? (corners.map((r) => r * (hy / (h / 2))) as [number, number, number, number]) : undefined
      const strength = Math.max(clamp(o?.light ?? 1, 0, 3), 1e-4)
      const bridge = h * 0.34 * py * smooth(0, 0.15, t) * (1 - smooth(0.8, 1, t))
      const dip = Math.hypot(hy * py, (pullLen * k * px) / 2) - hy * py
      // 禁用按钮不再投射厚重阴影，避免淡化按钮底下出现脏暗晕。
      const disabledNow = isDisabled()
      const shadowScale = disabledNow ? 0 : Math.max(0, o?.shadow ?? 1)

      return {
        left: -padX - host.clientLeft,
        top: -above - host.clientTop,
        width: w + 2 * padX,
        height: h + above + padBottom,
        unit,
        cx: padX + w / 2,
        cy: above + h / 2,
        hx: ((w / 2 - pullLen / 2) * k + grow * growX.x) * px,
        hy: hy * py,
        radius,
        corners: each,
        bodyX: (-pullLen / 2) * k * px,
        droplet:
          t > 0.001
            ? {
                x: dropX * px,
                r: hy * py,
                k: lerp(bridge, Math.min(bridge, 4 * dip), closing),
              }
            : undefined,
        bevel: (corner === null ? bevel : Math.min(bevel, (radius / unit) * 1.2)) * Math.max(0.05, o?.bevel ?? 1),
        band: corner === null || hasDroplet ? undefined : bevel * 0.35 * Math.max(0.05, o?.bendDepth ?? 1),
        shadow: (0.12 * lerp(0.55, 1, pc) * shadowScale) / strength,
        shadowSoftness: 34 * lerp(0.6, 1, pc) * Math.max(0.05, o?.shadowSoftness ?? 1),
        shadowOffset: 22 * lerp(0.5, 1, pc) * Math.max(0, o?.shadowOffset ?? 1),
        shadowFlush: o?.shadowFlush,
        strength,
        tune: o && {
          rim: o.rim,
          rimWidth: o.rimWidth,
          fresnel: o.fresnel,
          inner: o.inner,
          reflection: o.reflection,
          caustic: o.caustic,
          mirror: o.mirror,
          bendCurve: o.bendCurve,
          bendDepth: o.bendDepth,
          saturation: o.saturation,
          frostEdge: o.frostEdge,
        },
        color: mixRgb(color[0], color[1], colorT),
        border: border ? mixRgb(border[0], border[1], colorT) : undefined,
        borderAlpha: clear ? borderAlpha : undefined,
        borderWidth: clear ? o?.borderWidth : undefined,
        outline: clear && outline ? { ...outline, width: Math.max(0, o?.outlineWidth ?? 1) } : undefined,
        surface,
        edgeClear: 0.2,
        cursorLight: o?.cursorLight ?? true,
        pointerLight: true,
        reflection: !clear
          ? undefined
          : {
              height: sh,
              live,
              paint: (around, reachPx) => {
                const r = host.getBoundingClientRect()
                const box = {
                  left: r.left + (r.width - w) / 2 - padX,
                  top: r.top + (r.height - h) / 2 - above,
                  width: w + 2 * padX,
                  height: h + above + padBottom,
                }
                drawAround(around, document.body, box, reachPx, {
                  skip: (el) => el === host || el.hasAttribute('data-glass-skip') || (!!except && el.matches(except)),
                  onStale: dirty,
                })
              },
            },
        refraction: !clear
          ? undefined
          : {
              paint: (back) => {
                back.translate(padX, above)
                const fill = rgbCss(surface)
                const recoloured = fill !== page.fill
                page.fill = fill
                back.fillStyle = fill
                back.fillRect(-padX, -above, w + 2 * padX, h + above + padBottom)
                const r = host.getBoundingClientRect()
                const lx = r.left + (r.width - w) / 2
                const ly = r.top + (r.height - h) / 2
                const target = back.canvas
                const key = `${target.width}:${target.height}:${Math.round(lx * 2)}:${Math.round(ly * 2)}:${Math.round(scrollX)}:${Math.round(scrollY)}`
                const now = performance.now()
                if (!page.ctx) page.ctx = page.canvas.getContext('2d')
                const region = { left: lx - padX, top: ly - above, right: lx + w + padX, bottom: ly + h + padBottom }
                const dx = lx - page.lx + scrollX - page.sx
                const dy = ly - page.ly + scrollY - page.sy
                const touching = page.pinned.filter((el) => {
                  const b = el.getBoundingClientRect()
                  return b.width > 0 && b.height > 0 && b.right > region.left && b.left < region.right && b.bottom > region.top && b.top < region.bottom
                })
                const still =
                  scrollX === page.sx && scrollY === page.sy
                    ? touching.every((el) => page.painted.includes(el))
                    : page.rigid &&
                      !touching.length &&
                      !page.pins.some((b) => b.right > dx - padX && b.left < dx + w + padX && b.bottom > dy - above && b.top < dy + h + padBottom)
                const rides = !live && still && page.size === `${target.width}:${target.height}` && Math.abs(dx) < 0.05 && Math.abs(dy) < 0.05
                const byScroll = page.scrolled
                page.scrolled = false
                const moved = key !== page.key
                const aged = now - page.at > (live ? 12 : 120)
                const carried = rides && byScroll
                const again = !!page.ctx && (page.stale || recoloured || (moved && !rides) || (aged && !carried))
                if (page.ctx && again) {
                  page.stale = false
                  page.key = key
                  page.at = now
                  page.size = `${target.width}:${target.height}`
                  page.lx = lx
                  page.ly = ly
                  page.sx = scrollX
                  page.sy = scrollY
                  const at = back.getTransform()
                  if (page.canvas.width !== target.width || page.canvas.height !== target.height) {
                    page.canvas.width = target.width
                    page.canvas.height = target.height
                  }
                  const pc2 = page.ctx
                  pc2.setTransform(1, 0, 0, 1, 0, 0)
                  pc2.clearRect(0, 0, page.canvas.width, page.canvas.height)
                  pc2.setTransform(at.a, at.b, at.c, at.d, at.e, at.f)
                  const found = { pinned: [] as Element[], touched: false, loose: false }
                  drawDom(pc2, document.body, {
                    origin: { left: lx, top: ly },
                    region,
                    pinnedIn: region,
                    skip: (el) => el === host || el.hasAttribute('data-glass-skip') || !!view.near?.includes(el) || (!!except && el.matches(except)),
                    onStale: () => {
                      page.stale = true
                      view.dirty = true
                      engine.wake()
                    },
                    found,
                  })
                  page.pinned = found.pinned
                  page.rigid = !found.loose
                  page.painted = []
                  page.pins = []
                  for (const el of found.touched ? found.pinned : []) {
                    const b = el.getBoundingClientRect()
                    if (!(b.width > 0 && b.height > 0 && b.right > region.left && b.left < region.right && b.bottom > region.top && b.top < region.bottom)) continue
                    page.painted.push(el)
                    page.pins.push({ left: b.left - lx, top: b.top - ly, right: b.right - lx, bottom: b.bottom - ly })
                  }
                }
                back.save()
                back.setTransform(1, 0, 0, 1, 0, 0)
                back.drawImage(page.canvas, 0, 0)
                back.restore()
                return again || recoloured
              },
              refract: lerp(44, 37, pc) * Math.max(0, o?.refraction ?? 1),
              magnify: Math.max(0, o?.magnify ?? 0),
              dispersion: Math.max(0, o?.dispersion ?? 0.12),
              blurCenter: Math.max(0, o?.clearBlur ?? 0.35),
              blurEdge: Math.max(0, o?.clearBlurEdge ?? 2.2),
              frost: clamp(darkGlass ? (o?.dark?.tint ?? tint) : tint),
              blur,
              blurMix: o?.frostMix,
              radial: o?.bendMode === 'radial' ? 0.065 * Math.max(0, o?.refraction ?? 1) : undefined,
              bezel:
                o?.bendMode === 'bezel'
                  ? {
                      depth: Math.max(2, Math.min(sh * 0.48, o.bendDepth ?? 14)),
                      bend: lerp(12, 16, pc) * Math.max(0, o.refraction ?? 1),
                      zoom: o.zoom ?? 1,
                      split: o.dispersion ?? 0.08,
                      shine: o.rimShine ?? 0.65,
                    }
                  : undefined,
            },
        screenX: rect.left + rect.width / 2,
        screenY: rect.top + rect.height / 2,
        scale: rect.width / Math.max(w * px, 1e-3),
      }
    },
    drawn: () => {
      if (ready) return
      ready = true
      host.dataset.glassReady = ''
    },
    lost: () => {
      delete host.dataset.glassReady
      view.grow = 1
    },
  }

  const isDisabled = () => host.matches(":disabled, [aria-disabled='true']")
  const onDown = () => {
    if (!swell || isDisabled()) return
    pressed = true
    engine.wake()
  }
  const onUp = () => {
    pressed = false
    engine.wake()
  }
  const onEnter = (e: PointerEvent) => {
    if (!swell || e.pointerType !== 'mouse' || isDisabled()) return
    hovered = true
    dirty()
  }
  const onLeave = () => {
    pressed = false
    hovered = false
    dirty()
  }

  host.addEventListener('pointerdown', onDown)
  host.addEventListener('pointerup', onUp)
  host.addEventListener('pointercancel', onUp)
  host.addEventListener('pointerenter', onEnter)
  host.addEventListener('pointerleave', onLeave)

  const io = new IntersectionObserver(([entry]) => {
    view.visible = entry.isIntersecting
    dirty()
  })
  io.observe(host)

  const ro = new ResizeObserver(dirty)
  ro.observe(host)

  host.addEventListener('glass-measure', dirty)
  host.addEventListener('transitionend', dirty)
  const settleTimer = window.setTimeout(dirty, 300)

  let disposed = false

  const mo = new MutationObserver(() => {
    // 防止 Vue 动态更新文本（el.textContent = ...）时抹除已挂载的 WebGL2 canvas
    if (!disposed && host.isConnected && canvas.parentElement !== host) {
      host.insertBefore(canvas, host.firstChild)
    }
    dirty()
  })
  mo.observe(host, {
    childList: true,
    attributes: true,
    attributeFilter: ['class', 'disabled', 'aria-pressed', 'aria-checked', 'aria-selected', 'aria-expanded', 'data-state'],
  })

  const onScroll = (e: Event) => {
    const box = e.target instanceof Element ? e.target : null
    if (!box) page.scrolled = true
    else if (box.contains(host)) page.stale = true
    else {
      const a = box.getBoundingClientRect()
      const b = canvas.getBoundingClientRect()
      if (!(a.right > b.left && a.left < b.right && a.bottom > b.top && a.top < b.bottom)) return
    }
    view.repaint = true
    engine.wake()
  }
  if (clear) window.addEventListener('scroll', onScroll, { passive: true, capture: true })

  engine.add(view)

  return {
    dispose: () => {
      disposed = true
      window.clearTimeout(settleTimer)
      engine.remove(view)
      ctx.clearRect(0, 0, canvas.width, canvas.height)
      canvas.remove()
      io.disconnect()
      ro.disconnect()
      mo.disconnect()
      host.removeEventListener('glass-measure', dirty)
      host.removeEventListener('transitionend', dirty)
      window.removeEventListener('scroll', onScroll, { capture: true })
      host.removeEventListener('pointerdown', onDown)
      host.removeEventListener('pointerup', onUp)
      host.removeEventListener('pointercancel', onUp)
      host.removeEventListener('pointerenter', onEnter)
      host.removeEventListener('pointerleave', onLeave)
      host.style.removeProperty('--glass-bend')
      delete host.dataset.glassHost
      delete host.dataset.glassCard
      delete host.dataset.glassReady
      delete host.dataset.glassTone
    },
    setDroplet: (next) => {
      const from = dropletMode
      if (from === next) return
      dropletMode = next
      if (from !== 'none' && next !== 'none' && swell && !isDisabled()) {
        if (hasDroplet && next === 'merged' && drop.x >= NOD_AT) nodDue = true
        else playNod()
      }
      dirty()
    },
    pulse: (holdSeconds) => {
      if (!swell || isDisabled()) return
      if (hovered) {
        growX.v += PULSE_KICK.x
        growY.v += PULSE_KICK.y
      }
      settle = Math.max(0, holdSeconds ?? PULSE)
      engine.light(view)
      dirty()
    },
    poke: dirty,
  }
}
