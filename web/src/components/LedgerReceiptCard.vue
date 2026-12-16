<script setup lang="ts">
// 聊天消息内的热敏小票记账回执卡片（借鉴 kokonutui/receipt-printer 锯齿边缘与等宽票据排版）。
import { ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api, ApiError, type LedgerReceipt } from '../api'
import { toast } from '../toast'

const props = defineProps<{ receipt: LedgerReceipt }>()
const reverted = ref(false)
const busy = ref(false)

function yuan(cents: number): string {
  return `¥${(cents / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`
}

async function undoReceipt() {
  if (busy.value || reverted.value) return
  busy.value = true
  try {
    if (props.receipt.group_id) {
      await api.ledgerDeleteGroup(props.receipt.group_id)
    } else {
      for (const e of props.receipt.entries) {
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
  <div class="rcpt ku-tray" :class="{ 'is-reverted': reverted }">
    <div class="rcpt__head ku-tray__head">
      <span class="rcpt__badge">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="3" y="5.5" width="18" height="13" rx="2.5" />
          <path d="M15.5 12a1.25 1.25 0 1 0 2.5 0 1.25 1.25 0 1 0-2.5 0M3 9.5h18" />
        </svg>
        <span>记账回执 · {{ receipt.title }}</span>
      </span>
      <span class="rcpt__date">{{ receipt.start_date === receipt.end_date ? receipt.start_date : `${receipt.start_date} ~ ${receipt.end_date}` }}</span>
    </div>

    <div class="rcpt__paper ku-tray__card">
      <div class="rcpt__rows">
        <div v-for="it in receipt.entries" :key="it.id" class="rcpt__row" :class="{ 'is-summary': it.record_kind === 'summary' }">
          <span class="rcpt__left">
            <i class="rcpt__cat">{{ it.category }}</i>
            <span class="rcpt__title">{{ it.title }}</span>
          </span>
          <span class="rcpt__amt">
            <template v-if="it.direction === 'income'">+</template><template v-else-if="it.direction === 'refund'">抵 </template>{{ yuan(it.amount_cents) }}
          </span>
        </div>
      </div>

      <div class="rcpt__divider" aria-hidden="true" />

      <div v-if="receipt.existing_deducted_cents > 0" class="rcpt__sub">
        <span>已扣减同期已记</span>
        <span>-{{ yuan(receipt.existing_deducted_cents) }}</span>
      </div>
      <div class="rcpt__total">
        <span>{{ reverted ? '已撤销这笔入账' : '本次入账合计' }}</span>
        <strong>{{ yuan(receipt.total_added_cents) }}</strong>
      </div>

      <div class="rcpt__actions">
        <RouterLink to="/ledger" class="btn btn-sm btn-ghost">查看账本</RouterLink>
        <button v-if="!reverted" type="button" class="btn btn-sm" :disabled="busy" @click="undoReceipt">
          {{ busy ? '撤销中' : '撤销入账' }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.rcpt { max-width: min(460px, 100%); margin: 8px 0 6px; }
.rcpt.is-reverted { opacity: .66; }
.rcpt__head { justify-content: space-between; }
.rcpt__badge { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; color: var(--color-ink); }
.rcpt__date { font-size: 11.5px; color: var(--color-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }

.rcpt__paper {
  position: relative; padding: 14px 16px 18px;
  background: #ffffff;
  border-radius: 14px 14px 4px 4px;
  mask-image:
    conic-gradient(from -45deg at 50% 100%, #0000, #000 1deg 89deg, #0000 90deg),
    linear-gradient(#000 0 0);
  mask-position: 50% 100%, 0 0;
  mask-size: 10px 5px, 100% calc(100% - 5px);
  mask-repeat: repeat-x, no-repeat;
}
.rcpt__rows { display: grid; gap: 6px; font-size: 13px; }
.rcpt__row { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.rcpt__row.is-summary { color: var(--color-muted); font-style: italic; }
.rcpt__left { display: inline-flex; align-items: center; gap: 6px; min-width: 0; }
.rcpt__cat {
  font-style: normal; font-size: 11px; padding: 1px 6px; border-radius: 6px;
  background: var(--ku-tray); color: var(--color-text-secondary); flex-shrink: 0; white-space: nowrap;
}
.rcpt__title { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.rcpt__amt { font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap; }

.rcpt__divider { border-top: 1px dashed rgba(0, 0, 0, .14); margin: 10px 0; }
.rcpt__sub { display: flex; justify-content: space-between; font-size: 12px; color: var(--color-muted); margin-bottom: 4px; font-variant-numeric: tabular-nums; }
.rcpt__total { display: flex; align-items: center; justify-content: space-between; font-size: 13.5px; color: var(--color-ink); }
.rcpt__total strong { font-size: 16px; font-weight: 700; font-variant-numeric: tabular-nums; }
.rcpt.is-reverted .rcpt__total strong { text-decoration: line-through; }

.rcpt__actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 12px; }
</style>
