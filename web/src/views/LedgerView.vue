<script setup lang="ts">
// 智能记账与财务分析页面：支持汇总拆解（其中）、额外追加、当日对账、跨多天按天均摊/记录日双口径、
// 拖拽趋势分析、液态预算水位仪、分类环形图联动、消费日历热力图、批次余项拆分与可撤销删除。
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import Icon from '../Icon.vue'
import LedgerAmountPad from '../components/LedgerAmountPad.vue'
import LedgerBudgetGauge from '../components/LedgerBudgetGauge.vue'
import LedgerMetricCard from '../components/LedgerMetricCard.vue'
import Modal from '../components/Modal.vue'
import RollingNumber from '../components/RollingNumber.vue'
import StackedEmptyState from '../components/StackedEmptyState.vue'
import TopBlur from '../components/TopBlur.vue'
import {
  api,
  ApiError,
  type LedgerBatchInput,
  type LedgerDeleteSnapshot,
  type LedgerDirection,
  type LedgerEntry,
  type LedgerGroup,
  type LedgerOverview,
} from '../api'
import { toast } from '../toast'

const router = useRouter()

type PresetRange = 'month' | 'last_month' | '7d' | '30d' | 'year' | 'custom'

function toYMD(d: Date): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

function rangeForPreset(preset: PresetRange): { start: string; end: string } {
  const now = new Date()
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  switch (preset) {
    case 'last_month': {
      const s = new Date(now.getFullYear(), now.getMonth() - 1, 1)
      const e = new Date(now.getFullYear(), now.getMonth(), 0)
      return { start: toYMD(s), end: toYMD(e) }
    }
    case '7d': {
      const s = new Date(today)
      s.setDate(s.getDate() - 6)
      return { start: toYMD(s), end: toYMD(today) }
    }
    case '30d': {
      const s = new Date(today)
      s.setDate(s.getDate() - 29)
      return { start: toYMD(s), end: toYMD(today) }
    }
    case 'year': {
      return { start: `${now.getFullYear()}-01-01`, end: `${now.getFullYear()}-12-31` }
    }
    case 'month':
    default: {
      const s = new Date(now.getFullYear(), now.getMonth(), 1)
      const e = new Date(now.getFullYear(), now.getMonth() + 1, 0)
      return { start: toYMD(s), end: toYMD(e) }
    }
  }
}

const preset = ref<PresetRange>('month')
const initRange = rangeForPreset('month')
const startDate = ref(initRange.start)
const endDate = ref(initRange.end)
const mode = ref<'prorated' | 'recorded'>('prorated')
const excludeLarge = ref(false)
const trendMetric = ref<'expense' | 'income' | 'balance'>('expense')

const loading = ref(true)
const loadError = ref('')
const overview = shallowRef<LedgerOverview | null>(null)

// 纯前端瞬时筛选状态（零接口往返）
const query = ref('')
const dirFilter = ref<'all' | LedgerDirection>('all')
const kindFilter = ref<'all' | 'item' | 'summary'>('all')
const selectedCategory = ref<string | null>(null)
const selectedDate = ref<string | null>(null)

async function loadOverview() {
  loading.value = true
  loadError.value = ''
  try {
    overview.value = await api.ledgerOverview({
      start_date: startDate.value,
      end_date: endDate.value,
      exclude_large: excludeLarge.value,
      mode: mode.value,
    })
  } catch (e) {
    loadError.value = e instanceof ApiError ? e.message : '读取账本失败'
  } finally {
    loading.value = false
  }
}

function pickPreset(p: PresetRange) {
  preset.value = p
  if (p === 'custom') return
  const r = rangeForPreset(p)
  startDate.value = r.start
  endDate.value = r.end
  selectedDate.value = null
  void loadOverview()
}

watch([mode, excludeLarge], () => {
  void loadOverview()
})
onMounted(() => {
  void loadOverview()
})

function fmtYuan(cents: number, signed = false): string {
  const abs = Math.abs(cents) / 100
  const text = abs.toLocaleString('zh-CN', { minimumFractionDigits: abs % 1 === 0 ? 0 : 2, maximumFractionDigits: 2 })
  if (cents < 0) return `-¥${text}`
  if (signed && cents > 0) return `+¥${text}`
  return `¥${text}`
}

const summary = computed(() => overview.value?.summary)
const budget = computed(() => overview.value?.budget)
const categories = computed(() => overview.value?.categories ?? [])
const availCats = computed(() => overview.value?.available_categories ?? [])

const expenseCategories = computed(() => availCats.value.filter((c) => c.direction === 'expense'))
const incomeCategories = computed(() => availCats.value.filter((c) => c.direction === 'income'))

// SVG 环形图切片计算
const donutSlices = computed(() => {
  const list = categories.value
  const total = list.reduce((s, c) => s + c.cents, 0)
  if (!total) return []
  const r = 46
  const circ = 2 * Math.PI * r
  let offset = 0
  return list.map((c) => {
    const frac = c.cents / total
    const len = Math.max(2, frac * circ)
    const slice = { ...c, dashArray: `${len} ${Math.max(0, circ - len)}`, dashOffset: -offset }
    offset += frac * circ
    return slice
  })
})

// 当月消费日历热力图（基于 endDate 所在月份，映射 daily 每日净支出）
const calendarMonthLabel = computed(() => (endDate.value || toYMD(new Date())).slice(0, 7))
const calendarCells = computed(() => {
  const ym = calendarMonthLabel.value
  const [yStr, mStr] = ym.split('-')
  const year = Number(yStr) || new Date().getFullYear()
  const month = (Number(mStr) || 1) - 1
  const first = new Date(year, month, 1)
  const daysInMonth = new Date(year, month + 1, 0).getDate()
  // 周一为一周第一天
  const leadEmpty = (first.getDay() + 6) % 7
  const dayMap = new Map<string, { cents: number; hasSummary: boolean }>()
  let maxCents = 0
  for (const d of overview.value?.daily ?? []) {
    if (d.expense_cents > maxCents) maxCents = d.expense_cents
    dayMap.set(d.date, { cents: d.expense_cents, hasSummary: d.has_summary && d.prorated_expense_cents > 0 })
  }
  const cells: { key: string; date: string; dayNum: number; level: number; cents: number; hasSummary: boolean }[] = []
  for (let i = 0; i < leadEmpty; i++) {
    cells.push({ key: `pad-${i}`, date: '', dayNum: 0, level: 0, cents: 0, hasSummary: false })
  }
  for (let day = 1; day <= daysInMonth; day++) {
    const dateStr = `${ym}-${String(day).padStart(2, '0')}`
    const info = dayMap.get(dateStr)
    const cents = info?.cents ?? 0
    let level = 0
    if (cents > 0 && maxCents > 0) {
      const ratio = cents / maxCents
      if (ratio >= 0.75) level = 4
      else if (ratio >= 0.45) level = 3
      else if (ratio >= 0.2) level = 2
      else level = 1
    }
    cells.push({ key: dateStr, date: dateStr, dayNum: day, level, cents, hasSummary: !!info?.hasSummary })
  }
  return cells
})

// 流水过滤与汇总批次聚合
const filteredEntries = computed(() => {
  const list = overview.value?.entries ?? []
  const q = query.value.trim().toLowerCase()
  return list.filter((e) => {
    if (dirFilter.value !== 'all' && e.direction !== dirFilter.value) return false
    if (kindFilter.value !== 'all' && e.record_kind !== kindFilter.value) return false
    if (selectedCategory.value && e.category !== selectedCategory.value) return false
    if (selectedDate.value && (selectedDate.value < e.start_date || selectedDate.value > e.end_date)) return false
    if (q) {
      const hay = `${e.title} ${e.category} ${e.note} ${e.account}`.toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })
})

type TimelineBlock =
  | { kind: 'group'; sortKey: string; id: number; group: LedgerGroup; entries: LedgerEntry[]; remainder?: LedgerEntry }
  | { kind: 'entry'; sortKey: string; id: number; entry: LedgerEntry }

const timelineBlocks = computed<TimelineBlock[]>(() => {
  const groupMap = new Map<number, LedgerGroup>()
  for (const g of overview.value?.groups ?? []) groupMap.set(g.id, g)

  const grouped = new Map<number, LedgerEntry[]>()
  const standalones: LedgerEntry[] = []

  for (const e of filteredEntries.value) {
    if (e.group_id && groupMap.has(e.group_id)) {
      const arr = grouped.get(e.group_id) ?? []
      arr.push(e)
      grouped.set(e.group_id, arr)
    } else {
      standalones.push(e)
    }
  }

  const blocks: TimelineBlock[] = []
  for (const [gid, entries] of grouped.entries()) {
    const g = groupMap.get(gid)!
    const sorted = [...entries].sort((a, b) => {
      if (a.record_kind !== b.record_kind) return a.record_kind === 'summary' ? 1 : -1
      return a.id - b.id
    })
    const remainder = sorted.find((x) => x.record_kind === 'summary')
    blocks.push({
      kind: 'group',
      sortKey: `${g.end_date}-${String(g.id).padStart(10, '0')}`,
      id: gid,
      group: g,
      entries: sorted,
      remainder,
    })
  }
  for (const e of standalones) {
    blocks.push({
      kind: 'entry',
      sortKey: `${e.end_date}-${String(e.id).padStart(10, '0')}`,
      id: e.id,
      entry: e,
    })
  }
  blocks.sort((a, b) => (a.sortKey < b.sortKey ? 1 : a.sortKey > b.sortKey ? -1 : 0))
  return blocks
})

const hasActiveFilter = computed(
  () => !!query.value.trim() || dirFilter.value !== 'all' || kindFilter.value !== 'all' || !!selectedCategory.value || !!selectedDate.value,
)

function clearFilters() {
  query.value = ''
  dirFilter.value = 'all'
  kindFilter.value = 'all'
  selectedCategory.value = null
  selectedDate.value = null
}

// 4.5s 可撤销删除支持
const pendingUndo = ref<{ label: string; snapshot: LedgerDeleteSnapshot } | null>(null)
let undoTimer: ReturnType<typeof setTimeout> | undefined

function showUndo(label: string, snapshot: LedgerDeleteSnapshot) {
  clearTimeout(undoTimer)
  pendingUndo.value = { label, snapshot }
  undoTimer = setTimeout(() => {
    pendingUndo.value = null
  }, 4500)
}

async function restorePendingUndo() {
  const cur = pendingUndo.value
  if (!cur) return
  clearTimeout(undoTimer)
  pendingUndo.value = null
  try {
    await api.ledgerRestore(cur.snapshot)
    toast.success('已撤销删除并恢复账目')
    await loadOverview()
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '恢复失败')
  }
}

