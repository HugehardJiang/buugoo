// 全局液态玻璃轻提示队列（对应 bilalgursen/liquid-glass GlassToast / GlassToaster 交互模型）：
// 支持堆叠折叠/展开、悬停/聚焦暂停计时、滑动/角标关闭与离场柔焦动画。
import { reactive } from 'vue'

export type ToastTone = 'default' | 'success' | 'info' | 'warning' | 'danger' | 'loading'
export type ToastSwipeDir = 'left' | 'right' | 'up' | 'down'

export interface ToastOptions {
  ms?: number
  tone?: ToastTone
  description?: string
  actionLabel?: string
  onAction?: () => void
}

export interface ToastItem {
  id: number
  text: string
  description?: string
  tone: ToastTone
  actionLabel?: string
  onAction?: () => void
  leaving?: boolean
  swipeDir?: ToastSwipeDir
  duration: number
  remaining: number
  startedAt: number
}

export const toasts = reactive<ToastItem[]>([])
let seq = 0
let paused = false
const timers = new Map<number, ReturnType<typeof setTimeout>>()
const leaveTimers = new Map<number, ReturnType<typeof setTimeout>>()

const LEAVE_MS = 180

function startItemTimer(item: ToastItem) {
  clearItemTimer(item.id)
  if (item.leaving || item.tone === 'loading' || !Number.isFinite(item.remaining) || item.remaining <= 0) return
  if (paused) return
  item.startedAt = performance.now()
  const timer = setTimeout(() => dismissToast(item.id), item.remaining)
  timers.set(item.id, timer)
}

function clearItemTimer(id: number) {
  const timer = timers.get(id)
  if (timer) {
    clearTimeout(timer)
    timers.delete(id)
  }
}

export function pauseToasts() {
  if (paused) return
  paused = true
  const now = performance.now()
  for (const item of toasts) {
    if (item.leaving || item.tone === 'loading') continue
    if (timers.has(item.id)) {
      item.remaining = Math.max(0, item.remaining - (now - item.startedAt))
      clearItemTimer(item.id)
    }
  }
}

export function resumeToasts() {
  if (!paused) return
  paused = false
  for (const item of toasts) {
    if (item.leaving || item.tone === 'loading') continue
    if (item.remaining <= 0) {
      dismissToast(item.id)
    } else {
      startItemTimer(item)
    }
  }
}

export function dismissToast(id: number, swipeDir?: ToastSwipeDir) {
  clearItemTimer(id)
  const item = toasts.find((t) => t.id === id)
  if (!item || item.leaving) return
  item.leaving = true
  if (swipeDir) item.swipeDir = swipeDir
  const lt = setTimeout(() => {
    leaveTimers.delete(id)
    const idx = toasts.findIndex((t) => t.id === id)
    if (idx >= 0) toasts.splice(idx, 1)
  }, LEAVE_MS)
  leaveTimers.set(id, lt)
}

export function dismissAllToasts() {
  for (const item of [...toasts]) {
    dismissToast(item.id)
  }
}

export function triggerToastAction(id: number) {
  const item = toasts.find((t) => t.id === id)
  if (!item || item.leaving) return
  const fn = item.onAction
  dismissToast(id)
  fn?.()
}

function pushToast(text: string, msOrOptions: number | ToastOptions = 3600): number {
  const opts: ToastOptions = typeof msOrOptions === 'number' ? { ms: msOrOptions } : msOrOptions
  const ms = opts.ms ?? (opts.actionLabel ? 4800 : 3800)
  const tone: ToastTone = opts.tone ?? 'default'
  const id = ++seq

  // 同屏活跃通知最多保留 4 条，避免连续点击遮挡界面。
  const active = toasts.filter((t) => !t.leaving)
  for (let i = active.length - 1; i >= 3; i--) {
    dismissToast(active[i].id)
  }

  const item: ToastItem = reactive({
    id,
    text,
    description: opts.description,
    tone,
    actionLabel: opts.actionLabel,
    onAction: opts.onAction,
    leaving: false,
    duration: ms,
    remaining: ms,
    startedAt: performance.now(),
  })

  toasts.unshift(item)
  startItemTimer(item)
  return id
}

export const toast = Object.assign(pushToast, {
  success(text: string, opts: Omit<ToastOptions, 'tone'> = {}) {
    return pushToast(text, { ...opts, tone: 'success' })
  },
  info(text: string, opts: Omit<ToastOptions, 'tone'> = {}) {
    return pushToast(text, { ...opts, tone: 'info' })
  },
  warning(text: string, opts: Omit<ToastOptions, 'tone'> = {}) {
    return pushToast(text, { ...opts, tone: 'warning' })
  },
  error(text: string, opts: Omit<ToastOptions, 'tone'> = {}) {
    return pushToast(text, { ...opts, tone: 'danger' })
  },
  dismiss(id?: number) {
    if (id === undefined) dismissAllToasts()
    else dismissToast(id)
  },
})
