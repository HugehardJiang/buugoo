<script setup lang="ts">
// 对话内实时更新的记账回执卡片（1:1 复刻 kokonutui/ai-plan 交互设计：分段进度轨道、ResizeObserver 高度平滑、虚实时间线勾选与模糊滑入底栏）。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api, ApiError, type LedgerEntry, type LedgerReceipt } from '../api'
import { toast } from '../toast'

export interface LedgerLiveStep {
  id: string
  name: 'ledger_record' | 'ledger_split_summary'
  label: string
  status: 'running' | 'done' | 'error'
  input?: string
  summary?: string
}

export interface LedgerLiveCard {
  key: string
  groupId?: number
  hasCreate: boolean
  hasSplit: boolean
  running: boolean
  errorCount: number
  currentStepLabel: string
  receipt: LedgerReceipt | null
  steps: LedgerLiveStep[]
}

interface TimelineRow {
  key: string
  kind: 'done' | 'running' | 'pending' | 'error'
  category: string
  title: string
  direction: 'expense' | 'income' | 'refund'
  amountCents: number | null
  isRemainder: boolean
}

const props = defineProps<{ card: LedgerLiveCard }>()

const reverted = ref(false)
const busy = ref(false)

const receipt = computed(() => props.card.receipt)
const allEntries = computed<LedgerEntry[]>(() => receipt.value?.entries ?? [])

// 区分明确明细（与非汇总条目）和待继续拆分的「其余未细分」条目。
const itemizedEntries = computed(() => allEntries.value.filter((e) => e.record_kind !== 'summary'))
const remainderEntries = computed(() => allEntries.value.filter((e) => e.record_kind === 'summary'))

const isSummaryBatch = computed(() => {
  const r = receipt.value
  if (!r) return false
  return (r.group_id ?? 0) > 0 && r.reported_total_cents > 0
})

// 批次真实总额：若含同日对冲（existing_deducted_cents）则以 reported_total_cents 为总基准，否则取 effective_total_cents。
const batchTotalCents = computed(() => {
  const r = receipt.value
  if (!r) return 0
  if (r.effective_total_cents > 0) return r.effective_total_cents
  if (r.reported_total_cents > 0) return r.reported_total_cents
  return r.total_added_cents
})

const remainderCents = computed(() => {
  const r = receipt.value
  if (!r) return 0
  if (r.remainder_cents > 0) return r.remainder_cents
  return remainderEntries.value.reduce((sum, e) => sum + e.amount_cents, 0)
})

const itemizedSumCents = computed(() => itemizedEntries.value.reduce((sum, e) => sum + e.amount_cents, 0))

const itemizedPct = computed(() => {
  if (!isSummaryBatch.value) return 100
  const base = itemizedSumCents.value + remainderCents.value
  if (base <= 0) return 0
  return Math.min(100, Math.max(0, Math.round((itemizedSumCents.value * 100) / base)))
})

const dateText = computed(() => {
  const r = receipt.value
  if (!r) return ''
  return r.start_date === r.end_date ? r.start_date : `${r.start_date} ~ ${r.end_date}`
})

const cardTitle = computed(() => {
  const r = receipt.value
  if (r?.title) return r.title
  if (props.card.currentStepLabel) return props.card.currentStepLabel
  return props.card.hasSplit ? '拆分汇总明细' : '正在记账'
})

const statusInfo = computed(() => {
  const c = props.card
  if (reverted.value) return { key: 'reverted', text: '已撤销', tone: 'muted' }
  if (c.running) {
    const runningIdx = c.steps.findIndex((s) => s.status === 'running')
    const n = runningIdx >= 0 ? runningIdx + 1 : c.steps.length
    const text = c.steps.length > 1 ? `更新第 ${n} 步` : '正在写入'
    return { key: `run-${n}-${c.steps.length}`, text, tone: 'shimmer' }
  }
  if (c.errorCount > 0 && itemizedEntries.value.length === 0 && remainderEntries.value.length === 0) {
    return { key: 'error', text: '未完成', tone: 'error' }
  }
  if (isSummaryBatch.value) {
    if (remainderCents.value <= 0) {
      return { key: `done-full-${itemizedEntries.value.length}`, text: `全部细分 · ${itemizedEntries.value.length} 项`, tone: 'normal' }
    }
    return { key: `done-${itemizedPct.value}-${itemizedEntries.value.length}`, text: `已细分 ${itemizedPct.value}% · ${itemizedEntries.value.length} 项`, tone: 'normal' }
  }
  return { key: `done-std-${allEntries.value.length}`, text: `已入账 · ${allEntries.value.length} 笔`, tone: 'normal' }
})