async function deleteSingleEntry(e: LedgerEntry) {
  try {
    const snap = await api.ledgerDeleteEntry(e.id)
    await loadOverview()
    showUndo(`已删除「${e.title}」（${fmtYuan(e.amount_cents)}）`, snap)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : '删除失败')
  }
}

async function deleteWholeGroup(g: LedgerGroup) {
  try {
    const snap = await api.ledgerDeleteGroup(g.id)
    await loadOverview()
    showUndo(`已删除汇总「${g.title}」（${fmtYuan(g.reported_total_cents)}）`, snap)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : '删除失败')
  }
}

onBeforeUnmount(() => clearTimeout(undoTimer))

// ===== 记一笔 / 汇总拆解弹窗 =====
const createOpen = ref(false)
const createMode = ref<'single' | 'summary'>('single')
const createBusy = ref(false)
const formAmountCents = ref(0)
const formDirection = ref<LedgerDirection>('expense')
const formCategory = ref('餐饮')
const formTitle = ref('')
const formStart = ref(toYMD(new Date()))
const formEnd = ref(toYMD(new Date()))
const formAccount = ref('')
const formNote = ref('')
const formIsLarge = ref(false)
const formExclude = ref(false)
const formReconcile = ref(false)

interface DraftSubItem {
  key: number
  amount: string
  category: string
  title: string
}
let draftSeq = 1
const breakdownDrafts = ref<DraftSubItem[]>([])
const extraDrafts = ref<DraftSubItem[]>([])

// 快速添加自定义分类
const newCatOpen = ref(false)
const newCatName = ref('')
const newCatBusy = ref(false)

async function addCustomCategory() {
  const name = newCatName.value.trim()
  if (!name || newCatBusy.value) return
  newCatBusy.value = true
  try {
    const dir = formDirection.value === 'income' ? 'income' : 'expense'
    const created = await api.ledgerCreateCategory({ direction: dir, name })
    formCategory.value = created.name
    newCatName.value = ''
    newCatOpen.value = false
    await loadOverview()
    toast.success(`已添加分类「${created.name}」`)
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '添加分类失败')
  } finally {
    newCatBusy.value = false
  }
}

function openCreate(initialMode: 'single' | 'summary' = 'single') {
  const today = toYMD(new Date())
  createMode.value = initialMode
  formAmountCents.value = 0
  formDirection.value = 'expense'
  formCategory.value = '餐饮'
  formTitle.value = ''
  formStart.value = today
  formEnd.value = today
  formAccount.value = ''
  formNote.value = ''
  formIsLarge.value = false
  formExclude.value = false
  formReconcile.value = false
  breakdownDrafts.value = initialMode === 'summary' ? [{ key: draftSeq++, amount: '', category: '餐饮', title: '' }] : []
  extraDrafts.value = []
  newCatOpen.value = false
  createOpen.value = true
}

function setSummaryDaysPreset(days: number) {
  const end = new Date()
  const start = new Date(end.getFullYear(), end.getMonth(), end.getDate() - (days - 1))
  formStart.value = toYMD(start)
  formEnd.value = toYMD(end)
}

function addBreakdownRow() {
  breakdownDrafts.value.push({ key: draftSeq++, amount: '', category: '餐饮', title: '' })
}
function addExtraRow() {
  extraDrafts.value.push({ key: draftSeq++, amount: '', category: '其他', title: '' })
}

function parseYuanStr(raw: string | number): number {
  const n = Number.parseFloat(String(raw ?? '').trim())
  if (!Number.isFinite(n) || n <= 0) return 0
  return Math.round(n * 100)
}

const previewBreakdownCents = computed(() =>
  breakdownDrafts.value.reduce((s, d) => s + parseYuanStr(d.amount), 0),
)
const previewExtraCents = computed(() =>
  extraDrafts.value.reduce((s, d) => s + parseYuanStr(d.amount), 0),
)
const previewRemainderCents = computed(() => Math.max(0, formAmountCents.value - previewBreakdownCents.value))

const activeCategoryChoices = computed(() =>
  formDirection.value === 'income' ? incomeCategories.value : expenseCategories.value,
)

watch(formDirection, (dir) => {
  if (dir === 'income') {
    if (!incomeCategories.value.some((c) => c.name === formCategory.value)) formCategory.value = '工资'
  } else {
    if (!expenseCategories.value.some((c) => c.name === formCategory.value)) formCategory.value = '餐饮'
  }
})

async function submitCreate() {
  if (createBusy.value) return
  if (formAmountCents.value <= 0) {
    toast.error('请先输入有效金额')
    return
  }
  createBusy.value = true
  try {
    let payload: LedgerBatchInput
    if (createMode.value === 'single') {
      payload = {
        direction: formDirection.value,
        start_date: formStart.value,
        end_date: formEnd.value || formStart.value,
        account: formAccount.value,
        source: 'manual',
        extra_items: [
          {
            direction: formDirection.value,
            amount_cents: formAmountCents.value,
            category: formCategory.value,
            title: formTitle.value.trim() || formCategory.value,
            note: formNote.value.trim(),
            account: formAccount.value.trim(),
            is_large: formIsLarge.value,
            exclude_from_stats: formExclude.value,
          },
        ],
      }
    } else {
      const breakdowns = breakdownDrafts.value
        .map((d) => ({
          amount_cents: parseYuanStr(d.amount),
          category: d.category || '其他',
          title: d.title.trim() || d.category || '明细',
        }))
        .filter((d) => d.amount_cents > 0)
      const extras = extraDrafts.value
        .map((d) => ({
          amount_cents: parseYuanStr(d.amount),
          category: d.category || '其他',
          title: d.title.trim() || d.category || '额外支出',
        }))
        .filter((d) => d.amount_cents > 0)
      payload = {
        title: formTitle.value.trim(),
        direction: formDirection.value === 'income' ? 'income' : 'expense',
        start_date: formStart.value,
        end_date: formEnd.value || formStart.value,
        reported_total_cents: formAmountCents.value,
        reconcile_existing: formReconcile.value,
        account: formAccount.value.trim(),
        note: formNote.value.trim(),
        source: 'manual',
        breakdown_items: breakdowns,
        extra_items: extras,
      }
    }
    const res = await api.ledgerCreateBatch(payload)
    createOpen.value = false
    await loadOverview()
    toast.success(`已记账 ${fmtYuan(res.receipt.effective_total_cents)}`)
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '记账失败')
  } finally {
    createBusy.value = false
  }
}

// ===== 继续拆分余项弹窗 =====
const splitOpen = ref(false)
const splitTarget = ref<{ group: LedgerGroup; remainderCents: number } | null>(null)
const splitCents = ref(0)
const splitCategory = ref('交通')
const splitTitle = ref('')
const splitNote = ref('')
const splitBusy = ref(false)

function openSplitModal(group: LedgerGroup, rem?: LedgerEntry) {
  if (!rem || rem.amount_cents <= 0) return
  splitTarget.value = { group, remainderCents: rem.amount_cents }
  splitCents.value = Math.min(rem.amount_cents, 4000)
  splitCategory.value = group.direction === 'income' ? '其他' : '交通'
  splitTitle.value = ''
  splitNote.value = ''
  splitOpen.value = true
}

