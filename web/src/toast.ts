// 全局轻提示：反色深墨微光胶囊，支持成功/告警状态点与内联「撤销」交互。
import { reactive } from 'vue'

export type ToastTone = 'default' | 'success' | 'danger'

export interface ToastOptions {
  ms?: number
  tone?: ToastTone
  actionLabel?: string
  onAction?: () => void
}

export interface ToastItem {
  id: number
  text: string
  tone: ToastTone
  actionLabel?: string
  onAction?: () => void
}

export const toasts = reactive<ToastItem[]>([])
let seq = 0
const timers = new Map<number, ReturnType<typeof setTimeout>>()

export function dismissToast(id: number) {
  const timer = timers.get(id)
  if (timer) {
    clearTimeout(timer)
    timers.delete(id)
  }
  const idx = toasts.findIndex((t) => t.id === id)
  if (idx >= 0) toasts.splice(idx, 1)
}

export function triggerToastAction(id: number) {
  const item = toasts.find((t) => t.id === id)
  if (!item) return
  const fn = item.onAction
  dismissToast(id)
  fn?.()
}

export function toast(text: string, msOrOptions: number | ToastOptions = 3200): number {
  const opts: ToastOptions = typeof msOrOptions === 'number' ? { ms: msOrOptions } : msOrOptions
  const ms = opts.ms ?? (opts.actionLabel ? 4600 : 3200)
  const tone: ToastTone = opts.tone ?? 'default'
  const id = ++seq

  // 同屏最多保留 4 条，避免连续点击刷屏遮挡界面。
  while (toasts.length >= 4) {
    dismissToast(toasts[0].id)
  }

  toasts.push({
    id,
    text,
    tone,
    actionLabel: opts.actionLabel,
    onAction: opts.onAction,
  })

  const timer = setTimeout(() => dismissToast(id), ms)
  timers.set(id, timer)
  return id
}