// 构造分段进度条数据：汇总批次按金额比例分段，单笔记账按工具步骤均分。
const segmentBars = computed(() => {
  const c = props.card
  if (!receipt.value || (c.running && allEntries.value.length === 0)) {
    return { singleSweep: true, bars: [] as { key: string; weight: number; filled: boolean; sweep: boolean; error: boolean }[] }
  }
  if (isSummaryBatch.value) {
    const total = itemizedSumCents.value + remainderCents.value
    if (total <= 0) {
      return { singleSweep: true, bars: [] }
    }
    const bars: { key: string; weight: number; filled: boolean; sweep: boolean; error: boolean }[] = []
    for (const e of itemizedEntries.value) {
      bars.push({
        key: `seg-${e.id}`,
        weight: Math.max(e.amount_cents, Math.round(total * 0.04)),
        filled: !reverted.value,
        sweep: false,
        error: false,
      })
    }
    if (remainderCents.value > 0) {
      bars.push({
        key: 'seg-rem',
        weight: Math.max(remainderCents.value, Math.round(total * 0.05)),
        filled: false,
        sweep: c.running,
        error: false,
      })
    }
    return { singleSweep: false, bars }
  }
  const bars = c.steps.map((s) => ({
    key: `step-${s.id}`,
    weight: 1,
    filled: s.status === 'done' && !reverted.value,
    sweep: s.status === 'running',
    error: s.status === 'error',
  }))
  if (!bars.length) {
    return {
      singleSweep: false,
      bars: allEntries.value.map((e) => ({
        key: `e-${e.id}`,
        weight: 1,
        filled: !reverted.value,
        sweep: false,
        error: false,
      })),
    }
  }
  return { singleSweep: false, bars }
})