async function submitSplit() {
  if (!splitTarget.value || splitBusy.value) return
  if (splitCents.value <= 0 || splitCents.value > splitTarget.value.remainderCents) {
    toast.error('拆分金额需大于 0 且不能超过当前未细分余项')
    return
  }
  splitBusy.value = true
  try {
    const res = await api.ledgerSplitGroup(splitTarget.value.group.id, {
      amount_cents: splitCents.value,
      category: splitCategory.value,
      title: splitTitle.value.trim() || splitCategory.value,
      note: splitNote.value.trim(),
    })
    splitOpen.value = false
    await loadOverview()
    toast.success(`拆分成功，剩余未细分 ${fmtYuan(res.receipt.remainder_cents)}`)
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '拆分失败')
  } finally {
    splitBusy.value = false
  }
}

// ===== 编辑单条账目弹窗 =====
const editOpen = ref(false)
const editEntryRef = ref<LedgerEntry | null>(null)
const editAmountYuan = ref('')
const editDirection = ref<LedgerDirection>('expense')
const editCategory = ref('')
const editTitle = ref('')
const editStart = ref('')
const editEnd = ref('')
const editAccount = ref('')
const editNote = ref('')
const editIsLarge = ref(false)
const editExclude = ref(false)
const editAdjustRem = ref(true)
const editBusy = ref(false)

function openEditModal(e: LedgerEntry) {
  editEntryRef.value = e
  editAmountYuan.value = (e.amount_cents / 100).toFixed(2).replace(/\.00$/, '')
  editDirection.value = e.direction
  editCategory.value = e.category
  editTitle.value = e.title
  editStart.value = e.start_date
  editEnd.value = e.end_date
  editAccount.value = e.account
  editNote.value = e.note
  editIsLarge.value = e.is_large
  editExclude.value = e.exclude_from_stats
  editAdjustRem.value = !!e.group_id && e.record_kind === 'item'
  editOpen.value = true
}

async function submitEdit() {
  if (!editEntryRef.value || editBusy.value) return
  const cents = parseYuanStr(editAmountYuan.value)
  if (cents <= 0) {
    toast.error('请输入大于 0 的金额')
    return
  }
  editBusy.value = true
  try {
    await api.ledgerUpdateEntry(editEntryRef.value.id, {
      direction: editDirection.value,
      amount_cents: cents,
      category: editCategory.value.trim() || '其他',
      title: editTitle.value.trim() || editCategory.value.trim(),
      start_date: editStart.value,
      end_date: editEnd.value || editStart.value,
      account: editAccount.value.trim(),
      note: editNote.value.trim(),
      is_large: editIsLarge.value,
      exclude_from_stats: editExclude.value,
      adjust_remainder: editAdjustRem.value,
    })
    editOpen.value = false
    await loadOverview()
    toast.success('已更新账目')
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '更新失败')
  } finally {
    editBusy.value = false
  }
}

// ===== 预算设置弹窗 =====
const budgetOpen = ref(false)
const budgetTotalYuan = ref('')
const budgetMonthScope = ref<'default' | 'current'>('default')
const budgetCatName = ref('餐饮')
const budgetCatYuan = ref('')
const budgetBusy = ref(false)

function openBudgetModal() {
  const b = budget.value
  budgetTotalYuan.value = b && b.total_limit_cents > 0 ? String(b.total_limit_cents / 100) : ''
  budgetMonthScope.value = 'default'
  budgetCatName.value = expenseCategories.value[0]?.name ?? '餐饮'
  budgetCatYuan.value = ''
  budgetOpen.value = true
}

async function saveTotalBudget() {
  const cents = parseYuanStr(budgetTotalYuan.value)
  if (cents <= 0 || budgetBusy.value) {
    toast.error('请输入大于 0 的月度预算金额')
    return
  }
  budgetBusy.value = true
  try {
    const month = budgetMonthScope.value === 'current' ? (budget.value?.month ?? '') : ''
    await api.ledgerUpsertBudget({ month, category: '', limit_cents: cents })
    await loadOverview()
    toast.success('月度预算已保存')
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '保存失败')
  } finally {
    budgetBusy.value = false
  }
}

async function addCategoryBudget() {
  const cents = parseYuanStr(budgetCatYuan.value)
  if (cents <= 0 || !budgetCatName.value || budgetBusy.value) {
    toast.error('请输入分类预算金额')
    return
  }
  budgetBusy.value = true
  try {
    const month = budgetMonthScope.value === 'current' ? (budget.value?.month ?? '') : ''
    await api.ledgerUpsertBudget({ month, category: budgetCatName.value, limit_cents: cents })
    budgetCatYuan.value = ''
    await loadOverview()
    toast.success(`已设置「${budgetCatName.value}」预算`)
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '保存失败')
  } finally {
    budgetBusy.value = false
  }
}

async function removeBudget(id: number) {
  try {
    await api.ledgerDeleteBudget(id)
    await loadOverview()
    toast.success('已移除该预算')
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '删除失败')
  }
}

// ===== 导出 CSV 与跳去聊天让布谷复盘 =====
async function exportCSV() {
  try {
    const blob = await api.ledgerExportBlob('csv', startDate.value, endDate.value)
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `buugoo-ledger-${startDate.value}-${endDate.value}.csv`
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
    toast.success('已导出 CSV 账单')
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : '导出失败')
  }
}

function askBuugooReview() {
  const s = summary.value
  const prompt = s
    ? `请帮我调用 ledger_query 仔细分析 ${startDate.value} 到 ${endDate.value} 的账单（当前净支出 ${fmtYuan(s.net_expense_cents)}，收入 ${fmtYuan(s.income_cents)}，未细分汇总占比 ${(100 - s.itemized_ratio_pct).toFixed(0)}%），挑出花销异常的地方、给我省钱与预算建议。`
    : `请帮我查看 ${startDate.value} 到 ${endDate.value} 的收支并复盘分析。`
  void router.push({ path: '/', query: { new: String(Date.now()), prompt } })
}

function sourceLabel(src: string): string {
  if (src === 'chat') return '聊天'
  if (src === 'image') return '识图'
  return '网页'
}
</script>

<template>
  <main class="main">
    <header class="topbar">
      <TopBlur />
      <div class="topbar__titles">
        <h1>记账</h1>
      </div>
      <div class="topbar__actions">
        <button type="button" class="btn btn-sm hide-xs" @click="askBuugooReview">让布谷复盘</button>
        <button type="button" class="btn btn-sm hide-xs" @click="exportCSV">导出 CSV</button>
        <button type="button" class="btn btn-sm btn-primary" @click="openCreate('single')">
          <Icon name="plus" :size="14" />
          <span>记一笔</span>
        </button>
      </div>
    </header>

    <div class="page">
      <div class="page__inner ledger-wrap">
        <p v-if="loadError" class="form-flash form-flash--error">{{ loadError }}</p>

        <!-- 顶部筛选工具条 -->
        <div class="toolbar">
          <div class="toolbar__periods" role="group" aria-label="统计周期">
            <button
              v-for="[k, label] in [
                ['month', '本月'],
                ['last_month', '上月'],
                ['7d', '近 7 天'],
                ['30d', '近 30 天'],
                ['year', '本年'],
                ['custom', '自定义'],
              ] as const"
              :key="k"
              type="button"
              class="period-btn"
              :class="{ 'is-on': preset === k }"
              @click="pickPreset(k)"
            >
              {{ label }}
            </button>
          </div>

          <div v-if="preset === 'custom'" class="toolbar__dates">
            <input v-model="startDate" type="date" class="text-input date-inp" aria-label="开始日期" @change="loadOverview" />
            <span class="muted">至</span>
            <input v-model="endDate" type="date" class="text-input date-inp" aria-label="结束日期" @change="loadOverview" />
          </div>

          <div class="toolbar__right">
            <button
              type="button"
              class="pill-toggle"
              :class="{ 'is-on': excludeLarge }"
              title="过滤标为大额低频的消费（如房租、大件电子产品）"
              @click="excludeLarge = !excludeLarge"
            >
              <span>剔除大额</span>
              <small v-if="summary && summary.large_expense_cents > 0">{{ fmtYuan(summary.large_expense_cents) }}</small>
            </button>
            <button type="button" class="btn btn-sm" @click="openCreate('summary')">记汇总拆解</button>
            <button type="button" class="btn btn-sm show-xs" @click="askBuugooReview">让布谷复盘</button>
            <button type="button" class="btn btn-sm show-xs" @click="exportCSV">导出</button>
          </div>
        </div>

        <!-- 4 张核心指标 KPI 卡片 -->
        <section class="kpi-grid" aria-label="收支概览">
          <article class="panel kpi">
            <div class="kpi__head">
              <span class="kpi__label">净支出</span>
              <span
                v-if="summary && summary.prev_net_expense_cents > 0"
                class="badge-pill"
                :class="summary.expense_delta_pct <= 0 ? 'kpi__good' : 'kpi__bad'"
              >
                较上期 {{ summary.expense_delta_pct >= 0 ? '+' : '' }}{{ (summary.expense_delta_pct * 100).toFixed(1) }}%
              </span>
            </div>
            <p class="kpi__val">
              <RollingNumber :value="(summary?.net_expense_cents ?? 0) / 100" prefix="¥" :format="{ maximumFractionDigits: 2 }" />
            </p>
            <p class="kpi__sub">
              明细 {{ (summary?.itemized_ratio_pct ?? 0).toFixed(0) }}% · 未细分 {{ fmtYuan(summary?.unitemized_expense_cents ?? 0) }}
            </p>
          </article>

          <article class="panel kpi">
            <div class="kpi__head">
              <span class="kpi__label">总收入</span>
              <span v-if="summary && summary.prev_income_cents > 0" class="badge-pill">
                较上期 {{ summary.income_delta_pct >= 0 ? '+' : '' }}{{ (summary.income_delta_pct * 100).toFixed(1) }}%
              </span>
            </div>
            <p class="kpi__val">
              <RollingNumber :value="(summary?.income_cents ?? 0) / 100" prefix="¥" :format="{ maximumFractionDigits: 2 }" />
            </p>
            <p class="kpi__sub">{{ startDate }} ~ {{ endDate }}</p>
          </article>

          <article class="panel kpi">
            <div class="kpi__head">
              <span class="kpi__label">净结余</span>
              <span v-if="summary && summary.refund_cents > 0" class="chip-note">含退款冲抵 {{ fmtYuan(summary.refund_cents) }}</span>
            </div>
            <p class="kpi__val" :class="{ 'is-neg': (summary?.net_balance_cents ?? 0) < 0 }">
              <RollingNumber :value="(summary?.net_balance_cents ?? 0) / 100" prefix="¥" :format="{ maximumFractionDigits: 2 }" />
            </p>
            <p class="kpi__sub">共 {{ summary?.entry_count ?? 0 }} 笔有效账目</p>
          </article>

          <article class="panel kpi">
            <div class="kpi__head">
              <span class="kpi__label">日均净支出</span>
              <span v-if="summary && summary.excluded_expense_cents > 0" class="badge-pill">已跳过转账 {{ fmtYuan(summary.excluded_expense_cents) }}</span>
            </div>
            <p class="kpi__val">
              <RollingNumber :value="(summary?.daily_avg_expense_cents ?? 0) / 100" prefix="¥" :format="{ maximumFractionDigits: 2 }" />
            </p>
            <p class="kpi__sub">周期共 {{ summary?.days ?? 0 }} 天</p>
          </article>
        </section>

        <!-- Bento 分析区：趋势折线卡 + 预算液态水位仪 -->
        <section v-if="overview" class="bento-grid">
          <LedgerMetricCard
            v-model:mode="mode"
            v-model:metric="trendMetric"
            label="收支走势与区间对比"
            :daily="overview.daily"
            :segment-names="overview.segment_names"
            :events="overview.events"
            @select-date="(d) => (selectedDate = d && selectedDate !== d ? d : null)"
          />
          <LedgerBudgetGauge :budget="overview.budget" @edit-budget="openBudgetModal" />
        </section>

        <!-- 分类占比环形图 + 月度消费热力日历 -->
        <section v-if="overview" class="bento-grid bento-grid--equal">
          <article class="panel cat-card">
            <div class="section-head">
              <div>
                <h2 class="section-title">支出分类占比</h2>
                <p class="caption">点击任一分类即时联动筛选下方流水</p>
              </div>
              <button v-if="selectedCategory" type="button" class="btn btn-sm btn-ghost" @click="selectedCategory = null">清除分类</button>
            </div>

            <div v-if="categories.length" class="cat-body">
              <div class="donut-wrap">
                <svg viewBox="0 0 120 120" class="donut" aria-hidden="true">
                  <circle cx="60" cy="60" r="46" fill="none" stroke="rgba(0,0,0,.05)" stroke-width="14" />
                  <circle
                    v-for="sl in donutSlices"
                    :key="sl.category"
                    cx="60"
                    cy="60"
                    r="46"
                    fill="none"
                    :stroke="sl.color"
                    :stroke-width="selectedCategory === sl.category ? 17 : 14"
                    :stroke-dasharray="sl.dashArray"
                    :stroke-dashoffset="sl.dashOffset"
                    :opacity="selectedCategory && selectedCategory !== sl.category ? 0.28 : 1"
                    class="donut__seg"
                    @click="selectedCategory = selectedCategory === sl.category ? null : sl.category"
                  />
                </svg>
                <div class="donut__center">
                  <span>{{ selectedCategory ?? '净支出' }}</span>
                  <strong>{{ fmtYuan(selectedCategory ? (categories.find((c) => c.category === selectedCategory)?.cents ?? 0) : (summary?.net_expense_cents ?? 0)) }}</strong>
                </div>
              </div>

              <div class="cat-list">
                <button
                  v-for="c in categories"
                  :key="c.category"
                  type="button"
                  class="cat-row"
                  :class="{ 'is-active': selectedCategory === c.category, 'is-summary': c.is_summary }"
                  @click="selectedCategory = selectedCategory === c.category ? null : c.category"
                >
                  <i class="cat-row__dot" :class="{ 'is-summary': c.is_summary }" :style="{ background: c.color }" />
                  <span class="cat-row__name">
                    {{ c.category }}
                    <span v-if="c.is_summary" class="cat-row__tag">可继续拆分</span>
                  </span>
                  <span class="cat-row__cnt">{{ c.count }}笔</span>
                  <span class="cat-row__amt">{{ fmtYuan(c.cents) }}</span>
                  <span class="cat-row__pct">{{ c.pct.toFixed(0) }}%</span>
                </button>
              </div>
            </div>
            <p v-else class="caption">该周期内还没有支出分类数据。</p>
          </article>

          <article class="panel cal-card">
            <div class="section-head">
              <div>
                <h2 class="section-title">{{ calendarMonthLabel }} 消费热力日历</h2>
                <p class="caption">点击日期可筛选当天账目 · 右上小点表示含多日汇总分摊</p>
              </div>
              <button v-if="selectedDate" type="button" class="btn btn-sm btn-ghost" @click="selectedDate = null">查看全部</button>
            </div>

            <div class="cal-weekdays" aria-hidden="true">
              <span v-for="w in ['一', '二', '三', '四', '五', '六', '日']" :key="w">{{ w }}</span>
            </div>
            <div class="cal-grid">
              <template v-for="cell in calendarCells" :key="cell.key">
                <span v-if="!cell.date" class="cal-pad" aria-hidden="true" />
                <button
                  v-else
                  type="button"
                  class="cal-cell"
                  :class="[`lv-${cell.level}`, { 'is-active': selectedDate === cell.date }]"
                  :title="`${cell.date}：${fmtYuan(cell.cents)}`"
                  @click="selectedDate = selectedDate === cell.date ? null : cell.date"
                >
                  <span class="cal-cell__num">{{ cell.dayNum }}</span>
                  <span v-if="cell.cents > 0" class="cal-cell__amt">{{ cell.cents >= 10000 ? `${Math.round(cell.cents / 100)}` : (cell.cents / 100).toFixed(0) }}</span>
                  <i v-if="cell.hasSummary" class="cal-cell__dot" aria-hidden="true" />
                </button>
              </template>
            </div>
            <div class="cal-legend">
              <span>低</span>
              <i class="lv-0" /><i class="lv-1" /><i class="lv-2" /><i class="lv-3" /><i class="lv-4" />
              <span>高</span>
            </div>
          </article>
        </section>

        <!-- 账本流水与汇总批次列表 -->
        <section class="panel stream-card">
          <div class="stream-head">
            <div>
              <h2 class="section-title">收支流水与汇总批次</h2>
              <p class="caption">同一批次的「汇总 + 其中明细 + 其余未细分」自动聚合，支持直接继续拆分余项</p>
            </div>
            <div class="stream-filters">
              <div class="stream-search">
                <Icon name="search" :size="14" />
                <input v-model="query" type="search" placeholder="搜索项目、分类、备注或账户" aria-label="搜索账目" />
              </div>
              <div class="type-switch stream-seg" role="group" aria-label="方向筛选">
                <button type="button" :class="{ 'is-on': dirFilter === 'all' }" @click="dirFilter = 'all'">全部</button>
                <button type="button" :class="{ 'is-on': dirFilter === 'expense' }" @click="dirFilter = 'expense'">支出</button>
                <button type="button" :class="{ 'is-on': dirFilter === 'income' }" @click="dirFilter = 'income'">收入</button>
                <button type="button" :class="{ 'is-on': dirFilter === 'refund' }" @click="dirFilter = 'refund'">退款</button>
              </div>
              <div class="type-switch stream-seg" role="group" aria-label="形态筛选">
                <button type="button" :class="{ 'is-on': kindFilter === 'all' }" @click="kindFilter = 'all'">不限</button>
                <button type="button" :class="{ 'is-on': kindFilter === 'item' }" @click="kindFilter = 'item'">明细</button>
                <button type="button" :class="{ 'is-on': kindFilter === 'summary' }" @click="kindFilter = 'summary'">未细分</button>
              </div>
            </div>
          </div>

          <div v-if="hasActiveFilter" class="active-chips">
            <button v-if="selectedCategory" type="button" class="chip-note" @click="selectedCategory = null">分类：{{ selectedCategory }} ×</button>
            <button v-if="selectedDate" type="button" class="chip-note" @click="selectedDate = null">日期：{{ selectedDate }} ×</button>
            <button type="button" class="btn btn-sm btn-ghost" @click="clearFilters">清空全部筛选</button>
          </div>

          <div v-if="loading && !overview" class="skel-list">
            <div class="skeleton skel-row" /><div class="skeleton skel-row" /><div class="skeleton skel-row" />
          </div>

          <div v-else-if="timelineBlocks.length" class="stream-list">
            <template v-for="blk in timelineBlocks" :key="`${blk.kind}-${blk.id}`">
              <!-- 汇总批次嵌套托盘 -->
              <div v-if="blk.kind === 'group'" class="ku-tray grp-tray">
                <div class="ku-tray__head grp-tray__head">
                  <div class="grp-tray__left">
                    <span class="grp-tray__title">{{ blk.group.title }}</span>
                    <span class="badge-pill">{{ blk.group.start_date === blk.group.end_date ? blk.group.start_date : `${blk.group.start_date} ~ ${blk.group.end_date}` }}</span>
                    <span class="badge-pill">{{ sourceLabel(blk.group.source) }}</span>
                  </div>
                  <div class="grp-tray__right">
                    <strong class="grp-tray__total">共 {{ fmtYuan(blk.group.reported_total_cents) }}</strong>
                    <button v-if="blk.remainder" type="button" class="btn btn-sm" @click="openSplitModal(blk.group, blk.remainder)">拆分余项</button>
                    <button type="button" class="btn btn-sm btn-ghost is-danger-txt" title="删除整批" @click="deleteWholeGroup(blk.group)">删整批</button>
                  </div>
                </div>
                <p v-if="blk.group.note" class="grp-tray__note">{{ blk.group.note }}</p>
                <div class="ku-tray__card grp-tray__rows">
                  <div
                    v-for="e in blk.entries"
                    :key="e.id"
                    class="entry-row"
                    :class="{ 'is-summary': e.record_kind === 'summary' }"
                    @click="openEditModal(e)"
                  >
                    <div class="entry-row__left">
                      <span class="entry-row__cat" :class="{ 'is-summary': e.record_kind === 'summary' }">{{ e.category }}</span>
                      <div class="entry-row__text">
                        <strong>{{ e.title }}</strong>
                        <small v-if="e.note || e.account">{{ [e.account, e.note].filter(Boolean).join(' · ') }}</small>
                      </div>
                    </div>
                    <div class="entry-row__right">
                      <span class="entry-row__amt">{{ fmtYuan(e.amount_cents) }}</span>
                      <button
                        v-if="e.record_kind === 'summary'"
                        type="button"
                        class="btn btn-sm"
                        @click.stop="openSplitModal(blk.group, e)"
                      >
                        继续拆分
                      </button>
                      <button type="button" class="icon-btn-mini" aria-label="删除" @click.stop="deleteSingleEntry(e)">
                        <Icon name="trash" :size="14" />
                      </button>
                    </div>
                  </div>
                </div>
              </div>

              <!-- 独立单笔记录 -->
              <div v-else class="entry-card" @click="openEditModal(blk.entry)">
                <div class="entry-row__left">
                  <span class="entry-row__cat">{{ blk.entry.category }}</span>
                  <div class="entry-row__text">
                    <strong>
                      {{ blk.entry.title }}
                      <span v-if="blk.entry.is_large" class="mini-flag">大额</span>
                      <span v-if="blk.entry.exclude_from_stats" class="mini-flag">不计入统计</span>
                    </strong>
                    <small>
                      {{ blk.entry.start_date === blk.entry.end_date ? blk.entry.start_date : `${blk.entry.start_date} ~ ${blk.entry.end_date}` }}
                      · {{ sourceLabel(blk.entry.source) }}
                      <template v-if="blk.entry.account"> · {{ blk.entry.account }}</template>
                      <template v-if="blk.entry.note"> · {{ blk.entry.note }}</template>
                    </small>
                  </div>
                </div>
                <div class="entry-row__right">
                  <span
                    class="entry-row__amt"
                    :class="{
                      'is-inc': blk.entry.direction === 'income',
                      'is-ref': blk.entry.direction === 'refund',
                    }"
                  >
                    <template v-if="blk.entry.direction === 'income'">+</template><template v-else-if="blk.entry.direction === 'refund'">抵 </template>{{ fmtYuan(blk.entry.amount_cents) }}
                  </span>
                  <button type="button" class="icon-btn-mini" aria-label="删除" @click.stop="deleteSingleEntry(blk.entry)">
                    <Icon name="trash" :size="14" />
                  </button>
                </div>
              </div>
            </template>
          </div>

          <StackedEmptyState
            v-else
            icon="note"
            tint="accent"
            :title="hasActiveFilter ? '没有找到匹配的账目' : '这个周期还没有账目记录'"
            :description="hasActiveFilter ? '换个关键词或清除筛选试试。' : '点击右上角「记一笔」，或直接在聊天里告诉布谷花了多少钱。'"
          >
            <button v-if="hasActiveFilter" type="button" class="btn btn-sm" @click="clearFilters">清空筛选</button>
            <button v-else type="button" class="btn btn-sm btn-primary" @click="openCreate('single')">立即记一笔</button>
          </StackedEmptyState>
        </section>
      </div>
    </div>

    <!-- 撤销删除浮动条 -->
    <Transition name="pop">
      <div v-if="pendingUndo" class="ledger-undo-wrap">
        <div class="undo-bar" role="status">
          <span class="undo-bar__text">{{ pendingUndo.label }}</span>
          <button type="button" class="undo-bar__btn" @click="restorePendingUndo">撤销</button>
          <button type="button" class="undo-bar__flush" aria-label="关闭提示" @click="pendingUndo = null">
            <Icon name="x" :size="13" />
          </button>
          <span class="undo-bar__timer" />
        </div>
      </div>
    </Transition>

    <!-- 记一笔 / 记汇总拆解弹窗 -->
    <Modal :open="createOpen" wide :title="createMode === 'single' ? '记一笔' : '记一笔汇总与拆解'" subtitle="支持单笔直记，或先报总支出再列「其中几项」与「额外追加」" @close="createOpen = false">
      <div class="modal-form">
        <div class="type-switch" role="group" aria-label="记账方式">
          <button type="button" :class="{ 'is-on': createMode === 'single' }" @click="createMode = 'single'">单笔收支</button>
          <button type="button" :class="{ 'is-on': createMode === 'summary' }" @click="createMode = 'summary'">汇总 + 其中拆解</button>
        </div>

        <div class="modal-cols">
          <div class="modal-cols__pad">
            <LedgerAmountPad v-model="formAmountCents" :presets="createMode === 'summary' ? [100, 300, 500, 1000] : [20, 50, 100, 200]" />
            <p class="caption pad-hint">{{ createMode === 'summary' ? '输入这几天或当天总花费（元）' : '可直接用实体键盘或触控数字键盘输入' }}</p>
          </div>

          <div class="modal-cols__fields">
            <div class="field">
              <span class="field__label">收支方向</span>
              <div class="type-switch" role="group">
                <button type="button" :class="{ 'is-on': formDirection === 'expense' }" @click="formDirection = 'expense'">支出</button>
                <button type="button" :class="{ 'is-on': formDirection === 'income' }" @click="formDirection = 'income'">收入</button>
                <button v-if="createMode === 'single'" type="button" :class="{ 'is-on': formDirection === 'refund' }" @click="formDirection = 'refund'">退款冲抵</button>
              </div>
            </div>

            <template v-if="createMode === 'single'">
              <div class="field">
                <div class="cat-pick-head">
                  <span class="field__label">分类</span>
                  <button type="button" class="link-btn" @click="newCatOpen = !newCatOpen">{{ newCatOpen ? '取消' : '+ 自定义分类' }}</button>
                </div>
                <div v-if="newCatOpen" class="inline-add">
                  <input v-model="newCatName" type="text" class="text-input" placeholder="新分类名" maxlength="24" />
                  <button type="button" class="btn btn-sm btn-primary" :disabled="newCatBusy" @click="addCustomCategory">添加</button>
                </div>
                <div class="cat-chips">
                  <button
                    v-for="c in activeCategoryChoices"
                    :key="c.name"
                    type="button"
                    class="cat-chip"
                    :class="{ 'is-on': formCategory === c.name }"
                    @click="formCategory = c.name"
                  >
                    <i :style="{ background: c.color }" />
                    <span>{{ c.name }}</span>
                  </button>
                </div>
              </div>

              <div class="form-row">
                <label class="field">
                  <span class="field__label">项目名称</span>
                  <input v-model="formTitle" type="text" class="text-input" placeholder="例如 午饭、打车、咖啡" maxlength="80" />
                </label>
                <label class="field">
                  <span class="field__label">账户标签（可选）</span>
                  <input v-model="formAccount" type="text" class="text-input" placeholder="微信 / 支付宝 / 现金" maxlength="32" />
                </label>
              </div>
            </template>

            <template v-else>
              <label class="field">
                <span class="field__label">汇总标题</span>
                <input v-model="formTitle" type="text" class="text-input" placeholder="例如 这三天开支、周末出游" maxlength="80" />
              </label>

              <div class="field">
                <div class="cat-pick-head">
                  <span class="field__label">「其中」明确明细</span>
                  <button type="button" class="link-btn" @click="addBreakdownRow">+ 加一项</button>
                </div>
                <div class="sub-list">
                  <div v-for="(d, idx) in breakdownDrafts" :key="d.key" class="sub-row">
                    <input v-model="d.amount" type="number" step="0.01" min="0" class="text-input sub-amt" placeholder="金额" />
                    <select v-model="d.category" class="text-input sub-cat">
                      <option v-for="c in activeCategoryChoices" :key="c.name" :value="c.name">{{ c.name }}</option>
                    </select>
                    <input v-model="d.title" type="text" class="text-input sub-title" placeholder="项目名" />
                    <button type="button" class="icon-btn-mini" aria-label="移除" @click="breakdownDrafts.splice(idx, 1)">
                      <Icon name="x" :size="13" />
                    </button>
                  </div>
                </div>
                <p class="math-hint">
                  总计 {{ fmtYuan(formAmountCents) }} − 其中 {{ fmtYuan(previewBreakdownCents) }} = 自动生成「其余未细分」<strong>{{ fmtYuan(previewRemainderCents) }}</strong>
                </p>
              </div>

              <div class="field">
                <div class="cat-pick-head">
                  <span class="field__label">「额外」单独追加项（不扣汇总总额）</span>
                  <button type="button" class="link-btn" @click="addExtraRow">+ 加额外项</button>
                </div>
                <div v-if="extraDrafts.length" class="sub-list">
                  <div v-for="(d, idx) in extraDrafts" :key="d.key" class="sub-row">
                    <input v-model="d.amount" type="number" step="0.01" min="0" class="text-input sub-amt" placeholder="金额" />
                    <select v-model="d.category" class="text-input sub-cat">
                      <option v-for="c in activeCategoryChoices" :key="c.name" :value="c.name">{{ c.name }}</option>
                    </select>
                    <input v-model="d.title" type="text" class="text-input sub-title" placeholder="额外项名称" />
                    <button type="button" class="icon-btn-mini" aria-label="移除" @click="extraDrafts.splice(idx, 1)">
                      <Icon name="x" :size="13" />
                    </button>
                  </div>
                </div>
                <p v-if="previewExtraCents > 0" class="caption">含额外项合计入账：{{ fmtYuan(formAmountCents + previewExtraCents) }}</p>
              </div>
            </template>

            <div class="form-row">
              <label class="field">
                <span class="field__label">开始日期</span>
                <input v-model="formStart" type="date" class="text-input" />
              </label>
              <label class="field">
                <span class="field__label">结束日期</span>
                <input v-model="formEnd" type="date" class="text-input" />
              </label>
            </div>
            <div v-if="createMode === 'summary'" class="quick-days">
              <button type="button" class="btn btn-sm" @click="setSummaryDaysPreset(1)">今天</button>
              <button type="button" class="btn btn-sm" @click="setSummaryDaysPreset(3)">近 3 天</button>
              <button type="button" class="btn btn-sm" @click="setSummaryDaysPreset(7)">近 7 天</button>
            </div>

            <div class="check-row">
              <label v-if="createMode === 'single'" class="check-pill">
                <input v-model="formIsLarge" type="checkbox" />
                <span>标记为大额消费</span>
              </label>
              <label v-if="createMode === 'single'" class="check-pill">
                <input v-model="formExclude" type="checkbox" />
                <span>不计入收支（内部转账/还款）</span>
              </label>
              <label v-if="createMode === 'summary'" class="check-pill">
                <input v-model="formReconcile" type="checkbox" />
                <span>自动扣减同区间已记支出（对账模式）</span>
              </label>
            </div>

            <label class="field">
              <span class="field__label">备注（可选）</span>
              <input v-model="formNote" type="text" class="text-input" placeholder="补充说明" maxlength="200" />
            </label>
          </div>
        </div>

        <div class="modal-foot">
          <button type="button" class="btn" @click="createOpen = false">取消</button>
          <button type="button" class="btn btn-primary" :disabled="createBusy || formAmountCents <= 0" @click="submitCreate">
            {{ createBusy ? '正在入账' : '确认记账' }}
          </button>
        </div>
      </div>
    </Modal>

    <!-- 继续拆分余项弹窗 -->
    <Modal :open="splitOpen" title="从余项继续拆分明细" :subtitle="splitTarget ? `批次：${splitTarget.group.title} · 当前可拆分 ${fmtYuan(splitTarget.remainderCents)}` : ''" @close="splitOpen = false">
      <div class="modal-form">
        <LedgerAmountPad
          v-if="splitTarget"
          v-model="splitCents"
          :max-yuan="splitTarget.remainderCents / 100"
          :presets="[20, 40, 50, Math.round(splitTarget.remainderCents / 100)].filter((v, i, a) => v > 0 && v <= splitTarget!.remainderCents / 100 && a.indexOf(v) === i)"
        />
        <div class="field">
          <span class="field__label">分类</span>
          <div class="cat-chips">
            <button
              v-for="c in (splitTarget?.group.direction === 'income' ? incomeCategories : expenseCategories)"
              :key="c.name"
              type="button"
              class="cat-chip"
              :class="{ 'is-on': splitCategory === c.name }"
              @click="splitCategory = c.name"
            >
              <i :style="{ background: c.color }" />
              <span>{{ c.name }}</span>
            </button>
          </div>
        </div>
        <div class="form-row">
          <label class="field">
            <span class="field__label">项目名称</span>
            <input v-model="splitTitle" type="text" class="text-input" placeholder="例如 打车、买水果" maxlength="80" />
          </label>
          <label class="field">
            <span class="field__label">备注（可选）</span>
            <input v-model="splitNote" type="text" class="text-input" placeholder="可选备注" maxlength="200" />
          </label>
        </div>
        <p v-if="splitTarget" class="math-hint">
          拆分后「其余未细分」将自动扣为 <strong>{{ fmtYuan(Math.max(0, splitTarget.remainderCents - splitCents)) }}</strong>，批次总额保持 {{ fmtYuan(splitTarget.group.reported_total_cents) }} 不变。
        </p>
        <div class="modal-foot">
          <button type="button" class="btn" @click="splitOpen = false">取消</button>
          <button type="button" class="btn btn-primary" :disabled="splitBusy || splitCents <= 0" @click="submitSplit">
            {{ splitBusy ? '拆分中' : '确认拆分' }}
          </button>
        </div>
      </div>
    </Modal>

    <!-- 编辑单条账目弹窗 -->
    <Modal :open="editOpen" title="修改账目" @close="editOpen = false">
      <div class="modal-form">
        <div class="form-row">
          <label class="field">
            <span class="field__label">金额（元）</span>
            <input v-model="editAmountYuan" type="number" step="0.01" min="0.01" class="text-input" />
          </label>
          <label class="field">
            <span class="field__label">分类</span>
            <input v-model="editCategory" type="text" class="text-input" maxlength="24" />
          </label>
        </div>
        <div class="form-row">
          <label class="field">
            <span class="field__label">项目名称</span>
            <input v-model="editTitle" type="text" class="text-input" maxlength="80" />
          </label>
          <label class="field">
            <span class="field__label">账户标签</span>
            <input v-model="editAccount" type="text" class="text-input" maxlength="32" />
          </label>
        </div>
        <div class="form-row">
          <label class="field">
            <span class="field__label">开始日期</span>
            <input v-model="editStart" type="date" class="text-input" />
          </label>
          <label class="field">
            <span class="field__label">结束日期</span>
            <input v-model="editEnd" type="date" class="text-input" />
          </label>
        </div>
        <label class="field">
          <span class="field__label">备注</span>
          <input v-model="editNote" type="text" class="text-input" maxlength="200" />
        </label>
        <div class="check-row">
          <label class="check-pill"><input v-model="editIsLarge" type="checkbox" /><span>大额消费</span></label>
          <label class="check-pill"><input v-model="editExclude" type="checkbox" /><span>不计入收支统计</span></label>
          <label v-if="editEntryRef?.group_id && editEntryRef?.record_kind === 'item'" class="check-pill">
            <input v-model="editAdjustRem" type="checkbox" />
            <span>同步调整同批未细分余项</span>
          </label>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" @click="editOpen = false">取消</button>
          <button type="button" class="btn btn-primary" :disabled="editBusy" @click="submitEdit">{{ editBusy ? '保存中' : '保存修改' }}</button>
        </div>
      </div>
    </Modal>

    <!-- 预算管理弹窗 -->
    <Modal :open="budgetOpen" title="月度预算设置" subtitle="设置月度总预算与分类预算，实时监测消费节奏与每日安全可用额度" @close="budgetOpen = false">
      <div class="modal-form">
        <div class="field">
          <span class="field__label">适用范围</span>
          <div class="type-switch" role="group">
            <button type="button" :class="{ 'is-on': budgetMonthScope === 'default' }" @click="budgetMonthScope = 'default'">每月默认预算</button>
            <button type="button" :class="{ 'is-on': budgetMonthScope === 'current' }" @click="budgetMonthScope = 'current'">仅 {{ budget?.month ?? '本月' }}</button>
          </div>
        </div>

        <div class="budget-inline">
          <label class="field" style="flex: 1; margin-bottom: 0;">
            <span class="field__label">月度总预算（元）</span>
            <input v-model="budgetTotalYuan" type="number" step="100" min="1" class="text-input" placeholder="例如 3000" />
          </label>
          <button type="button" class="btn btn-primary" :disabled="budgetBusy" @click="saveTotalBudget">保存总预算</button>
        </div>

        <div class="budget-sep" />

        <div class="budget-inline">
          <select v-model="budgetCatName" class="text-input" style="width: 120px;">
            <option v-for="c in expenseCategories" :key="c.name" :value="c.name">{{ c.name }}</option>
          </select>
          <input v-model="budgetCatYuan" type="number" step="50" min="1" class="text-input" placeholder="分类预算（元）" style="flex: 1;" />
          <button type="button" class="btn" :disabled="budgetBusy" @click="addCategoryBudget">添加分类预算</button>
        </div>

        <div v-if="overview?.budgets.length" class="budget-saved">
          <p class="field__label">已配置的预算项</p>
          <div v-for="b in overview.budgets" :key="b.id" class="budget-saved__row">
            <span>{{ b.month || '每月默认' }} · {{ b.category || '月度总预算' }}</span>
            <div class="budget-saved__right">
              <strong>{{ fmtYuan(b.limit_cents) }}</strong>
              <button type="button" class="icon-btn-mini" aria-label="删除" @click="removeBudget(b.id)">
                <Icon name="trash" :size="14" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </Modal>
  </main>