// 时间线列表行：明确明细在前，进行中/失败步骤占位居中，其余未细分余项稳妥落在末尾。
const timelineRows = computed<TimelineRow[]>(() => {
  const rows: TimelineRow[] = []
  for (const e of itemizedEntries.value) {
    rows.push({
      key: `entry-${e.id}`,
      kind: 'done',
      category: e.category,
      title: e.title,
      direction: e.direction,
      amountCents: e.amount_cents,
      isRemainder: false,
    })
  }
  for (const s of props.card.steps) {
    if (s.status === 'running') {
      const label = s.input?.replace(/^#G\d+\s*/, '').trim() || s.label || '正在处理账目'
      rows.push({
        key: `run-${s.id}`,
        kind: 'running',
        category: s.name === 'ledger_split_summary' ? '细分中' : '记账中',
        title: label,
        direction: 'expense',
        amountCents: null,
        isRemainder: false,
      })
    } else if (s.status === 'error') {
      rows.push({
        key: `err-${s.id}`,
        kind: 'error',
        category: '未成功',
        title: s.summary || s.input || s.label || '调用失败',
        direction: 'expense',
        amountCents: null,
        isRemainder: false,
      })
    }
  }
  for (const rem of remainderEntries.value) {
    rows.push({
      key: `rem-${rem.id}`,
      kind: 'pending',
      category: rem.category || '未细分',
      title: rem.title || '其余未细分',
      direction: rem.direction,
      amountCents: rem.amount_cents,
      isRemainder: true,
    })
  }
  return rows
})

// 初始折叠规则：实时进行中一定展开；历史消息默认展开，条目超过 8 项时默认折叠节省对话视口空间。
const open = ref(props.card.running || timelineRows.value.length <= 8)
watch(
  () => props.card.running,
  (isRunning) => {
    if (isRunning) open.value = true
  },
)

// ResizeObserver 测量内部列表与底栏真实高度，实现与 ai-plan 一致的内容流式平滑增长与折叠动画。
const innerEl = ref<HTMLElement | null>(null)
const measuredHeight = ref<number | null>(null)
let ro: ResizeObserver | undefined

onMounted(() => {
  if (typeof ResizeObserver === 'undefined' || !innerEl.value) return
  const update = () => {
    if (innerEl.value) measuredHeight.value = innerEl.value.offsetHeight
  }
  update()
  ro = new ResizeObserver(update)
  ro.observe(innerEl.value)
})

onBeforeUnmount(() => {
  ro?.disconnect()
})

const collapseStyle = computed(() => {
  if (!open.value) {
    return { height: '0px', opacity: 0 }
  }
  if (measuredHeight.value === null) {
    return { height: 'auto', opacity: 1 }
  }
  return { height: `${measuredHeight.value}px`, opacity: 1 }
})

function toggleOpen() {
  if (props.card.running) return
  open.value = !open.value
}

function yuan(cents: number): string {
  return `¥${(cents / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`
}

const footerLive = computed(() => {
  const c = props.card
  const r = receipt.value
  if (reverted.value) {
    return { key: 'reverted', label: '已撤销这笔入账', amount: yuan(batchTotalCents.value), sub: '', shimmer: false, error: false }
  }
  if (c.running) {
    const active = c.steps.find((s) => s.status === 'running')
    const txt = active?.input?.replace(/^#G\d+\s*/, '').trim() || active?.label || '正在整理并写入明细'
    return { key: `live-${active?.id ?? 'run'}`, label: txt, amount: '', sub: '', shimmer: true, error: false }
  }
  if (c.errorCount > 0 && !r) {
    return { key: 'err', label: '记账未写入，请检查输入信息', amount: '', sub: '', shimmer: false, error: true }
  }
  if (isSummaryBatch.value && r) {
    const parts: string[] = []
    if (remainderCents.value > 0) parts.push(`余未细分 ${yuan(remainderCents.value)}`)
    else parts.push('已全部细分')
    if (r.existing_deducted_cents > 0) parts.push(`已扣减同期 ${yuan(r.existing_deducted_cents)}`)
    return {
      key: `sum-${batchTotalCents.value}-${remainderCents.value}`,
      label: '批次总计',
      amount: yuan(batchTotalCents.value),
      sub: parts.join(' · '),
      shimmer: false,
      error: false,
    }
  }
  const added = r ? (r.total_added_cents || r.effective_total_cents) : 0
  return {
    key: `std-${added}-${allEntries.value.length}`,
    label: '本次入账',
    amount: yuan(added),
    sub: '',
    shimmer: false,
    error: false,
  }
})

async function undoReceipt() {
  const r = receipt.value
  if (!r || !props.card.hasCreate || busy.value || reverted.value || props.card.running) return
  busy.value = true
  try {
    if (r.group_id) {
      await api.ledgerDeleteGroup(r.group_id)
    } else {
      for (const e of r.entries) {
        await api.ledgerDeleteEntry(e.id)
      }
    }
    reverted.value = true
    toast.success('已撤销这笔入账')
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : '撤销失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="plan-tray" :class="{ 'is-reverted': reverted, 'is-running': card.running }" aria-label="实时记账卡片">
    <div class="plan-card">
      <button
        type="button"
        class="plan-head"
        :aria-expanded="open"
        :disabled="card.running"
        @click="toggleOpen"
      >
        <span class="plan-head__left">
          <span class="plan-eyebrow">
            <svg class="plan-eyebrow__icon" width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
              <circle cx="2.5" cy="2.5" r="1.5" fill="currentColor" />
              <circle cx="9.5" cy="9.5" r="1.5" stroke="currentColor" stroke-width="1.2" />
              <path d="M4 2.5h3.5a2 2 0 0 1 0 4h-3a2 2 0 0 0 0 4H8" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-dasharray="1.6 1.4" />
            </svg>
            <span>{{ card.running ? '实时记账' : reverted ? '已撤销' : '记账回执' }}</span>
            <span v-if="dateText" class="plan-date">{{ dateText }}</span>
          </span>
          <span class="plan-title">{{ cardTitle }}</span>
        </span>

        <span class="plan-head__right">
          <Transition name="blur-swap" mode="out-in">
            <span
              :key="statusInfo.key"
              class="plan-status"
              :class="[`is-${statusInfo.tone}`, { 'plan-shimmer': statusInfo.tone === 'shimmer' }]"
            >
              {{ statusInfo.text }}
            </span>
          </Transition>
          <svg
            v-if="!card.running && timelineRows.length > 0"
            class="plan-chevron"
            :class="{ 'is-open': open }"
            width="14"
            height="14"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="m9 6 6 6-6 6" />
          </svg>
        </span>
      </button>

      <!-- 分段进度轨道：运行态流光扫描，完成态平滑 clip-path 着色 -->
      <div class="plan-rail" :class="{ 'is-folded': !open }" aria-hidden="true">
        <span v-if="segmentBars.singleSweep" class="plan-rail__track plan-rail__track--single">
          <span class="plan-sweep" />
        </span>
        <template v-else>
          <span
            v-for="seg in segmentBars.bars"
            :key="seg.key"
            class="plan-rail__track"
            :style="{ flexGrow: seg.weight, flexBasis: '0px', minWidth: '6px' }"
          >
            <span
              class="plan-rail__fill"
              :class="{ 'is-filled': seg.filled || seg.error, 'is-error': seg.error }"
            />
            <span v-if="seg.sweep" class="plan-sweep" />
          </span>
        </template>
      </div>

      <!-- ResizeObserver 测量高度容器：明细逐步增长与折叠收起均保持弹簧感连续性 -->
      <div class="plan-collapse" :style="collapseStyle" :inert="!open">
        <div ref="innerEl">
          <ol v-if="timelineRows.length" class="plan-list">
            <li
              v-for="(row, idx) in timelineRows"
              :key="row.key"
              class="plan-row"
              :class="[`is-${row.kind}`, { 'is-rem': row.isRemainder }]"
            >
              <template v-if="idx < timelineRows.length - 1">
                <span class="plan-line-bg" aria-hidden="true" />
                <span
                  class="plan-line-fill"
                  :class="{ 'is-filled': row.kind === 'done' && timelineRows[idx + 1]?.kind === 'done' }"
                  aria-hidden="true"
                />
              </template>

              <span class="plan-node" aria-hidden="true">
                <span class="plan-node__ring" :class="`is-${row.kind}`">
                  <template v-if="row.kind === 'done'">
                    <svg class="plan-check" width="11" height="11" viewBox="0 0 12 12" fill="none">
                      <path d="M2.5 6.2 5 8.6l4.5-5" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
                    </svg>
                  </template>
                  <template v-else-if="row.kind === 'error'">
                    <svg width="10" height="10" viewBox="0 0 12 12" fill="none">
                      <path d="M3 3l6 6M9 3l-6 6" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
                    </svg>
                  </template>
                  <template v-else-if="row.kind === 'running'">
                    <span class="plan-node__num">{{ idx + 1 }}</span>
                    <svg class="plan-arc" width="22" height="22" viewBox="0 0 24 24" fill="none">
                      <path d="M12 1A11 11 0 0 1 23 12" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
                    </svg>
                  </template>
                  <template v-else>
                    <span class="plan-node__dot" />
                  </template>
                </span>
              </span>

              <div class="plan-row__body">
                <div class="plan-row__left">
                  <span class="plan-cat" :class="{ 'is-rem': row.isRemainder }">{{ row.category }}</span>
                  <span class="plan-row__title" :class="{ 'plan-shimmer': row.kind === 'running' }">{{ row.title }}</span>
                </div>
                <span v-if="row.amountCents !== null" class="plan-row__amt" :class="{ 'is-income': row.direction === 'income', 'is-refund': row.direction === 'refund' }">
                  <template v-if="row.direction === 'income'">+</template><template v-else-if="row.direction === 'refund'">抵 </template>{{ yuan(row.amountCents) }}
                </span>
              </div>
            </li>
          </ol>

          <div class="plan-live">
            <div class="plan-live__left">
              <Transition name="blur-swap" mode="out-in">
                <div :key="footerLive.key" class="plan-live__summary">
                  <span v-if="footerLive.shimmer" class="plan-shimmer plan-live__label">{{ footerLive.label }}</span>
                  <template v-else>
                    <span class="plan-live__main">
                      <span class="plan-live__label" :class="{ 'is-error': footerLive.error }">{{ footerLive.label }}</span>
                      <strong v-if="footerLive.amount" class="plan-live__amt" :class="{ 'is-strike': reverted }">{{ footerLive.amount }}</strong>
                    </span>
                    <span v-if="footerLive.sub" class="plan-live__sub">{{ footerLive.sub }}</span>
                  </template>
                </div>
              </Transition>
            </div>

            <div class="plan-live__actions">
              <RouterLink to="/ledger" class="btn btn-sm btn-ghost">查看账本</RouterLink>
              <button
                v-if="card.hasCreate && !reverted && !card.running && receipt"
                type="button"
                class="btn btn-sm"
                :disabled="busy"
                @click="undoReceipt"
              >
                {{ busy ? '撤销中' : '撤销入账' }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.plan-tray {
  max-width: min(480px, 100%);
  margin: 8px 0 6px;
  padding: 4px;
  border-radius: 22px;
  background: var(--ku-tray, rgba(24, 24, 27, 0.035));
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.035);
}
.plan-tray.is-reverted {
  opacity: 0.72;
}

.plan-card {
  border-radius: 18px;
  background: #ffffff;
  border: 1px solid rgba(0, 0, 0, 0.06);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04), 0 12px 28px -16px rgba(0, 0, 0, 0.16);
  overflow: hidden;
}

.plan-head {
  width: 100%;
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  padding: 13px 15px 10px;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
  color: inherit;
  font: inherit;
}
.plan-head:disabled {
  cursor: default;
}
.plan-head:focus-visible {
  outline: 2px solid color-mix(in srgb, var(--color-accent, #556b2f) 45%, transparent);
  outline-offset: -2px;
  border-radius: 18px;
}

.plan-head__left {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.plan-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  color: var(--color-muted);
  min-width: 0;
  flex-wrap: wrap;
}
.plan-eyebrow__icon {
  color: var(--color-accent, #556b2f);
  flex-shrink: 0;
}
.plan-date {
  font-variant-numeric: tabular-nums;
  opacity: 0.85;
}

.plan-title {
  display: block;
  font-size: 14px;
  font-weight: 600;
  color: var(--color-ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.plan-head__right {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 20px;
}

.plan-status {
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--color-muted);
  white-space: nowrap;
}
.plan-status.is-error {
  color: #dc2626;
}

.plan-chevron {
  color: var(--color-muted);
  transition: transform 220ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1));
  flex-shrink: 0;
}
.plan-chevron.is-open {
  transform: rotate(90deg);
}

/* 分段轨道 */
.plan-rail {
  display: flex;
  gap: 4px;
  padding: 0 15px 6px;
  transition: padding-bottom 260ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1));
}
.plan-rail.is-folded {
  padding-bottom: 14px;
}

.plan-rail__track {
  position: relative;
  display: block;
  height: 4px;
  border-radius: 999px;
  background: rgba(0, 0, 0, 0.06);
  overflow: hidden;
}
.plan-rail__track--single {
  width: 100%;
}

.plan-rail__fill {
  position: absolute;
  inset: 0;
  border-radius: 999px;
  background: linear-gradient(90deg, var(--color-accent, #556b2f), #789249);
  clip-path: inset(0 100% 0 0);
  transition: clip-path 480ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1));
}
.plan-rail__fill.is-filled {
  clip-path: inset(0 0 0 0);
}
.plan-rail__fill.is-error {
  background: #ef4444;
}

.plan-sweep {
  position: absolute;
  inset: 0;
  width: 55%;
  background: linear-gradient(90deg, transparent, var(--color-accent, #556b2f), transparent);
  opacity: 0.72;
  animation: plan-sweep 1.2s cubic-bezier(0.65, 0, 0.35, 1) infinite;
}

/* Collapse 平滑容器 */
.plan-collapse {
  overflow: hidden;
  transition:
    height 350ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1)),
    opacity 220ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1));
}

/* 时间线列表 */
.plan-list {
  list-style: none;
  margin: 0;
  padding: 8px 15px 8px;
}

.plan-row {
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-height: 36px;
  animation: row-enter 240ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1)) both;
}