</template>

<style scoped>
.ledger-wrap { max-width: 1240px; display: grid; gap: 18px; }
.topbar__actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.show-xs { display: none; }

.toolbar {
  display: flex; align-items: center; justify-content: space-between; gap: 10px 14px; flex-wrap: wrap;
}
.toolbar__periods {
  display: inline-flex; max-width: 100%; overflow-x: auto; flex-wrap: nowrap; scrollbar-width: none;
  gap: 3px; padding: 3px; border-radius: 9999px;
  background: var(--ku-tray); box-shadow: inset 0 0 0 1px var(--ku-tray-border);
}
.toolbar__periods::-webkit-scrollbar { display: none; }
.period-btn {
  height: 28px; padding: 0 12px; border-radius: 9999px; font-size: 12.5px; font-weight: 500;
  color: var(--color-text-secondary); white-space: nowrap; flex-shrink: 0;
  transition: background-color .15s var(--ease-kokonut), color .15s ease, box-shadow .15s ease;
}
.period-btn:hover { color: var(--color-ink); }
.period-btn.is-on { background: #ffffff; color: var(--color-ink); font-weight: 600; box-shadow: var(--shadow-thumb); }

.toolbar__dates { display: flex; align-items: center; gap: 8px; }
.date-inp { width: 146px; min-height: 32px; padding: 4px 10px; font-size: 13px; }
.toolbar__right { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }

.pill-toggle {
  display: inline-flex; align-items: center; gap: 6px; height: 30px; padding: 0 12px; border-radius: 9999px;
  background: #ffffff; color: var(--color-text-secondary); font-size: 12.5px; font-weight: 500;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .09);
  white-space: nowrap; flex-shrink: 0; transition: all .15s var(--ease-kokonut);
}
.pill-toggle.is-on {
  background: var(--md-primary-container); color: var(--md-on-primary-container);
  box-shadow: inset 0 0 0 1px rgba(91, 122, 74, .28);
}
.pill-toggle small { font-size: 11px; opacity: .78; font-variant-numeric: tabular-nums; }

.kpi-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 14px; }
.kpi { padding: 16px 18px; display: grid; gap: 6px; align-content: start; }
.kpi__head { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.kpi__label { font-size: 12.5px; color: var(--color-muted); font-weight: 500; }
.kpi__good { color: #16a34a; border-color: rgba(22, 163, 74, .2); background: rgba(22, 163, 74, .08); }
.kpi__bad { color: #e11d48; border-color: rgba(225, 29, 72, .2); background: rgba(225, 29, 72, .08); }
.kpi__val { margin: 2px 0 0; font-size: 26px; font-weight: 600; letter-spacing: -.025em; line-height: 1.15; color: var(--color-ink); }
.kpi__val.is-neg { color: var(--color-danger); }
.kpi__sub { margin: 0; font-size: 12px; color: var(--color-muted); font-variant-numeric: tabular-nums; }

.bento-grid { display: grid; grid-template-columns: minmax(0, 1.45fr) minmax(0, 1fr); gap: 16px; align-items: start; }
.bento-grid--equal { grid-template-columns: repeat(2, minmax(0, 1fr)); }

.section-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; margin-bottom: 14px; }
.section-title { margin: 0; font-size: 15.5px; font-weight: 600; color: var(--color-ink); }

/* 分类环形图 */
.cat-card, .cal-card, .stream-card { padding: 20px 22px; }
.cat-body { display: grid; grid-template-columns: 150px minmax(0, 1fr); gap: 18px; align-items: center; }
.donut-wrap { position: relative; width: 144px; height: 144px; margin: 0 auto; }
.donut { width: 100%; height: 100%; transform: rotate(-90deg); }
.donut__seg { cursor: pointer; transition: stroke-width .18s var(--ease-kokonut), opacity .18s ease; }
.donut__center {
  position: absolute; inset: 0; display: grid; place-content: center; text-align: center; pointer-events: none; padding: 0 14px;
}
.donut__center span { font-size: 11px; color: var(--color-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.donut__center strong { font-size: 15px; font-weight: 600; color: var(--color-ink); font-variant-numeric: tabular-nums; }

.cat-list { display: grid; gap: 3px; max-height: 220px; overflow-y: auto; }
.cat-row {
  display: flex; align-items: center; gap: 8px; padding: 6px 8px; border-radius: 9px; font-size: 13px; text-align: left;
  transition: background-color .14s ease, opacity .15s ease;
}
.cat-row:hover { background: var(--ku-row-hover); }
.cat-row.is-active { background: var(--ku-row-active); font-weight: 600; }
.cat-row.is-summary { border-top: 1px dashed rgba(0, 0, 0, .08); margin-top: 4px; padding-top: 8px; }
.cat-row__dot { width: 8px; height: 8px; border-radius: 9999px; flex-shrink: 0; }
.cat-row__dot.is-summary { border: 1.5px dashed #71717a; background: transparent !important; }
.cat-row__name { flex: 1; min-width: 0; display: flex; align-items: center; gap: 6px; color: var(--color-text-secondary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cat-row__tag { font-size: 10.5px; padding: 1px 6px; border-radius: 9999px; background: var(--ku-tray); color: var(--color-muted); }
.cat-row__cnt { font-size: 11.5px; color: var(--color-tertiary); font-variant-numeric: tabular-nums; }
.cat-row__amt { font-weight: 600; color: var(--color-ink); font-variant-numeric: tabular-nums; }
.cat-row__pct { width: 32px; text-align: right; font-size: 12px; color: var(--color-tertiary); font-variant-numeric: tabular-nums; }

/* 日历热力图 */
.cal-weekdays { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 5px; margin-bottom: 6px; text-align: center; font-size: 11.5px; color: var(--color-tertiary); }
.cal-grid { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 5px; }
.cal-cell {
  position: relative; min-height: 44px; padding: 4px; border-radius: 10px; display: flex; flex-direction: column;
  align-items: center; justify-content: center; gap: 1px; font-variant-numeric: tabular-nums;
  background: var(--ku-tray); color: var(--color-text-secondary);
  transition: transform .14s var(--ease-kokonut), box-shadow .14s ease, background-color .14s ease;
}
.cal-cell:hover { transform: translateY(-1px); box-shadow: 0 0 0 1px rgba(0, 0, 0, .16); }
.cal-cell.is-active { box-shadow: 0 0 0 2px var(--color-ink); }
.cal-cell.lv-1 { background: rgba(91, 122, 74, .14); color: var(--color-ink); }
.cal-cell.lv-2 { background: rgba(91, 122, 74, .3); color: var(--color-ink); }
.cal-cell.lv-3 { background: rgba(91, 122, 74, .56); color: #ffffff; }
.cal-cell.lv-4 { background: rgba(91, 122, 74, .88); color: #ffffff; }
.cal-cell__num { font-size: 11.5px; font-weight: 600; line-height: 1.1; }
.cal-cell__amt { font-size: 10px; opacity: .82; line-height: 1; }
.cal-cell__dot { position: absolute; top: 4px; right: 4px; width: 4px; height: 4px; border-radius: 9999px; background: #d97706; }

.cal-legend { display: flex; align-items: center; justify-content: flex-end; gap: 4px; margin-top: 10px; font-size: 11px; color: var(--color-tertiary); }
.cal-legend i { width: 11px; height: 11px; border-radius: 3px; display: inline-block; }
.cal-legend i.lv-0 { background: var(--ku-tray); }
.cal-legend i.lv-1 { background: rgba(91, 122, 74, .14); }
.cal-legend i.lv-2 { background: rgba(91, 122, 74, .3); }
.cal-legend i.lv-3 { background: rgba(91, 122, 74, .56); }
.cal-legend i.lv-4 { background: rgba(91, 122, 74, .88); }

/* 流水与批次列表 */
.stream-head { display: flex; align-items: flex-end; justify-content: space-between; gap: 12px 16px; flex-wrap: wrap; margin-bottom: 14px; }
.stream-filters { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.stream-search {
  display: flex; align-items: center; gap: 7px; height: 34px; padding: 0 11px; border-radius: 10px;
  background: #ffffff; border: 1px solid rgba(0, 0, 0, .1); color: var(--color-muted);
}
.stream-search input { border: 0; outline: 0; background: transparent; color: var(--color-ink); font-size: 13px; width: 170px; }
.stream-seg :deep(button), .stream-seg button { min-height: 26px; padding: 0 11px; font-size: 12px; }
.active-chips { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 12px; }

.skel-list { display: grid; gap: 10px; }
.skel-row { height: 58px; border-radius: 14px; }

.stream-list { display: grid; gap: 10px; }
.grp-tray, .entry-card { content-visibility: auto; contain-intrinsic-size: 64px; }
.grp-tray { padding: 4px 6px 6px; }
.grp-tray__head { flex-wrap: wrap; gap: 8px; padding: 6px 10px; }
.grp-tray__left, .grp-tray__right { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.grp-tray__title { font-size: 13.5px; font-weight: 600; color: var(--color-ink); }
.grp-tray__total { font-size: 14px; font-weight: 600; color: var(--color-ink); font-variant-numeric: tabular-nums; white-space: nowrap; }
.grp-tray__note { margin: 0 10px 6px; font-size: 12px; color: var(--color-muted); }
.grp-tray__rows { display: grid; divide-y: 1px solid rgba(0, 0, 0, .05); overflow: hidden; }
.is-danger-txt { color: var(--color-danger); }

.entry-card {
  display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 11px 14px;
  border-radius: 14px; background: var(--ku-tray); cursor: pointer;
  transition: background-color .14s ease, transform .14s var(--ease-kokonut);
}
.entry-card:hover { background: var(--ku-row-active); }
.entry-row {
  display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 14px;
  cursor: pointer; border-bottom: 1px solid rgba(0, 0, 0, .05);
  transition: background-color .14s ease;
}
.entry-row:last-child { border-bottom: 0; }
.entry-row:hover { background: var(--ku-row-hover); }
.entry-row.is-summary { background: rgba(91, 122, 74, .04); }

.entry-row__left { display: flex; align-items: center; gap: 10px; min-width: 0; flex: 1; }
.entry-row__cat {
  flex-shrink: 0; padding: 3px 9px; border-radius: 9999px; font-size: 12px; font-weight: 500;
  background: #ffffff; color: var(--color-text-secondary); box-shadow: 0 0 0 1px rgba(0, 0, 0, .07); white-space: nowrap;
}
.entry-row__cat.is-summary {
  background: transparent; border: 1px dashed rgba(0, 0, 0, .2); box-shadow: none; color: var(--color-muted);
}
.entry-row__text { min-width: 0; display: grid; gap: 2px; }
.entry-row__text strong { font-size: 13.5px; font-weight: 500; color: var(--color-ink); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.entry-row__text small { font-size: 12px; color: var(--color-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mini-flag { margin-left: 6px; padding: 1px 6px; border-radius: 6px; font-size: 10.5px; background: rgba(217, 119, 6, .12); color: #b45309; font-weight: 500; }

.entry-row__right { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.entry-row__amt { font-size: 14px; font-weight: 600; color: var(--color-ink); font-variant-numeric: tabular-nums; white-space: nowrap; }
.entry-row__amt.is-inc { color: #16a34a; }
.entry-row__amt.is-ref { color: #0284c7; }
.icon-btn-mini {
  width: 28px; height: 28px; border-radius: 9999px; display: inline-grid; place-items: center;
  color: var(--color-muted); transition: background-color .14s ease, color .14s ease;
}
.icon-btn-mini:hover { background: rgba(181, 51, 51, .1); color: var(--color-danger); }

.ledger-undo-wrap { position: fixed; left: 50%; bottom: 24px; transform: translateX(-50%); z-index: 60; width: min(440px, calc(100vw - 28px)); }

/* 弹窗内部表单 */
.modal-form { display: grid; gap: 14px; }
.modal-cols { display: grid; grid-template-columns: 270px minmax(0, 1fr); gap: 18px; align-items: start; }
.modal-cols__pad { display: grid; gap: 8px; }
.pad-hint { text-align: center; }
.cat-pick-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.link-btn { font-size: 12px; font-weight: 500; color: var(--color-accent-active); white-space: nowrap; }
.inline-add { display: flex; gap: 8px; margin-bottom: 6px; }
.cat-chips { display: flex; flex-wrap: wrap; gap: 6px; }
.cat-chip {
  display: inline-flex; align-items: center; gap: 5px; height: 28px; padding: 0 10px; border-radius: 9999px;
  font-size: 12.5px; background: var(--ku-tray); color: var(--color-text-secondary);
  transition: all .14s var(--ease-kokonut); white-space: nowrap;
}
.cat-chip i { width: 6px; height: 6px; border-radius: 9999px; }
.cat-chip.is-on { background: var(--color-ink); color: #ffffff; }

.sub-list { display: grid; gap: 7px; }
.sub-row { display: grid; grid-template-columns: 88px 104px minmax(0, 1fr) 28px; gap: 6px; align-items: center; }
.sub-amt, .sub-cat, .sub-title { min-height: 34px; padding: 5px 9px; font-size: 13px; }
.math-hint { margin: 4px 0 0; padding: 8px 11px; border-radius: 10px; background: var(--md-primary-container); color: var(--md-on-primary-container); font-size: 12.5px; }
.quick-days { display: flex; gap: 6px; flex-wrap: wrap; margin-top: -6px; }
.check-row { display: flex; flex-wrap: wrap; gap: 8px; }
.check-pill {
  display: inline-flex; align-items: center; gap: 6px; padding: 5px 10px; border-radius: 9999px;
  background: var(--ku-tray); font-size: 12.5px; color: var(--color-text-secondary); cursor: pointer;
}
.modal-foot { display: flex; justify-content: flex-end; gap: 8px; padding-top: 6px; border-top: 1px solid var(--ku-hairline); }

.budget-inline { display: flex; align-items: flex-end; gap: 8px; flex-wrap: wrap; }
.budget-sep { height: 1px; background: var(--ku-hairline); }
.budget-saved { display: grid; gap: 6px; }
.budget-saved__row {
  display: flex; align-items: center; justify-content: space-between; gap: 10px;
  padding: 8px 11px; border-radius: 10px; background: var(--ku-tray); font-size: 13px;
}
.budget-saved__right { display: flex; align-items: center; gap: 8px; font-variant-numeric: tabular-nums; }

@media (max-width: 1040px) {
  .kpi-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .bento-grid, .bento-grid--equal { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 767px) {
  .hide-xs { display: none; }
  .show-xs { display: inline-flex; }
  .cat-body { grid-template-columns: minmax(0, 1fr); }
  .modal-cols { grid-template-columns: minmax(0, 1fr); }
  .sub-row { grid-template-columns: 76px 94px minmax(0, 1fr) 28px; }
  .stream-search { width: 100%; }
  .stream-search input { width: 100%; }
  .cat-card, .cal-card, .stream-card { padding: 16px; }
  .entry-row { padding: 10px 10px; gap: 8px; }
  .entry-row__left { gap: 7px; }
  .entry-row__cat { padding: 2px 7px; font-size: 11px; }
  .entry-row__right { gap: 5px; }
  .grp-tray__head { padding: 6px 8px; }
}
</style>