.plan-line-bg,
.plan-line-fill {
  position: absolute;
  left: 10.5px;
  top: 26px;
  bottom: -6px;
  width: 1px;
}
.plan-line-bg {
  background: repeating-linear-gradient(to bottom, rgba(0, 0, 0, 0.14) 0 3px, transparent 3px 6px);
}
.plan-line-fill {
  background: linear-gradient(to bottom, var(--color-accent, #556b2f), #789249);
  transform-origin: top;
  transform: scaleY(0);
  transition: transform 420ms cubic-bezier(0.77, 0, 0.175, 1);
}
.plan-line-fill.is-filled {
  transform: scaleY(1);
}

.plan-node {
  position: relative;
  z-index: 1;
  width: 22px;
  height: 22px;
  margin-top: 6px;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
.plan-node__ring {
  position: relative;
  width: 22px;
  height: 22px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 10.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  transition: background-color 260ms ease, box-shadow 260ms ease, border-color 260ms ease;
}
.plan-node__ring.is-done {
  background: linear-gradient(180deg, #6b843e, var(--color-accent, #556b2f));
  color: #ffffff;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.25), 0 1px 3px rgba(85, 107, 47, 0.3);
}
.plan-node__ring.is-error {
  background: #ef4444;
  color: #ffffff;
}
.plan-node__ring.is-running {
  background: #ffffff;
  color: var(--color-accent, #556b2f);
  box-shadow: 0 0 0 3px rgba(85, 107, 47, 0.12);
}
.plan-node__ring.is-pending {
  background: #ffffff;
  border: 1px dashed rgba(0, 0, 0, 0.22);
}
.plan-node__dot {
  width: 5px;
  height: 5px;
  border-radius: 999px;
  background: rgba(0, 0, 0, 0.28);
}

.plan-check path {
  stroke-dasharray: 20;
  stroke-dashoffset: 0;
  animation: draw-check 320ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1)) both;
}

.plan-arc {
  position: absolute;
  inset: 0;
  color: var(--color-accent, #556b2f);
  animation: arc-spin 0.9s linear infinite;
}

.plan-row__body {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 0 8px;
}

.plan-row__left {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex: 1;
}

.plan-cat {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 6px;
  background: var(--ku-tray, rgba(24, 24, 27, 0.045));
  color: var(--color-text-secondary);
  flex-shrink: 0;
  white-space: nowrap;
}
.plan-cat.is-rem {
  background: transparent;
  border: 1px dashed rgba(0, 0, 0, 0.2);
  color: var(--color-muted);
}

.plan-row__title {
  font-size: 13px;
  color: var(--color-ink);
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.plan-row.is-rem .plan-row__title {
  color: var(--color-muted);
}

.plan-row__amt {
  font-size: 13px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  flex-shrink: 0;
  color: var(--color-ink);
}
.plan-row.is-rem .plan-row__amt {
  color: var(--color-muted);
  font-weight: 500;
}
.plan-row__amt.is-income {
  color: var(--color-accent, #556b2f);
}
.plan-row__amt.is-refund {
  color: var(--color-muted);
}

/* 底部实时状态栏 */
.plan-live {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 9px 15px 10px;
  border-top: 1px solid rgba(0, 0, 0, 0.06);
  background: rgba(24, 24, 27, 0.015);
}

.plan-live__left {
  min-width: 0;
  flex: 1 1 110px;
}
.plan-live__summary {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.plan-live__main {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  flex-wrap: wrap;
}
.plan-live__label {
  font-size: 12px;
  color: var(--color-muted);
  white-space: nowrap;
}
.plan-live__label.is-error {
  color: #dc2626;
}
.plan-live__amt {
  font-size: 15px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  color: var(--color-ink);
}
.plan-live__amt.is-strike {
  text-decoration: line-through;
}
.plan-live__sub {
  font-size: 11px;
  color: var(--color-muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.plan-live__actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  margin-left: auto;
}

/* Shimmer 渐变文字 */
.plan-shimmer {
  background-image: linear-gradient(90deg, var(--color-muted) 35%, var(--color-accent, #556b2f) 50%, var(--color-muted) 65%);
  background-size: 250% 100%;
  background-position: 100% 0;
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
  animation: shimmer-sweep 1.8s linear infinite;
}

/* Blur + 位移切换 */
.blur-swap-enter-active,
.blur-swap-leave-active {
  transition: opacity 180ms ease, transform 200ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1)), filter 180ms ease;
}
.blur-swap-enter-from {
  opacity: 0;
  transform: translateY(4px);
  filter: blur(2px);
}
.blur-swap-leave-to {
  opacity: 0;
  transform: translateY(-4px);
  filter: blur(2px);
}

@keyframes plan-sweep {
  from {
    transform: translateX(-100%);
  }
  to {
    transform: translateX(220%);
  }
}

@keyframes arc-spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes shimmer-sweep {
  from {
    background-position: 100% 0;
  }
  to {
    background-position: 0% 0;
  }
}

@keyframes draw-check {
  from {
    stroke-dashoffset: 20;
  }
  to {
    stroke-dashoffset: 0;
  }
}

@keyframes row-enter {
  from {
    opacity: 0;
    transform: translateY(4px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .plan-collapse,
  .plan-rail,
  .plan-rail__fill,
  .plan-chevron,
  .plan-line-fill,
  .blur-swap-enter-active,
  .blur-swap-leave-active {
    transition: none;
  }
  .plan-sweep,
  .plan-arc,
  .plan-shimmer,
  .plan-row,
  .plan-check path {
    animation: none;
  }
  .plan-shimmer {
    color: var(--color-ink);
    background-image: none;
  }
}
</style>
