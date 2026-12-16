<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  api,
  ApiError,
  regenerateChat,
  sendChat,
  followChat,
  isLostStream,
  type ChatHandlers,
  type ModelPrice,
  type Attachment,
  type PersonaPreset,
  type Usage,
  type Conversation,
  type Message,
  type ModelView,
  type Thinking,
  type UsedMemory,
  type CharacterCard,
  type CharacterMemory,
  type ToolEvent,
  type LedgerEntry,
  type LedgerReceipt,
} from '../api'
import Icon from '../Icon.vue'
import AttachmentList from '../components/AttachmentList.vue'
import Modal from '../components/Modal.vue'
import ContextMeter from '../components/ContextMeter.vue'
import AiReasoning from '../components/AiReasoning.vue'
import AiTextLoading from '../components/AiTextLoading.vue'
import AiSuggestions, { type SuggestionChip } from '../components/AiSuggestions.vue'
import EffortGlyph from '../components/EffortGlyph.vue'
import ToolSteps from '../components/ToolSteps.vue'
import TaskCard from '../components/TaskCard.vue'
import LedgerReceiptCard, { type LedgerLiveCard, type LedgerLiveStep } from '../components/LedgerReceiptCard.vue'
import ThinkingSlider from '../components/ThinkingSlider.vue'
import ModelIcon from '../components/ModelIcon.vue'
import CosplayPicker from '../components/CosplayPicker.vue'
import TopBlur from '../components/TopBlur.vue'
import { shortName, vendorOf } from '../vendors'
import { splitBubbles } from '../bubbles'
import { dayKey, dayLabel, formatSize, shortWhen, timeOf } from '../format'
import { renderMarkdown } from '../markdown'
import { memoriesUnlocked } from '../memoryLock'
import Collapse from '../components/Collapse.vue'
import { session } from '../session'
import { activeConvId, openConvHandler, recentConvs, recentQuery, syncConvHandler } from '../sidebarState'
import { toast } from '../toast'
import { copyDiagnostics } from '../diag'

interface Item extends Message {
  memories?: UsedMemory[]
  streaming?: boolean
  error?: string
  // key 是本页面内稳定的标识：新消息先用临时 ID，保存后 id 会变，key 不变，避免重新渲染造成闪动。
  key?: number
  // fresh 表示本次新发出的消息，出现时带入场动画。
  fresh?: boolean
  // reconnecting 表示连接断了、回复还在服务器上生成，正在重新连接。
  reconnecting?: boolean
}

// Pending 是输入框中待发送的文件：选择后立即上传，发送消息时带上已上传的 ID。
interface Pending {
  key: number
  name: string
  size: number
  isImage: boolean
  preview?: string
  status: 'uploading' | 'done' | 'error'
  att?: Attachment
  error?: string
}

const route = useRoute()
const router = useRouter()

// 先用侧栏里已有的列表，读到最新的之前也不会是空的（免得侧栏闪一下）。
const convs = ref<Conversation[]>([...recentConvs.value])
const currentId = ref(0)
// 对话列表和正在看的对话同步给左侧栏。
watch(convs, (v) => (recentConvs.value = v), { deep: true })
watch(currentId, (v) => (activeConvId.value = v))

// copyDiag 复制这条失败回复的诊断信息。
function copyDiag(m: { id: number; model?: string; error?: string; created_at: string }) {
  copyDiagnostics({ 对话: currentId.value, 消息: m.id > 0 ? m.id : '（没有保存）', 模型: m.model, 时间: m.created_at, 错误: m.error || '这次没有回复成功' })
}

const copiedId = ref<number | null>(null)
let copyTimer: ReturnType<typeof setTimeout> | undefined
async function copyMessage(m: Item) {
  if (!m.content) return
  try {
    await navigator.clipboard.writeText(m.content)
    const id = uid(m)
    copiedId.value = id
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      if (copiedId.value === id) copiedId.value = null
    }, 1600)
    toast('已复制消息内容')
  } catch {
    toast('复制失败，请手动选中复制')
  }
}
const models = ref<ModelView[]>([])
const hasModel = ref(true)
const embeddingReady = ref(true)

const items = ref<Item[]>([])
const hasMore = ref(false)
const loadingMore = ref(false)
const loadError = ref('')
const input = ref('')
const sending = ref(false)
const scroller = ref<HTMLElement | null>(null)
const textarea = ref<HTMLTextAreaElement | null>(null)
const openMemories = ref<Set<number>>(new Set())
const drawer = ref(false)
const moreOpen = ref(false)
const renaming = ref(false)
const renameText = ref('')
const deleting = ref(false)
let controller: AbortController | null = null
// 回复在服务器上后台生成：切到别的对话时只是不再看它（detaching），回来再接上；只有点「停止」才会中断。
let detaching = false
// streamConv 是正在接收回复的对话。
let streamConv = 0
const pending = ref<Pending[]>([])
const fileInput = ref<HTMLInputElement | null>(null)
const dragging = ref(false)
let pendingSeq = 0
const usage = ref<Usage | null>(null)
const persona = ref<PersonaPreset | null>(null)
const showJump = ref(false)
const docAccept = 'image/jpeg,image/png,image/gif,image/webp,.pdf,.docx,.txt,.md,.markdown,.csv,.tsv,.json,.yaml,.yml,.xml,.html,.log,.py,.js,.ts,.go,.java,.c,.cpp,.h,.rs,.sh,.sql'
// 能运行代码时什么文件都能发（表格、压缩包等交给代码处理）。
const accept = computed(() => (session.meta?.uploads?.any_file ? '' : docAccept))
const uploading = computed(() => pending.value.some((p) => p.status === 'uploading'))
const readyFiles = computed(() => pending.value.filter((p) => p.status === 'done'))
// 文件空间用满后不能再上传任何文件。
const uploadBlocked = computed(() => !!usage.value?.full)
const canSend = computed(() => !!current.value && !uploading.value && (!!input.value.trim() || readyFiles.value.length > 0))

const name = computed(() => session.meta?.name ?? '布谷')
const isAdmin = computed(() => !!session.user?.is_admin)
// 临时对话不在对话列表里，单独放着；离开它（打开别的对话、关掉页面）时删除。
const tempConv = ref<Conversation | null>(null)
// 草稿对话：点「新对话」时只在网页上开一个空白对话（编号 DRAFT），发第一条消息时才真正建出来，
// 不聊就不会在列表里留下空对话（和 claude.ai 一样）。
const DRAFT = -1
const draftConv = ref<Conversation | null>(null)
const isDraft = computed(() => currentId.value === DRAFT && !!draftConv.value)
const current = computed(
  () =>
    convs.value.find((c) => c.id === currentId.value) ??
    (tempConv.value?.id === currentId.value ? tempConv.value : null) ??
    (currentId.value === DRAFT ? draftConv.value : null),
)
const isTemp = computed(() => !!current.value?.temporary)
// Cosplay 对话：AI 扮演一张角色卡。
const character = computed(() => current.value?.character ?? null)
const title = computed(() => (isTemp.value ? '临时对话' : current.value?.title || (character.value ? `和${character.value.name}聊天` : '新对话')))
// 回复的人叫什么：Cosplay 对话里是角色名。
const speaker = computed(() => character.value?.name ?? name.value)
const memoryLabels: Record<CharacterMemory, string> = { read: '能看记忆，不写记忆', off: '完全隔离', full: '和普通对话一样' }
const defaultModel = computed(() => models.value.find((m) => m.is_default) ?? models.value[0] ?? null)
// 对话实际使用的模型：未选择或已不可用时使用默认模型。
const activeModel = computed(() => {
  const id = current.value?.model_id
  return (id != null && models.value.find((m) => m.id === id)) || defaultModel.value
})
const thinkingOptions = computed<{ v: Thinking; l: string; d?: string }[]>(() => {
  switch (activeModel.value?.thinking_style) {
    case 'deepseek':
      // DeepSeek 只有 low / high / max 三档强度。
      return [
        { v: 'off', l: '关', d: '直接回答，最快' },
        { v: 'low', l: '低', d: '稍微想一想，速度和质量兼顾' },
        { v: 'medium', l: '高', d: '认真推敲，适合难一点的问题' },
        { v: 'high', l: '最高', d: '想得最久最细，回得最慢、用的 token 最多' },
      ]
    case 'model_switch':
      return [
        { v: 'off', l: '不思考', d: '直接回答，最快' },
        { v: 'medium', l: '深度思考', d: '换用推理模型，先想再答' },
      ]
    case 'reasoning_effort':
    case 'enable_thinking':
      return [
        { v: 'off', l: '关', d: '直接回答，最快' },
        { v: 'low', l: '低', d: '稍微想一想，速度和质量兼顾' },
        { v: 'medium', l: '中', d: '认真推敲，适合多数问题' },
        { v: 'high', l: '高', d: '想得最久最细，回得最慢、用的 token 最多' },
      ]
    default:
      return []
  }
})
const thinkingValue = computed(() => {
  const t = current.value?.thinking ?? 'off'
  // 「换用推理模型」只有开和关，任何等级都视为开。
  if (activeModel.value?.thinking_style === 'model_switch' && t !== 'off') return 'medium'
  return t
})
const thinkingLevelIndex = computed(() => {
  const idx = thinkingOptions.value.findIndex((x) => x.v === thinkingValue.value)
  return idx >= 0 ? idx : 0
})

// 在每天第一条消息前插入日期分隔条。
const rows = computed(() => {
  const out: ({ kind: 'day'; key: string; label: string } | { kind: 'msg'; item: Item })[] = []
  let last = ''
  for (const it of items.value) {
    const k = dayKey(it.created_at)
    if (k !== last) {
      out.push({ kind: 'day', key: `day-${k}`, label: dayLabel(it.created_at) })
      last = k
    }
    out.push({ kind: 'msg', item: it })
  }
  return out
})

function errText(e: unknown, fallback: string) {
  return e instanceof ApiError ? e.message : fallback
}

function nearBottom(): boolean {
  const el = scroller.value
  return !el || el.scrollHeight - el.scrollTop - el.clientHeight < 120
}

async function scrollToBottom(force = false, smooth = false) {
  if (!force && !nearBottom()) return
  await nextTick()
  const el = scroller.value
  if (!el) return
  if (smooth) el.scrollTo({ top: el.scrollHeight, behavior: 'smooth' })
  else el.scrollTop = el.scrollHeight
}

// 往上翻看时出现「回到最新」按钮。
function onScroll() {
  showJump.value = !nearBottom()
}

// taskIds 从工具记录里找出布谷提出的后台任务（start_task 的 detail 里带着任务编号），显示确认卡片。
function taskIds(tools?: ToolEvent[]): number[] {
  const out: number[] = []
  for (const t of tools ?? []) {
    if (t.name !== 'start_task' || t.status !== 'done' || !t.detail) continue
    try {
      const id = Number(JSON.parse(t.detail).task_id)
      if (id > 0 && !out.includes(id)) out.push(id)
    } catch {
      /* 不是任务 */
    }
  }
  return out
}

// ledgerCards 将同一条回复里相关的记账/拆分调用聚合成单张实时卡片，避免多次细分调用逐条弹出多张重复回执。
function parseReceiptDetail(t: ToolEvent): LedgerReceipt | null {
  if (t.status !== 'done' || !t.detail) return null
  try {
    const parsed = JSON.parse(t.detail) as { ledger_receipt?: LedgerReceipt }
    if (parsed?.ledger_receipt?.entries?.length) return parsed.ledger_receipt
  } catch {
    /* 不是记账回执 */
  }
  return null
}

function parseGroupIdHint(t: ToolEvent, receipt: LedgerReceipt | null): number | undefined {
  if (receipt?.group_id && receipt.group_id > 0) return receipt.group_id
  const m = t.input?.match(/#G(\d+)/)
  if (m) {
    const id = Number(m[1])
    if (id > 0) return id
  }
  return undefined
}

function ledgerCards(tools?: ToolEvent[]): LedgerLiveCard[] {
  const relevant = (tools ?? []).filter((t) => t.name === 'ledger_record' || t.name === 'ledger_split_summary')
  if (!relevant.length) return []

  interface Bucket {
    id: string
    groupId?: number
    hasCreate: boolean
    hasSplit: boolean
    steps: LedgerLiveStep[]
    latestGroupReceipt: LedgerReceipt | null
    standaloneMap: Map<number, LedgerEntry>
    standaloneAddedCents: number
    groupExtraMap: Map<number, LedgerEntry>
    groupExtraAddedCents: number
    standaloneStart?: string
    standaloneEnd?: string
  }

  const order: string[] = []
  const buckets = new Map<string, Bucket>()
  const ensure = (id: string, gid?: number): Bucket => {
    let b = buckets.get(id)
    if (!b) {
      b = {
        id,
        groupId: gid,
        hasCreate: false,
        hasSplit: false,
        steps: [],
        latestGroupReceipt: null,
        standaloneMap: new Map(),
        standaloneAddedCents: 0,
        groupExtraMap: new Map(),
        groupExtraAddedCents: 0,
      }
      buckets.set(id, b)
      order.push(id)
    } else if (gid && !b.groupId) {
      b.groupId = gid
    }
    return b
  }

  // 第一遍扫描已完成或带 #G 编号的工具，锁定已有汇总批次槽位。
  const parsedList = relevant.map((t) => {
    const rc = parseReceiptDetail(t)
    const gid = parseGroupIdHint(t, rc)
    return { t, rc, gid }
  })

  let lastGroupBucketId: string | null = null
  for (const { t, rc, gid } of parsedList) {
    let bucketId: string
    if (gid) {
      bucketId = `group:${gid}`
      lastGroupBucketId = bucketId
    } else if (t.name === 'ledger_split_summary') {
      // 运行中的细分工具还未携带 #G 编号时，优先并入最近的汇总批次卡片，避免临时多出第二张卡片。
      bucketId = lastGroupBucketId ?? (order[0] || 'pending')
    } else if (rc && !rc.group_id) {
      bucketId = 'standalone'
    } else {
      bucketId = order.length === 0 ? 'pending' : 'standalone'
    }

    // 若首个工具曾以 pending 占位，而在同一条消息中确定了批次或单笔归属，直接原地复用该槽位。
    if (bucketId !== 'pending' && buckets.has('pending') && !buckets.has(bucketId)) {
      const pending = buckets.get('pending')!
      buckets.delete('pending')
      pending.id = bucketId
      if (gid) pending.groupId = gid
      buckets.set(bucketId, pending)
      const pIdx = order.indexOf('pending')
      if (pIdx >= 0) order[pIdx] = bucketId
    }

    const b = ensure(bucketId, gid)
    if (t.name === 'ledger_record') b.hasCreate = true
    if (t.name === 'ledger_split_summary') b.hasSplit = true
    b.steps.push({
      id: t.id,
      name: t.name as 'ledger_record' | 'ledger_split_summary',
      label: t.label,
      status: t.status,
      input: t.input,
      summary: t.summary,
    })

    if (!rc) continue
    if (gid) {
      b.latestGroupReceipt = rc
      if (t.name === 'ledger_record') {
        for (const e of rc.entries) {
          if (!e.group_id && !b.groupExtraMap.has(e.id)) {
            b.groupExtraMap.set(e.id, e)
            b.groupExtraAddedCents += e.direction === 'refund' ? -e.amount_cents : e.amount_cents
          }
        }
      }
    } else {
      for (const e of rc.entries) {
        if (!b.standaloneMap.has(e.id)) {
          b.standaloneMap.set(e.id, e)
          b.standaloneAddedCents += e.direction === 'refund' ? -e.amount_cents : e.amount_cents
        }
      }
      if (!b.standaloneStart || rc.start_date < b.standaloneStart) b.standaloneStart = rc.start_date
      if (!b.standaloneEnd || rc.end_date > b.standaloneEnd) b.standaloneEnd = rc.end_date
    }
  }

  return order.map((id, idx) => {
    const b = buckets.get(id)!
    const running = b.steps.some((s) => s.status === 'running')
    const errorCount = b.steps.filter((s) => s.status === 'error').length
    const active = b.steps.find((s) => s.status === 'running') ?? b.steps[b.steps.length - 1]
    const currentStepLabel = active?.input?.replace(/^#G\d+\s*/, '').trim() || active?.label || ''

    let receipt: LedgerReceipt | null = null
    if (b.latestGroupReceipt) {
      const base = b.latestGroupReceipt
      const mergedEntries = [...base.entries]
      const seen = new Set(mergedEntries.map((e) => e.id))
      for (const ex of b.groupExtraMap.values()) {
        if (!seen.has(ex.id)) {
          mergedEntries.push(ex)
          seen.add(ex.id)
        }
      }
      receipt = {
        ...base,
        effective_total_cents: (base.effective_total_cents || base.reported_total_cents) + b.groupExtraAddedCents,
        entries: mergedEntries,
      }
    } else if (b.standaloneMap.size > 0) {
      const entries = [...b.standaloneMap.values()]
      receipt = {
        title: entries.length === 1 ? entries[0].title : `已记 ${entries.length} 笔收支`,
        direction: entries[0].direction,
        start_date: b.standaloneStart || entries[0].start_date,
        end_date: b.standaloneEnd || entries[0].end_date,
        reported_total_cents: 0,
        existing_deducted_cents: 0,
        remainder_cents: 0,
        total_added_cents: b.standaloneAddedCents,
        effective_total_cents: b.standaloneAddedCents,
        entries,
      }
    }

    return {
      key: `ledger-${idx}`,
      groupId: b.groupId,
      hasCreate: b.hasCreate,
      hasSplit: b.hasSplit,
      running,
      errorCount,
      currentStepLabel,
      receipt,
      steps: b.steps,
    }
  })
}

function uid(it: Item) {
  return it.key ?? it.id
}

async function refreshUsage() {
  if (!session.meta?.uploads) return
  try {
    usage.value = await api.usage()
  } catch {
    // 用量只用于提示，读取失败不影响聊天。
  }
}

async function loadSide() {
  const [c, m, me] = await Promise.all([api.conversations(), api.models(), api.me()])
  refreshUsage()
  api
    .presets()
    .then((r) => (persona.value = r.presets.find((p) => p.id === r.current) ?? null))
    .catch(() => {})
  convs.value = c.conversations
  models.value = m.models
  modelPrices.value = m.prices ?? null
  pricePeak.value = !!m.peak
  hasModel.value = me.has_model
  embeddingReady.value = me.embedding_ready
}

async function openConversation(id: number) {
  if (tempConv.value && tempConv.value.id !== id) discardTemp()
  if (id !== DRAFT) draftConv.value = null
  detach()
  currentId.value = id
  drawer.value = false
  items.value = []
  hasMore.value = false
  loadError.value = ''
  openMemories.value = new Set()
  // 临时对话不写进地址，刷新页面后不会再打开它。
  if (tempConv.value?.id === id) router.replace({ query: {} })
  else if (String(route.query.c ?? '') !== String(id)) router.replace({ query: { c: String(id) } })
  try {
    const r = await api.messages(id, 0, 50)
    if (currentId.value !== id) return
    items.value = r.messages
    hasMore.value = r.has_more
    // 先标成「正在生成」再渲染，免得闪一下「已中断」。
    if (r.generating) follow(id)
    await scrollToBottom(true)
  } catch (e) {
    loadError.value = errText(e, '加载失败')
  }
}

// 后台任务做完时结果消息是服务器直接写进对话的：没在生成回复时重新读一下最近的消息。
async function refreshMessages() {
  const id = currentId.value
  if (!id || id === DRAFT || items.value.some((it) => it.streaming)) return
  try {
    const r = await api.messages(id, 0, 50)
    if (currentId.value !== id || items.value.some((it) => it.streaming)) return
    items.value = r.messages
    hasMore.value = r.has_more
    await scrollToBottom(true)
  } catch {
    /* 下次打开再看 */
  }
}

async function loadInitial() {
  try {
    await loadSide()
  } catch (e) {
    loadError.value = errText(e, '加载失败')
    return
  }
  if (route.query.new) {
    await startNewFromSidebar()
    return
  }
  const wanted = Number(route.query.c)
  const target = convs.value.find((c) => c.id === wanted) ?? convs.value[0]
  if (target) await openConversation(target.id)
}

// 侧栏的「新对话」或从「记账」跳转复盘：跳到 /?new=… ，这里新建（或复用空的）对话并按需预填提示词。
async function startNewFromSidebar() {
  const promptText = typeof route.query.prompt === 'string' ? route.query.prompt : ''
  await newConversation()
  if (promptText) {
    input.value = promptText
    await nextTick()
    autoGrow()
  }
  textarea.value?.focus()
}
watch(
  () => [route.query.new, route.query.prompt],
  ([v], [old]) => {
    if (v && v !== old && convs.value.length) void startNewFromSidebar()
  },
)

async function loadMore() {
  if (!items.value.length || loadingMore.value) return
  loadingMore.value = true
  const el = scroller.value
  const prevHeight = el?.scrollHeight ?? 0
  try {
    const r = await api.messages(currentId.value, items.value[0].id, 50)
    items.value = [...r.messages, ...items.value]
    hasMore.value = r.has_more
    await nextTick()
    if (el) el.scrollTop = el.scrollHeight - prevHeight
  } catch (e) {
    loadError.value = errText(e, '加载失败')
  } finally {
    loadingMore.value = false
  }
}

async function newConversation() {
  // 当前对话还是空的就直接用它，避免堆出一串空对话。
  if (current.value && !isTemp.value && !current.value.character && !items.value.length) {
    drawer.value = false
    textarea.value?.focus()
    return
  }
  openDraft()
  await nextTick()
  textarea.value?.focus()
}

// openDraft 打开一个还没保存的空白对话，模型和思考等级沿用最近一段对话的设置。
function openDraft() {
  if (tempConv.value) discardTemp()
  detach()
  const recent = convs.value.find((c) => !c.channel) ?? convs.value[0]
  draftConv.value = {
    id: DRAFT, title: '', model_id: recent?.model_id ?? null, thinking: recent?.thinking ?? 'off',
    created_at: new Date().toISOString(), last_message_at: null,
  }
  currentId.value = DRAFT
  drawer.value = false
  items.value = []
  hasMore.value = false
  loadError.value = ''
  if (route.query.c || route.query.new || route.query.prompt) router.replace({ query: {} })
}

// saveDraft 发第一条消息前把草稿真正建出来，返回新对话的编号。
async function saveDraft(): Promise<number> {
  const d = draftConv.value!
  const c = await api.createConversation({
    model_id: d.model_id,
    thinking: d.thinking,
    ...(d.character ? { character_id: d.character.id, character_memory: d.character.memory } : {}),
  })
  convs.value = [c, ...convs.value]
  draftConv.value = null
  currentId.value = c.id
  router.replace({ query: { c: String(c.id) } })
  return c.id
}

function replaceConv(c: Conversation) {
  if (tempConv.value?.id === c.id) tempConv.value = c
  const i = convs.value.findIndex((x) => x.id === c.id)
  if (i >= 0) convs.value[i] = c
}

// Cosplay：选好角色卡后开一个草稿，发第一条消息时建出 Cosplay 对话。
const cosplayOpen = ref(false)
async function startCosplay(card: CharacterCard, memory: CharacterMemory) {
  cosplayOpen.value = false
  openDraft()
  draftConv.value!.character = { id: card.id, name: card.name, memory }
  await nextTick()
  textarea.value?.focus()
}

// startTemporary 开一段临时对话：不保存、不写记忆、不影响心情；默认也不参考记忆和心情。
async function startTemporary() {
  if (isTemp.value) {
    textarea.value?.focus()
    return
  }
  try {
    const c = await api.createConversation({ temporary: true, use_context: false })
    discardTemp()
    tempConv.value = c
    await openConversation(c.id)
    textarea.value?.focus()
  } catch (e) {
    toast(errText(e, '开临时对话失败'))
  }
}

// discardTemp 删掉临时对话（不等结果，失败了服务器也会定时清理）。
function discardTemp() {
  const t = tempConv.value
  if (!t) return
  tempConv.value = null
  api.discardConversation(t.id)
}

async function endTemporary() {
  if (!isTemp.value || sending.value) return
  if (items.value.length && !confirm('结束后这段临时对话会被删掉，确定吗？')) return
  discardTemp()
  if (convs.value.length) {
    await openConversation(convs.value[0].id)
    return
  }
  try {
    const c = await api.createConversation()
    convs.value = [c]
    await openConversation(c.id)
  } catch (e) {
    toast(errText(e, '新建对话失败'))
  }
}

function setUseContext(on: boolean) {
  patchCurrent({ use_context: on })
}

function onUnload() {
  if (tempConv.value) api.discardConversation(tempConv.value.id)
}

async function patchCurrent(patch: { title?: string; model_id?: number | null; thinking?: Thinking; use_context?: boolean; pinned?: boolean }) {
  if (!current.value) return
  // 草稿还没保存：先记在网页上，发第一条消息时一起带上。
  if (isDraft.value) {
    Object.assign(draftConv.value!, patch)
    return
  }
  try {
    replaceConv(await api.updateConversation(current.value.id, patch))
  } catch (e) {
    toast(errText(e, '修改失败'))
  }
}

async function togglePinCurrent() {
  if (!current.value || isTemp.value || isDraft.value) return
  const nextPinned = !current.value.pinned
  try {
    const updated = await api.updateConversation(current.value.id, { pinned: nextPinned })
    replaceConv(updated)
    toast(updated.pinned ? '已置顶对话' : '已取消置顶')
  } catch (e) {
    toast(errText(e, '置顶操作失败'))
  }
}

const pickerOpen = ref(false)
const pickerEl = ref<HTMLElement | null>(null)
const pickerSearch = ref<HTMLInputElement | null>(null)
const modelQuery = ref('')
const isMulti = computed(() => session.meta?.mode === 'multi')
// 计费开着时各公共模型现在的价格（元 / 百万 token）；没开计费时为 null。
const modelPrices = ref<Record<string, ModelPrice> | null>(null)
const pricePeak = ref(false)

// 左边栏：收藏（星标的模型，存在这个浏览器里）和各个供应商；中间列出选中那一栏的模型，搜索时搜全部。
const FAV_KEY = 'buugoo.favModels'
const favs = ref<number[]>([])
try {
  favs.value = (JSON.parse(localStorage.getItem(FAV_KEY) || '[]') as unknown[]).filter((x): x is number => typeof x === 'number')
} catch {
  favs.value = []
}
function toggleFav(id: number) {
  favs.value = favs.value.includes(id) ? favs.value.filter((x) => x !== id) : [...favs.value, id]
  try {
    localStorage.setItem(FAV_KEY, JSON.stringify(favs.value))
  } catch {
    /* 存不了就只在这次有效 */
  }
}
const railKey = ref('')
// 左边栏按模型厂商分（DeepSeek、Claude、智谱……，用厂商的 logo），认不出厂商的放「其他」；
// 点进一个厂商，按供应商分小组列出各家提供的这个厂商的模型。
type Section = { key: string; label: string; items: ModelView[] }
type VendorGroup = { key: string; label: string; icon: ModelView | null; sections: Section[] }
const vendorKey = (m: ModelView) => vendorOf(m.model, m.name)?.name ?? '其他'
function vendorGroupsOf(list: ModelView[]): VendorGroup[] {
  const out: VendorGroup[] = []
  for (const s of providerSections(list)) {
    for (const m of s.items) {
      const v = vendorKey(m)
      let g = out.find((x) => x.key === v)
      if (!g) out.push((g = { key: v, label: v, icon: v === '其他' ? null : m, sections: [] }))
      let sec = g.sections.find((x) => x.key === s.key)
      if (!sec) g.sections.push((sec = { key: s.key, label: s.label, items: [] }))
      sec.items.push(m)
    }
  }
  // 「其他」放最后。
  return out.sort((a, b) => Number(a.key === '其他') - Number(b.key === '其他'))
}
const vendorGroups = computed(() => vendorGroupsOf(models.value))
const railItems = computed(() => {
  const fav = models.value.filter((m) => favs.value.includes(m.id))
  const favGroup: VendorGroup[] = fav.length ? [{ key: 'fav', label: '收藏', icon: null, sections: providerSections(fav) }] : []
  return [...favGroup, ...vendorGroups.value]
})
// 搜索时按「厂商 · 供应商」列出全部结果；否则列选中那个厂商下面各供应商的模型。
const listGroups = computed<Section[]>(() => {
  if (modelQuery.value.trim()) {
    return vendorGroupsOf(modelGroups.value.flatMap((g) => g.items)).flatMap((v) =>
      v.sections.map((s) => ({ key: `${v.key}/${s.key}`, label: s.label ? `${v.label} · ${s.label}` : v.label, items: s.items })),
    )
  }
  const g = railItems.value.find((x) => x.key === railKey.value) ?? railItems.value[0]
  return g ? g.sections : []
})

watch(pickerOpen, async (v) => {
  if (!v) return
  modelQuery.value = ''
  // 默认停在现在这个模型所在的供应商（有收藏且模型在收藏里时停在收藏）。
  const cur = current.value?.model_id
  railKey.value =
    cur != null && favs.value.includes(cur)
      ? 'fav'
      : (vendorGroups.value.find((g) => g.sections.some((s) => s.items.some((m) => m.id === (cur ?? defaultModel.value?.id))))?.key ??
        railItems.value[0]?.key ??
        '')
  await nextTick()
  // 手机上不自动弹出键盘。
  if (window.matchMedia('(hover: hover)').matches) pickerSearch.value?.focus()
})

// 按搜索词过滤，再按「公共 / 我的」分组。
// providerSections 按供应商分组（像 OpenCode 那样）：公共的在前，自己添加的标上「我的」。
function providerSections(list: ModelView[]): Section[] {
  const groups: Section[] = []
  for (const m of list) {
    const mine = isMulti.value && m.scope === 'personal'
    const key = `${mine ? 'me' : 'pub'}:${m.provider_id || m.provider}`
    let g = groups.find((x) => x.key === key)
    if (!g) groups.push((g = { key, label: (mine ? '我的 · ' : '') + (m.provider || '其他'), items: [] }))
    g.items.push(m)
  }
  return groups.sort((a, b) => Number(a.key.startsWith('me')) - Number(b.key.startsWith('me')))
}
const modelGroups = computed(() => {
  const q = modelQuery.value.trim().toLowerCase()
  const groups = providerSections(models.value.filter((m) => !q || m.name.toLowerCase().includes(q) || m.model.toLowerCase().includes(q)))
  if (groups.length === 1 && !isMulti.value) groups[0].label = ''
  return groups
})
const modelCount = computed(() => modelGroups.value.reduce((n, g) => n + g.items.length, 0))

function yuanPrice(x?: number) {
  if (!x) return '0'
  return x >= 100 ? x.toFixed(0) : x >= 10 ? x.toFixed(1).replace(/\.0$/, '') : x.toFixed(2).replace(/\.?0+$/, '')
}

// modelPrice 返回模型旁边显示的价格（现在这个时段的）、时段标签和悬停说明。
function modelPrice(m: ModelView): { text: string; title: string; tag?: string } | null {
  if (m.scope === 'personal' && isMulti.value) return { text: '自己的 Key', title: '用你自己的 API Key，不扣余额' }
  if (!modelPrices.value) return null
  const p = modelPrices.value[String(m.id)]
  if (!p || (!p.input && !p.output)) return { text: '免费', title: '这个模型不扣余额' }
  const line = (x: { input?: number; cache_input?: number; output?: number }) =>
    `输入 ¥${yuanPrice(x.input)}，输出 ¥${yuanPrice(x.output)}${x.cache_input ? `，命中缓存 ¥${yuanPrice(x.cache_input)}` : ''}`
  if (p.off_peak) {
    const now = pricePeak.value ? p : p.off_peak
    return {
      text: `¥${yuanPrice(now.input)} / ${yuanPrice(now.output)}`,
      tag: pricePeak.value ? '高峰' : '空闲',
      title: `分时段计价，每百万 token\n高峰：${line(p)}\n空闲：${line(p.off_peak)}\n现在是${pricePeak.value ? '高峰' : '空闲'}时段`,
    }
  }
  return { text: `¥${yuanPrice(p.input)} / ${yuanPrice(p.output)}`, title: `每百万 token：${line(p)}` }
}

function setThinking(v: string) {
  if (v !== thinkingValue.value) patchCurrent({ thinking: v as Thinking })
}

function chooseModel(id: number | null) {
  patchCurrent({ model_id: id })
}

// 点击面板外部或按 Esc 时收起。
function onDocPointer(e: PointerEvent) {
  if (moreOpen.value && !(e.target as Element).closest?.('.more-menu')) moreOpen.value = false
  if (pickerOpen.value && pickerEl.value && !pickerEl.value.contains(e.target as Node)) pickerOpen.value = false
}
function onDocKey(e: KeyboardEvent) {
  if (e.key === 'Escape') pickerOpen.value = false
}
onMounted(() => {
  document.addEventListener('pointerdown', onDocPointer)
  document.addEventListener('keydown', onDocKey)
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocPointer)
  document.removeEventListener('keydown', onDocKey)
})

const thinkingLabel = computed(() => {
  if (!thinkingOptions.value.length) return ''
  const o = thinkingOptions.value.find((x) => x.v === thinkingValue.value)
  if (!o || o.v === 'off') return '不思考'
  return o.l.length === 1 || o.l === '最高' ? `思考${o.l}` : o.l
})

function modelTraits(m: ModelView) {
  const t: string[] = []
  if (m.thinking_style !== 'none') t.push('可思考')
  if (m.vision) t.push('看图')
  if (m.tools) t.push('工具')
  return t.join(' · ')
}

function startRename() {
  renameText.value = current.value?.title ?? ''
  renaming.value = true
}

async function saveRename() {
  await patchCurrent({ title: renameText.value })
  renaming.value = false
}

async function confirmDelete() {
  const id = currentId.value
  try {
    await api.deleteConversation(id)
    deleting.value = false
    convs.value = convs.value.filter((c) => c.id !== id)
    toast('对话已删除，聊过的事布谷仍然记得')
    if (convs.value.length) await openConversation(convs.value[0].id)
    else {
      const c = await api.createConversation()
      convs.value = [c]
      await openConversation(c.id)
    }
  } catch (e) {
    toast(errText(e, '删除失败'))
  }
}

function autoGrow() {
  const el = textarea.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.min(el.scrollHeight, 180)}px`
}

function maxFiles() {
  return session.meta?.uploads?.max_files ?? 8
}

async function addFiles(files: FileList | File[]) {
  const limits = session.meta?.uploads
  if (!limits) {
    toast('当前服务不支持上传文件')
    return
  }
  if (uploadBlocked.value) {
    toast('文件空间已经用满，去「文件」里删除一些不需要的文件后才能上传')
    return
  }
  for (const file of Array.from(files)) {
    if (pending.value.length >= maxFiles()) {
      toast(`一条消息最多带 ${maxFiles()} 个文件`)
      break
    }
    if (file.size > limits.max_file_bytes) {
      toast(`「${file.name}」太大了，单个文件不能超过 ${formatSize(limits.max_file_bytes)}`)
      continue
    }
    const isImage = file.type.startsWith('image/')
    pending.value.push({
      key: ++pendingSeq, name: file.name || '粘贴的图片', size: file.size, isImage, status: 'uploading',
      preview: isImage ? URL.createObjectURL(file) : undefined,
    })
    // 取回数组中的响应式代理，之后的修改才会更新界面。
    const p = pending.value[pending.value.length - 1]
    try {
      p.att = await api.uploadFile(file)
      p.status = 'done'
    } catch (e) {
      p.status = 'error'
      p.error = errText(e, '上传失败')
      toast(`「${p.name}」${p.error}`)
      if (e instanceof ApiError && e.code === 'quota_exceeded') refreshUsage()
    }
  }
}

function removePending(p: Pending) {
  pending.value = pending.value.filter((x) => x.key !== p.key)
  if (p.preview) URL.revokeObjectURL(p.preview)
  // 已上传但没发送的文件顺手删掉（不删也会在 24 小时后自动清理）。
  if (p.att) api.deleteUpload(p.att.id).catch(() => {})
}

function onPickFiles(e: Event) {
  const el = e.target as HTMLInputElement
  if (el.files?.length) addFiles(el.files)
  el.value = ''
}

function onPaste(e: ClipboardEvent) {
  const files = e.clipboardData?.files
  if (files && files.length) {
    e.preventDefault()
    addFiles(files)
  }
}

function onDrop(e: DragEvent) {
  dragging.value = false
  if (e.dataTransfer?.files.length) addFiles(e.dataTransfer.files)
}

async function send() {
  const content = input.value.trim()
  if (!canSend.value || sending.value || !current.value) return
  let convId = current.value.id
  if (isDraft.value) {
    try {
      convId = await saveDraft()
    } catch (e) {
      toast(errText(e, '新建对话失败'))
      return
    }
  }
  const files = readyFiles.value
  const attachments = files.map((p) => p.att!)
  const sentPending = pending.value
  sending.value = true
  input.value = ''
  pending.value = []
  await nextTick()
  autoGrow()

  const now = new Date().toISOString()
  const tmp = -Date.now()
  const userItem: Item = { id: tmp, key: tmp, fresh: true, role: 'user', content, attachments, status: 'complete', created_at: now }
  const reply: Item = {
    id: tmp - 1, key: tmp - 1, fresh: true, role: 'assistant', content: '', reasoning: '', tools: [], status: 'complete', created_at: now, streaming: true,
  }
  items.value.push(userItem, reply)
  const r = items.value[items.value.length - 1]
  await scrollToBottom(true, true)

  controller = new AbortController()
  streamConv = convId
  try {
    const final = await sendChat(
      convId,
      content,
      attachments.map((a) => a.id),
      replyHandlers(r, (d) => {
        Object.assign(items.value[items.value.length - 2], d.user_message, { attachments })
        replaceConv(d.conversation)
        for (const p of sentPending) if (p.preview) URL.revokeObjectURL(p.preview)
      }),
      controller.signal,
    )
    Object.assign(r, { ...final, memories: r.memories, tools: final.tools ?? r.tools })
  } catch (e) {
    if (lostOrDetached(e, r, convId)) {
      // 回复还在服务器上生成，回来时接上。
    } else if ((e as Error).name === 'AbortError') {
      r.status = 'interrupted'
    } else {
      r.status = 'error'
      r.error = errText(e, '这次没有发送成功')
      // 请求在开始推送前就失败（例如超出限额），用户消息并未保存，放回输入框。
      if (r.id < 0) {
        items.value.splice(items.value.length - 2, 1)
        input.value = content
        pending.value = sentPending
      }
    }
  } finally {
    r.streaming = false
    sending.value = false
    controller = null
    streamConv = 0
    scrollToBottom()
    // 上下文用量变了（可能刚压缩过，或者这一轮超过了阈值）。
    meter.value?.refresh()
    // 上传了文件或代码画了图，更新空间用量。
    if (attachments.length || r.tools?.some((t) => t.images?.length || t.files?.length)) refreshUsage()
    // 对话的最近时间与标题变了，重新排序。
    const c = convs.value.find((x) => x.id === convId)
    if (c) {
      c.last_message_at = new Date().toISOString()
      convs.value = [c, ...convs.value.filter((x) => x.id !== convId)]
    }
  }
}

// replyHandlers 把流式事件写进回复 r。
function replyHandlers(r: Item, onStart?: NonNullable<ChatHandlers['onStart']>): ChatHandlers {
  return {
    onStart: (d) => {
      r.id = d.assistant_message_id
      onStart?.(d)
    },
    onTool: (ev) => {
      const list = r.tools ?? (r.tools = [])
      const i = list.findIndex((x) => x.id === ev.id)
      if (i >= 0) list[i] = ev
      else list.push(ev)
      scrollToBottom()
    },
    onMemories: (m) => (r.memories = m),
    onReasoning: (t) => {
      // 思考过程默认折叠，想看时再点开。
      r.reasoning += t
      scrollToBottom()
    },
    onDelta: (t) => {
      r.content += t
      scrollToBottom()
    },
  }
}

// 最后一条是保存过的回复时可以重新生成。
const lastReply = computed(() => {
  const last = items.value[items.value.length - 1]
  return last && last.role === 'assistant' && last.id > 0 && !last.streaming ? last : null
})

// regenerate 重新生成最后一条回复：原来的回复换成新的。
async function regenerate() {
  const old = lastReply.value
  if (!old || sending.value || !current.value) return
  const convId = current.value.id
  sending.value = true
  const tmp = -Date.now()
  items.value.splice(items.value.length - 1, 1, {
    id: tmp, key: tmp, fresh: true, role: 'assistant', content: '', reasoning: '', tools: [], status: 'complete',
    created_at: new Date().toISOString(), streaming: true,
  })
  const r = items.value[items.value.length - 1]
  await scrollToBottom(true, true)
  controller = new AbortController()
  streamConv = convId
  try {
    const final = await regenerateChat(convId, replyHandlers(r), controller.signal)
    Object.assign(r, { ...final, memories: r.memories, tools: final.tools ?? r.tools })
  } catch (e) {
    if (lostOrDetached(e, r, convId)) {
      // 回复还在服务器上生成，回来时接上。
    } else if ((e as Error).name === 'AbortError') {
      r.status = 'interrupted'
    } else if (r.id < 0) {
      // 还没开始就失败了（例如超出限额），原来的回复还在。
      items.value.splice(items.value.indexOf(r), 1, old)
      toast(errText(e, '重新生成失败'))
    } else {
      r.status = 'error'
      r.error = errText(e, '这次没有回复成功')
    }
  } finally {
    r.streaming = false
    sending.value = false
    controller = null
    streamConv = 0
    scrollToBottom()
    meter.value?.refresh()
  }
}

// removeMessage 删除一条消息。
async function removeMessage(m: Item) {
  if (m.id < 0 || m.streaming || !current.value) return
  if (!confirm(`删除这条${m.role === 'user' ? '消息' : '回复'}？删除后${name.value}之后也看不到它了（已经记住的事不受影响）。`)) return
  try {
    await api.deleteMessage(current.value.id, m.id)
    items.value = items.value.filter((x) => x !== m)
    meter.value?.refresh()
  } catch (e) {
    toast(errText(e, '删除失败'))
  }
}

// stop 停止生成：让服务器中断，已经生成的部分会保存下来并通过流发回来；服务器没响应就直接断开。
async function stop() {
  const id = streamConv
  if (!id) return
  try {
    await api.stopReply(id)
  } catch {
    controller?.abort()
  }
}

// detach 不再看正在生成的回复（切到别的对话时），回复在服务器上照样生成完。
function detach() {
  if (!controller) return
  detaching = true
  controller.abort()
}

// lostOrDetached 处理「连接断了」和「切走了」：回复还在服务器上生成，不算失败。
function lostOrDetached(e: unknown, r: Item, convId: number) {
  if (detaching && (e as Error).name === 'AbortError') {
    detaching = false
    return true
  }
  if (r.id > 0 && isLostStream(e)) {
    r.reconnecting = true
    whenVisible(() => resume(convId))
    return true
  }
  return false
}

// resume 连接断了以后重新读这段对话、接上还在生成的回复；网络没恢复时每隔几秒再试，先显示的内容不清掉。
async function resume(convId: number) {
  for (let i = 0; i < 60; i++) {
    if (currentId.value !== convId || sending.value) return
    try {
      const r = await api.messages(convId, 0, 50)
      if (currentId.value !== convId || sending.value) return
      items.value = r.messages
      hasMore.value = r.has_more
      if (r.generating) follow(convId)
      await scrollToBottom(true)
      return
    } catch {
      await new Promise((ok) => setTimeout(ok, document.visibilityState === 'visible' ? 2000 : 5000))
    }
  }
}

// whenVisible 在页面回到前台后执行（手机切回来时网络可能还没恢复，稍等一下）。
function whenVisible(fn: () => void) {
  if (document.visibilityState === 'visible') {
    setTimeout(fn, 800)
    return
  }
  const on = () => {
    if (document.visibilityState !== 'visible') return
    document.removeEventListener('visibilitychange', on)
    setTimeout(fn, 800)
  }
  document.addEventListener('visibilitychange', on)
}

// follow 接上这段对话正在后台生成的回复：先显示已经生成的部分，再接着显示。
async function follow(convId: number) {
  if (sending.value || currentId.value !== convId) return
  const r = [...items.value].reverse().find((m) => m.role === 'assistant')
  if (!r) return
  Object.assign(r, { content: '', reasoning: '', tools: [], status: 'complete', error: undefined, streaming: true })
  sending.value = true
  controller = new AbortController()
  streamConv = convId
  try {
    const final = await followChat(convId, replyHandlers(r), controller.signal)
    if (final) Object.assign(r, { ...final, memories: r.memories, tools: final.tools ?? r.tools })
    else {
      // 刚好已经生成完了：重新读一遍。
      r.streaming = false
      sending.value = false
      controller = null
      streamConv = 0
      if (currentId.value === convId) await openConversation(convId)
      return
    }
  } catch (e) {
    if (!lostOrDetached(e, r, convId)) {
      if ((e as Error).name === 'AbortError') r.status = 'interrupted'
      else {
        r.status = 'error'
        r.error = errText(e, '这次没有回复成功')
      }
    }
  } finally {
    r.streaming = false
    sending.value = false
    controller = null
    streamConv = 0
    scrollToBottom()
    meter.value?.refresh()
  }
}

const composerFocused = ref(false)
const hoveredSuggestion = ref<SuggestionChip | null>(null)
const starterSuggestions = computed<SuggestionChip[]>(() => [
  { label: '聊聊今天的事', text: '今天发生了一件有意思的事，想跟你说说', icon: 'message', tint: 'accent' },
  { label: '记一条待办', text: '帮我记一条待办：', icon: 'clock', tint: 'sky' },
  { label: '梳理本周计划', text: '帮我把这周要做的事情分个优先级理一理', icon: 'note', tint: 'orange' },
  { label: '查一下记忆', text: '你还记得我之前提过的近况和偏好吗', icon: 'search', tint: 'violet' },
])

function onPickSuggestion(item: SuggestionChip) {
  hoveredSuggestion.value = null
  if (item.text.endsWith('：')) {
    input.value = item.text
    nextTick(() => {
      autoGrow()
      textarea.value?.focus()
    })
    return
  }
  input.value = item.text
  void send()
}

function onKeydown(e: KeyboardEvent) {
  if (e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && !input.value && isEmpty.value && !isTemp.value && !character.value && !sending.value) {
    const idx = Number(e.key) - 1
    if (idx >= 0 && idx < starterSuggestions.value.length) {
      e.preventDefault()
      onPickSuggestion(starterSuggestions.value[idx]!)
      return
    }
  }
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    send()
  }
}

// 上下文用量环：超过阈值后，下一条消息会先压缩，等待时提示一下。
const meter = ref<InstanceType<typeof ContextMeter> | null>(null)
const compactPending = ref(false)

// 代码生成的图片显示在回复正文下方，发给用户的文件显示为可以下载的文件。
function toolImages(m: Item): Attachment[] {
  return m.tools?.flatMap((t) => t.images ?? []) ?? []
}
function toolFiles(m: Item): Attachment[] {
  return m.tools?.flatMap((t) => t.files ?? []) ?? []
}
const channelLabels: Record<string, string> = { weixin: '微信', qq: 'QQ', telegram: 'Telegram' }
// 对话列表分两类：网页上的普通聊天，和微信、QQ、Telegram 里的外部聊天（每个聊天软件一段对话）。
// 侧栏「搜索」里输入的词筛选对话。
const shownConvs = computed(() => {
  const q = recentQuery.value.trim().toLowerCase()
  return q ? convs.value.filter((c) => (c.title || '新对话').toLowerCase().includes(q)) : convs.value
})
const convSections = computed(() => [
  { key: 'web', label: '普通聊天', items: shownConvs.value.filter((c) => !c.channel) },
  { key: 'ext', label: '外部聊天', items: shownConvs.value.filter((c) => !!c.channel) },
])

// 空对话时的问候（参考 claude.ai：问候和输入框一起放在页面中间）。
const greeting = computed(() => {
  const h = new Date().getHours()
  const part = h < 5 ? '夜深了' : h < 11 ? '早上好' : h < 13 ? '中午好' : h < 18 ? '下午好' : '晚上好'
  const who = session.user?.display_name || session.user?.username || ''
  return who ? `${part}，${who}` : part
})
const isEmpty = computed(() => !items.value.length && !loadError.value && !!current.value)

function toggle(_which: 'memories', id: number) {
  // id 是 uid(item)
  const set = openMemories
  const wasAtBottom = nearBottom()
  const s = new Set(set.value)
  if (s.has(id)) s.delete(id)
  else s.add(id)
  set.value = s
  if (wasAtBottom) scrollToBottom(true)
}


watch(
  () => route.query.c,
  (c) => {
    const id = Number(c)
    if (id && id !== currentId.value && convs.value.some((x) => x.id === id)) openConversation(id)
  },
)

// 在微信/QQ 里聊的会出现新的对话、对话顺序也会变：定期刷新对话列表（保留本地的改动，例如还没发消息的新对话）。
async function refreshConvs() {
  if (sending.value || document.visibilityState !== 'visible') return
  try {
    const r = await api.conversations()
    if (sending.value) return
    const known = new Set(r.conversations.map((c) => c.id))
    const local = convs.value.filter((c) => !known.has(c.id))
    const next = [...local, ...r.conversations]
    const changed = next.length !== convs.value.length || next.some((c, i) => {
      const o = convs.value[i]
      return !o || o.id !== c.id || o.title !== c.title || o.last_message_at !== c.last_message_at || !!o.pinned !== !!c.pinned || o.pinned_at !== c.pinned_at
    })
    if (changed) convs.value = next
  } catch {
    // 下次再试。
  }
}

// 布谷可能主动发来消息（提醒、定时任务、主动关心，或在微信/QQ 里聊的）：页面可见时定期检查当前对话有没有新消息。
let pollTimer: ReturnType<typeof setInterval> | undefined
async function checkNew() {
  refreshConvs()
  const id = currentId.value
  if (id <= 0 || sending.value || document.visibilityState !== 'visible') return
  try {
    const { latest_id } = await api.latestMessage(id)
    const known = items.value.reduce((m, it) => Math.max(m, it.id), 0)
    if (latest_id <= known || currentId.value !== id || sending.value) return
    const r = await api.messages(id, 0, 50)
    if (currentId.value !== id || sending.value) return
    const fresh = r.messages.filter((m) => m.id > known).map((m) => ({ ...m, fresh: true }))
    if (!fresh.length) return
    const wasAtBottom = nearBottom()
    items.value = [...items.value, ...fresh]
    if (wasAtBottom) scrollToBottom(true, true)
    meter.value?.refresh()
    const c = convs.value.find((x) => x.id === id)
    if (c) {
      c.last_message_at = fresh[fresh.length - 1].created_at
      convs.value = [c, ...convs.value.filter((x) => x.id !== id)]
    }
  } catch {
    // 只是检查新消息，失败了下次再试。
  }
}
function onVisible() {
  if (document.visibilityState === 'visible') checkNew()
}
onMounted(() => {
  openConvHandler.fn = (id) => openConversation(id)
  syncConvHandler.fn = (c) => replaceConv(c)
  loadInitial()
  pollTimer = setInterval(checkNew, 20000)
  document.addEventListener('visibilitychange', onVisible)
  window.addEventListener('focus', checkNew)
  window.addEventListener('pagehide', onUnload)
})
onBeforeUnmount(() => {
  clearInterval(pollTimer)
  clearTimeout(copyTimer)
  document.removeEventListener('visibilitychange', onVisible)
  window.removeEventListener('focus', checkNew)
  window.removeEventListener('pagehide', onUnload)
  openConvHandler.fn = null
  syncConvHandler.fn = null
  activeConvId.value = 0
  // 去了别的页面：临时对话也就结束了。
  discardTemp()
})
</script>

<template>
  <div class="chat-shell">
    <Transition name="fade">
      <div v-if="drawer" class="drawer-backdrop" @click="drawer = false" />
    </Transition>
    <aside class="sidebar is-merged" aria-label="对话列表">
      <div class="sidebar__head">
        <span class="eyebrow">对话</span>
        <button class="btn" @click="newConversation">
          <Icon name="plus" :size="16" />新对话
        </button>
      </div>
      <nav class="sidebar__list" aria-label="对话">
        <template v-for="sec in convSections" :key="sec.key">
          <p v-if="sec.items.length || sec.key === 'web'" class="conv-sec">{{ sec.label }}</p>
          <TransitionGroup tag="div" name="list" class="category-filter-list">
            <button
              v-for="c in sec.items"
              :key="c.id"
              class="category-filter"
              :class="{ 'is-active': c.id === currentId }"
              @click="openConversation(c.id)"
            >
              <span><i v-if="c.channel" class="src-tag" :class="`src-tag--${c.channel}`">{{ channelLabels[c.channel] }}</i>{{ c.title || (c.channel ? `${channelLabels[c.channel]}里的聊天` : '新对话') }}</span>
              <small>{{ shortWhen(c.last_message_at ?? c.created_at) }}</small>
            </button>
          </TransitionGroup>
          <p v-if="sec.key === 'web' && !sec.items.length" class="caption conv-empty">{{ recentQuery ? '没有找到' : '还没有网页上的对话' }}</p>
        </template>
      </nav>
      <p class="caption sidebar__foot">每段对话各自独立，但{{ name }}记得的事在所有对话里都通用。</p>
    </aside>

    <main class="main chat" :class="{ 'is-empty': isEmpty }">
      <header class="topbar chat__top">
        <TopBlur />
        <div class="topbar__titles">
          <h1 v-if="!isEmpty || isTemp || character" class="conv-title">{{ title }}</h1>
        </div>
        <div v-if="current" class="topbar__actions">
          <div v-if="isTemp" class="glass-group" role="toolbar" aria-label="临时对话">
            <button
              type="button"
              class="glass-group__item"
              :disabled="sending"
              title="结束并删除这段临时对话"
              @click="endTemporary"
            >
              结束<span class="hide-sm">临时对话</span>
            </button>
          </div>
          <template v-else>
            <div class="glass-group" role="toolbar" aria-label="对话模式与上下文">
              <span v-if="currentId > 0" v-show="!isEmpty" class="meter-wrap">
                <ContextMeter ref="meter" grouped :conversation-id="currentId" :busy="sending" @status="(s) => (compactPending = !!s?.pending)" />
              </span>
              <span v-if="currentId > 0 && !isEmpty" class="glass-group__sep" aria-hidden="true" />
              <button
                type="button"
                class="glass-group__item"
                aria-label="开 Cosplay 对话"
                title="Cosplay：选一张角色卡，让 AI 扮演它"
                :class="{ 'is-on': !!character }"
                @click="cosplayOpen = true"
              >
                <Icon name="mask" :size="15" />
                <span class="top-pill__label">Cosplay</span>
              </button>
              <span class="glass-group__sep" aria-hidden="true" />
              <button
                type="button"
                class="glass-group__item"
                aria-label="开临时对话"
                title="临时对话：不保存聊天记录，不写进记忆、不影响心情"
                @click="startTemporary"
              >
                <Icon name="ghost" :size="15" />
                <span class="top-pill__label">临时对话</span>
              </button>
            </div>
            <template v-if="!isEmpty">
              <div class="glass-group wide-only" role="toolbar" aria-label="对话操作">
                <button
                  type="button"
                  class="glass-group__item glass-group__item--icon"
                  :class="{ 'is-on': !!current?.pinned }"
                  :aria-label="current?.pinned ? '取消置顶' : '置顶对话'"
                  :title="current?.pinned ? '取消置顶' : '置顶对话'"
                  @click="togglePinCurrent"
                >
                  <Icon name="pin" :size="15" />
                </button>
                <span class="glass-group__sep" aria-hidden="true" />
                <button
                  type="button"
                  class="glass-group__item glass-group__item--icon"
                  aria-label="重命名对话"
                  title="重命名"
                  @click="startRename"
                >
                  <Icon name="edit" :size="15" />
                </button>
                <span class="glass-group__sep" aria-hidden="true" />
                <button
                  type="button"
                  class="glass-group__item glass-group__item--icon is-danger"
                  aria-label="删除对话"
                  title="删除"
                  :disabled="sending"
                  @click="deleting = true"
                >
                  <Icon name="trash" :size="15" />
                </button>
              </div>
              <!-- 手机上置顶、重命名和删除收进「⋯」，给标题留地方 -->
              <div class="more-menu narrow-only">
                <div class="glass-group">
                  <button
                    type="button"
                    class="glass-group__item glass-group__item--icon"
                    aria-label="更多操作"
                    :aria-expanded="moreOpen"
                    @click="moreOpen = !moreOpen"
                  >
                    <Icon name="more" :size="16" />
                  </button>
                </div>
                <Transition name="pop">
                  <div v-if="moreOpen" class="more-menu__panel" role="menu" @click="moreOpen = false">
                    <button type="button" role="menuitem" @click="togglePinCurrent"><Icon name="pin" :size="16" />{{ current?.pinned ? '取消置顶' : '置顶对话' }}</button>
                    <button type="button" role="menuitem" @click="startRename"><Icon name="edit" :size="16" />重命名</button>
                    <button type="button" role="menuitem" class="is-danger" :disabled="sending" @click="deleting = true"><Icon name="trash" :size="16" />删除对话</button>
                  </div>
                </Transition>
              </div>
            </template>
          </template>
        </div>
      </header>

      <div ref="scroller" class="scroller" @scroll.passive="onScroll">
        <div class="thread">
          <p v-if="!hasModel" class="form-flash">
            还没有可用的聊天模型。去 <RouterLink to="/settings#models" class="link">设置 → 模型</RouterLink> 添加一个，就可以开始聊天了。
          </p>
          <p v-else-if="!embeddingReady" class="form-flash">
            <template v-if="isAdmin">
              还没有配置向量模型，{{ name }}暂时记不住聊过的事。去 <RouterLink to="/settings#embedding" class="link">设置 → 向量模型</RouterLink> 配置。
            </template>
            <template v-else>记忆功能暂时不可用，{{ name }}这段时间记不住聊过的事。</template>
          </p>
          <p v-if="loadError" class="form-flash form-flash--error">{{ loadError }}</p>

          <div v-if="hasMore" class="more">
            <button class="btn btn-ghost" :disabled="loadingMore" @click="loadMore">
              {{ loadingMore ? '正在加载' : '加载更早的消息' }}
            </button>
          </div>

          <Transition name="fade">
            <div v-if="!items.length && !loadError && isTemp" key="temp" class="empty empty--temp">
              <span class="empty__icon"><Icon name="ghost" :size="26" /></span>
              <h2>临时对话</h2>
              <p class="muted">这里聊的不会保存，不会写进{{ name }}的记忆，也不会影响它的心情。点「结束」或离开这个页面就删掉。</p>
            </div>
            <div v-else-if="!items.length && !loadError && character" key="cosplay" class="empty empty--temp empty--cosplay">
              <span class="empty__icon"><Icon name="mask" :size="26" /></span>
              <h2>{{ character.name }}</h2>
              <p class="muted">Cosplay 对话 · {{ memoryLabels[character.memory] }}。这段对话里{{ name }}会扮演这个角色，说第一句话就开始吧。</p>
              <button v-if="isDraft" type="button" class="btn btn-sm" @click="cosplayOpen = true">换一个角色</button>
            </div>
            <div v-else-if="!items.length && !loadError && current" key="normal" class="empty">
              <h2 class="greet"><img src="/logo.png" alt="" class="greet__logo" />{{ greeting }}</h2>
              <RouterLink v-if="persona" to="/settings#persona" class="persona-chip" title="换一种性格">
                <Icon name="sparkle" :size="14" />
                <span>现在的性格：{{ persona.label === '默认' ? '默认' : persona.label }}</span>
                <span class="persona-chip__go">换一个</span>
              </RouterLink>
              <AiSuggestions
                :items="starterSuggestions"
                :composer-focused="composerFocused"
                :disabled="sending"
                class="empty__sugg"
                @hover="(s) => (hoveredSuggestion = s)"
                @pick="onPickSuggestion"
              />
            </div>
          </Transition>

          <template v-for="row in rows" :key="row.kind === 'day' ? row.key : uid(row.item)">
            <div v-if="row.kind === 'day'" class="day"><span>{{ row.label }}</span></div>
            <article v-else class="msg" :class="[row.item.role, { 'is-fresh': row.item.fresh }]">
              <AiReasoning
                v-if="row.item.reasoning"
                :text="row.item.reasoning"
                :streaming="row.item.streaming && !row.item.content"
              />
              <ToolSteps v-if="row.item.tools?.length" :steps="row.item.tools" />
              <TaskCard v-for="tid in taskIds(row.item.tools)" :key="tid" :task-id="tid" @finished="refreshMessages" />
              <LedgerReceiptCard v-for="lc in ledgerCards(row.item.tools)" :key="lc.key" :card="lc" />
              <AttachmentList v-if="row.item.attachments?.length" :items="row.item.attachments" align="end" />
              <div v-if="row.item.role === 'assistant'" class="bubbles">
                <div
                  v-for="(b, i) in row.item.content ? splitBubbles(row.item.content) : []"
                  :key="i"
                  class="bubble bubble--bot md"
                  v-html="renderMarkdown(b)"
                />
              </div>
              <div v-else-if="row.item.content" class="bubble">{{ row.item.content }}</div>
              <AttachmentList v-if="toolImages(row.item).length" :items="toolImages(row.item)" size="large" />
              <AttachmentList v-if="toolFiles(row.item).length" :items="toolFiles(row.item)" />
              <AiTextLoading
                v-if="row.item.streaming && !row.item.content && !row.item.tools?.some((t) => t.status === 'running')"
                compact
                :texts="compactPending ? ['先整理一下之前聊的', '压缩早先对话要点'] : row.item.reasoning ? ['还在接着想', '马上组织回复'] : ['正在组织语言', '检索上下文记忆', '推敲回复措辞']"
                :label="compactPending ? '正在整理上下文' : row.item.reasoning ? '正在思考' : '正在回复'"
              />
              <div class="meta">
                <span>{{ timeOf(row.item.created_at) }}</span>
                <span v-if="row.item.role === 'assistant' && row.item.model && !row.item.streaming">· {{ row.item.model }}</span>
                <span v-if="row.item.reconnecting" class="reconnecting">· 连接断了，回复还在生成，正在重新连接…</span>
                <span v-else-if="row.item.status === 'interrupted'">· 已停止</span>
                <span v-if="row.item.status === 'error'" class="err">· {{ row.item.error || '这次没有回复成功' }}</span>
                <button v-if="row.item.status === 'error'" type="button" class="chip-note diag" @click="copyDiag(row.item)">复制诊断信息</button>
                <span v-if="row.item.id > 0 && !row.item.streaming" class="msg-actions">
                  <button
                    v-if="row.item.content"
                    type="button"
                    class="msg-action"
                    :class="{ 'is-copied': copiedId === uid(row.item) }"
                    title="复制"
                    aria-label="复制这条消息"
                    @click="copyMessage(row.item)"
                  >
                    <Icon v-if="copiedId === uid(row.item)" name="check" :size="13" />
                    <svg v-else width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                      <rect x="9" y="9" width="11" height="11" rx="2" />
                      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                    </svg>
                    <span>{{ copiedId === uid(row.item) ? '已复制' : '复制' }}</span>
                  </button>
                  <button
                    v-if="row.item === lastReply"
                    type="button"
                    class="msg-action"
                    :disabled="sending"
                    title="重新生成这条回复"
                    aria-label="重新生成这条回复"
                    @click="regenerate"
                  >
                    <Icon name="refresh" :size="13" />
                    <span>重新生成</span>
                  </button>
                  <button type="button" class="msg-action msg-action--danger" :disabled="sending" title="删除" :aria-label="row.item.role === 'user' ? '删除这条消息' : '删除这条回复'" @click="removeMessage(row.item)">
                    <Icon name="trash" :size="13" />
                    <span>删除</span>
                  </button>
                </span>
                <button
                  v-if="memoriesUnlocked && row.item.memories?.length"
                  class="chip-note recall-toggle"
                  :aria-expanded="openMemories.has(uid(row.item))"
                  @click="toggle('memories', uid(row.item))"
                >
                  想起了 {{ row.item.memories.length }} 件事
                </button>
              </div>
              <Collapse v-if="memoriesUnlocked && row.item.memories?.length" :open="openMemories.has(uid(row.item))">
                <ul class="recalled">
                  <li v-for="m in row.item.memories" :key="m.id">
                    <span class="badge-pill">{{ m.source === 'stated' ? '你说过' : '推测' }}</span>
                    <span>{{ m.content }}</span>
                  </li>
                </ul>
              </Collapse>
            </article>
          </template>
        </div>
      </div>

      <div class="jump-wrap">
        <Transition name="pop">
          <button v-if="showJump && items.length" type="button" class="jump" aria-label="回到最新消息" @click="scrollToBottom(true, true)">
            <Icon name="chevron" :size="16" class="jump__icon" />{{ sending ? '正在回复' : '回到最新' }}
          </button>
        </Transition>
      </div>

      <form
        class="composer"
        :class="{ 'is-dragging': dragging }"
        @submit.prevent="send"
        @dragover.prevent="dragging = true"
        @dragleave.self="dragging = false"
        @drop.prevent="onDrop"
      >
        <Transition name="fade">
          <p v-if="uploadBlocked" class="quota-note">
            <Icon name="folder" :size="15" />
            <span>文件空间已经用满，暂时不能上传文件。</span>
            <RouterLink to="/files" class="link">去清理</RouterLink>
          </p>
        </Transition>
        <TransitionGroup v-if="pending.length" tag="div" name="list" class="pending">
          <div v-for="p in pending" :key="p.key" class="pending__item" :class="`is-${p.status}`" :title="p.error || p.name">
            <img v-if="p.preview" :src="p.preview" :alt="p.name" class="pending__thumb" />
            <span v-else class="pending__file">
              <span class="pending__ico" aria-hidden="true"><Icon name="file" :size="14" /></span>
              <span class="pending__meta">
                <b>{{ p.name }}</b>
                <small>{{ p.status === 'uploading' ? '正在上传…' : p.status === 'error' ? '上传失败' : formatSize(p.size) }}</small>
              </span>
            </span>
            <span class="pending__badge" :class="`is-${p.status}`" aria-hidden="true">
              <svg v-if="p.status === 'uploading'" class="pending__ring" width="14" height="14" viewBox="0 0 16 16" fill="none">
                <circle cx="8" cy="8" r="6" stroke="currentColor" stroke-opacity=".22" stroke-width="2" />
                <path d="M8 2a6 6 0 0 1 6 6" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
              </svg>
              <svg v-else-if="p.status === 'done'" class="ku-draw-check" width="13" height="13" viewBox="0 0 16 16" fill="none">
                <path d="M3.5 8.5 6.5 11.5 12.5 4.5" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" pathLength="1" />
              </svg>
              <span v-else class="pending__errdot" />
            </span>
            <span v-if="p.status === 'uploading'" class="pending__bar" aria-hidden="true"><i /></span>
            <button type="button" class="pending__remove" :aria-label="`移除 ${p.name}`" @click="removePending(p)"><Icon name="x" :size="11" /></button>
          </div>
        </TransitionGroup>
        <Transition name="fade">
          <div v-if="isTemp" class="temp-bar">
            <span class="temp-bar__label"><Icon name="ghost" :size="15" />临时对话 · 不保存、不写记忆</span>
            <label class="temp-switch" :title="`打开后${name}会参考已有的记忆和现在的心情来聊，但不会改变它们`">
              <input type="checkbox" :checked="!!current?.use_context" :disabled="sending" @change="setUseContext(($event.target as HTMLInputElement).checked)" />
              <span class="temp-switch__track" aria-hidden="true"><span /></span>
              <span>参考记忆和心情</span>
            </label>
          </div>
        </Transition>
        <Transition name="fade">
          <div v-if="character && !isEmpty" class="temp-bar cos-bar">
            <span class="temp-bar__label"><Icon name="mask" :size="15" />Cosplay · {{ character.name }}</span>
            <span class="caption">{{ memoryLabels[character.memory] }}</span>
          </div>
        </Transition>
        <div class="composer__box" :class="{ 'is-temp': isTemp }">
          <div class="composer__input-wrap">
            <textarea
              ref="textarea"
              v-model="input"
              class="composer__input"
              rows="1"
              :placeholder="hoveredSuggestion && !input && isEmpty ? '' : (isTemp ? '临时对话，聊完就删' : `和${speaker}说点什么`)"
              aria-label="消息"
              maxlength="4000"
              @focus="composerFocused = true"
              @blur="composerFocused = false"
              @input="autoGrow"
              @keydown="onKeydown"
              @paste="onPaste"
            />
            <Transition name="ghost-clip">
              <span v-if="hoveredSuggestion && !input && isEmpty" :key="hoveredSuggestion.text" class="composer__ghost" aria-hidden="true">
                {{ hoveredSuggestion.text }}
              </span>
            </Transition>
          </div>
          <div class="composer__bar">
            <button
              v-if="session.meta?.uploads"
              type="button"
              class="composer__attach"
              aria-label="添加图片或文件"
              :title="uploadBlocked ? '文件空间已满，暂时不能上传' : '添加图片或文件（也可以粘贴或拖进来）'"
              :disabled="sending || uploadBlocked"
              @click="fileInput?.click()"
            >
              <Icon name="clip" :size="17" />
            </button>
            <input ref="fileInput" type="file" multiple :accept="accept" hidden @change="onPickFiles" />
            <div v-if="models.length" ref="pickerEl" class="picker">
              <button
                type="button"
                class="picker__chip"
                :aria-expanded="pickerOpen"
                aria-label="选择模型与思考等级"
                :disabled="sending"
                @click="pickerOpen = !pickerOpen"
              >
                <ModelIcon v-if="activeModel" :model="activeModel.model" :name="activeModel.name" :size="15" />
                <span class="picker__model">{{ activeModel ? shortName(activeModel.name) : '默认模型' }}</span>
                <EffortGlyph v-if="thinkingOptions.length" :count="thinkingOptions.length" :level="thinkingLevelIndex" />
                <span v-if="thinkingLabel" class="picker__think">{{ thinkingLabel }}</span>
                <Icon name="chevron" :size="12" class="picker__chev" :class="{ 'is-open': pickerOpen }" />
              </button>
              <Transition name="pop">
              <div v-if="pickerOpen" class="picker__panel" :class="{ 'has-think': thinkingOptions.length }" role="dialog" aria-label="模型与思考等级">
                <nav v-if="railItems.length > 1" class="picker__rail" aria-label="供应商">
                  <button
                    v-for="g in railItems"
                    :key="g.key"
                    type="button"
                    class="picker__rail-btn"
                    :class="{ 'is-active': !modelQuery.trim() && (railKey || railItems[0]?.key) === g.key }"
                    :title="g.label"
                    :aria-label="g.label"
                    @click="railKey = g.key; modelQuery = ''"
                  >
                    <Icon v-if="g.key === 'fav'" name="star" :size="18" />
                    <ModelIcon v-else-if="g.icon" :model="g.icon.model" :name="g.icon.name" :size="22" />
                    <Icon v-else name="grid" :size="18" />
                    <span class="picker__rail-name">{{ g.label }}</span>
                  </button>
                </nav>
                <div class="picker__main">
                  <div class="picker__search">
                    <Icon name="search" :size="15" />
                    <input ref="pickerSearch" v-model="modelQuery" type="search" placeholder="搜索模型" aria-label="搜索模型" />
                  </div>
                  <div class="picker__list">
                    <button
                      v-if="!modelQuery.trim()"
                      type="button"
                      class="picker__opt"
                      :class="{ 'is-active': current?.model_id == null }"
                      @click="chooseModel(null)"
                    >
                      <span class="picker__opt-icon picker__opt-auto"><Icon name="sparkle" :size="14" /></span>
                      <span class="picker__opt-main">
                        <span class="picker__opt-name">默认模型</span>
                        <svg v-if="current?.model_id == null" class="picker__check ku-draw-check" width="15" height="15" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                          <path d="M3.5 8.5 6.5 11.5 12.5 4.5" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" pathLength="1" />
                        </svg>
                      </span>
                      <small v-if="defaultModel">跟随设置里的默认：{{ shortName(defaultModel.name) }}</small>
                    </button>
                    <template v-for="g in listGroups" :key="g.key">
                      <p v-if="g.label" class="picker__group">{{ g.label }}</p>
                      <div
                        v-for="m in g.items"
                        :key="m.id"
                        role="button"
                        tabindex="0"
                        class="picker__opt"
                        :class="{ 'is-active': current?.model_id === m.id }"
                        @click="chooseModel(m.id)"
                        @keydown.enter.prevent="chooseModel(m.id)"
                      >
                        <ModelIcon :model="m.model" :name="m.name" :size="20" class="picker__opt-icon" />
                        <span class="picker__opt-main">
                          <span class="picker__opt-name" :title="m.name">{{ shortName(m.name) }}</span>
                          <button
                            type="button"
                            class="picker__fav"
                            :class="{ 'is-on': favs.includes(m.id) }"
                            :aria-label="favs.includes(m.id) ? '取消收藏' : '收藏'"
                            :title="favs.includes(m.id) ? '取消收藏' : '收藏（放到最上面的星标栏）'"
                            @click.stop="toggleFav(m.id)"
                          >
                            <Icon name="star" :size="14" />
                          </button>
                          <svg v-if="current?.model_id === m.id" class="picker__check ku-draw-check" width="15" height="15" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                            <path d="M3.5 8.5 6.5 11.5 12.5 4.5" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" pathLength="1" />
                          </svg>
                        </span>
                        <small class="picker__opt-meta">
                          <span>{{ modelTraits(m) }}</span>
                          <span v-if="modelPrice(m)" class="picker__price" :title="modelPrice(m)!.title">
                            <span v-if="modelPrice(m)!.tag" class="picker__tag" :class="{ 'is-peak': modelPrice(m)!.tag === '高峰' }">{{ modelPrice(m)!.tag }}</span>
                            {{ modelPrice(m)!.text }}
                          </span>
                        </small>
                      </div>
                    </template>
                    <p v-if="!modelCount && modelQuery.trim()" class="picker__empty">没有叫「{{ modelQuery.trim() }}」的模型</p>
                  </div>
                  <p v-if="modelPrices" class="picker__note">价格是每百万 token 的输入 / 输出（有免费或套餐额度时先用额度）</p>
                  <div v-if="thinkingOptions.length" class="picker__think-box">
                    <div class="picker__think-head">
                      <span>思考</span>
                      <strong>{{ thinkingLabel }}</strong>
                    </div>
                    <ThinkingSlider :stops="thinkingOptions" :model-value="thinkingValue" @update:model-value="setThinking" />
                  </div>
                </div>
                <aside v-if="thinkingOptions.length" class="picker__reason" aria-label="思考等级">
                  <p class="picker__reason-head">思考 <span>{{ activeModel ? shortName(activeModel.name) : '' }}</span></p>
                  <button
                    v-for="(o, idx) in thinkingOptions"
                    :key="o.v"
                    type="button"
                    class="picker__reason-opt"
                    :class="{ 'is-active': thinkingValue === o.v }"
                    :title="o.d"
                    @click="setThinking(o.v)"
                  >
                    <EffortGlyph :count="thinkingOptions.length" :level="idx" />
                    <span>{{ o.l }}</span>
                    <svg v-if="thinkingValue === o.v" class="picker__check ku-draw-check" width="15" height="15" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                      <path d="M3.5 8.5 6.5 11.5 12.5 4.5" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" pathLength="1" />
                    </svg>
                    <small v-if="o.d">{{ o.d }}</small>
                  </button>
                </aside>
              </div>
              </Transition>
            </div>
            <span class="spacer" />
            <button v-if="sending" type="button" class="composer__send is-stop" aria-label="停止生成" title="停止生成" @click="stop">
              <Transition name="morph" mode="out-in">
                <svg key="stop" width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                  <rect x="6" y="6" width="12" height="12" rx="2.5" />
                </svg>
              </Transition>
            </button>
            <button v-else type="submit" class="composer__send" :disabled="!canSend" aria-label="发送" title="Enter 发送，Shift+Enter 换行">
              <Transition name="morph" mode="out-in">
                <svg key="send" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M12 19V5" />
                  <path d="M6.5 10.5L12 5l5.5 5.5" />
                </svg>
              </Transition>
            </button>
          </div>
        </div>
      </form>
    </main>

    <CosplayPicker :open="cosplayOpen" @close="cosplayOpen = false" @start="startCosplay" />
    <Modal :open="renaming" title="重命名对话" @close="renaming = false">
      <form @submit.prevent="saveRename">
        <div class="field">
          <label class="field__label" for="conv-title">标题</label>
          <input id="conv-title" v-model="renameText" class="text-input" maxlength="60" placeholder="新对话" />
          <p class="field__hint">留空则用第一句话自动生成。</p>
        </div>
        <div class="modal-actions">
          <button type="button" class="btn" @click="renaming = false">取消</button>
          <button class="btn btn-primary">保存</button>
        </div>
      </form>
    </Modal>

    <Modal
      :open="deleting"
      title="删除这段对话？"
      :subtitle="`聊天记录会被删除，无法恢复。${name}从中记住的事不受影响，可以在记忆本里单独删除。`"
      @close="deleting = false"
    >
      <div class="modal-actions">
        <button class="btn" @click="deleting = false">取消</button>
        <button class="btn btn-danger" @click="confirmDelete">删除对话</button>
      </div>
    </Modal>
  </div>
</template>

<style scoped>
.src-tag { display: inline-block; margin-right: 6px; padding: 0 6px; border-radius: 9999px; background: var(--color-accent-tint); color: var(--color-accent-active); font-size: 11px; font-style: normal; line-height: 17px; vertical-align: 1px; }
.src-tag--qq { background: #dbeafe; color: #1d4ed8; }
.src-tag--telegram { background: #e0f2fe; color: #0369a1; }
.conv-sec { margin: 14px 8px 6px; color: var(--color-muted); font-size: 12px; letter-spacing: .04em; }
.conv-sec:first-child { margin-top: 2px; }
.conv-empty { margin: 0 8px; }
.chat-shell { display: flex; flex: 1; min-width: 0; min-height: 0; }
.sidebar {
  display: flex; width: var(--sidebar-width); flex: 0 0 var(--sidebar-width); flex-direction: column; min-height: 0;
  border-right: 1px solid rgba(20, 20, 19, .07); background: var(--color-canvas);
}
.sidebar__head {
  display: flex; flex: 0 0 var(--topbar-height); align-items: center; justify-content: space-between; gap: 12px;
  padding: 0 var(--surface-inset-md); border-bottom: 1px solid rgba(20, 20, 19, .07);
}
.sidebar__head .eyebrow { margin: 0; }
.sidebar__list { flex: 1; overflow-y: auto; align-content: start; padding: 12px; }
.sidebar__foot { margin: 0; padding: 12px var(--surface-inset-md) 16px; }
.drawer-backdrop { display: none; }
.menu-btn { display: none; margin-left: -8px; }

/* 顶栏：绝对定位悬浮于滚动区之上，继承全局 TopBlur 5 层渐进渐变模糊 */
.chat__top { z-index: 15; }
.topbar__titles { flex: 1; min-width: 0; }
.conv-title {
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  font-family: var(--font-sans); font-size: 16px; font-weight: 500; letter-spacing: -.015em; color: var(--color-ink);
}
.topbar__actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.top-pill,
.top-circle {
  display: inline-flex; align-items: center; justify-content: center; gap: 5px; height: 32px;
  border: 0; border-radius: 9999px; background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .08);
  color: var(--color-ink); font-size: 12.5px; font-weight: 500; white-space: nowrap;
  transition: background-color .15s var(--ease-kokonut), color .15s ease, box-shadow .15s ease, transform .15s var(--ease-kokonut);
}
.top-pill { padding: 0 12px; }
.top-circle { width: 32px; padding: 0; flex: 0 0 32px; background: transparent; box-shadow: none; color: var(--color-text-secondary); }
.top-pill:hover:not(:disabled) {
  background: #f4f4f5; color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .14);
}
.top-circle:hover:not(:disabled) {
  background: var(--md-state-hover); color: var(--color-ink);
}
.top-pill:active:not(:disabled),
.top-circle:active:not(:disabled) { transform: scale(.96); }
.top-pill.is-on {
  background: var(--md-primary-container); color: var(--md-on-primary-container); font-weight: 600;
}
.top-circle:disabled { opacity: .4; cursor: not-allowed; }
.link { color: var(--color-accent-active); text-decoration: underline; text-underline-offset: 3px; }

.chat { min-height: 0; }
/* 空对话：Google Gemini 极简留白，居中无衬线问候衔接 28px 悬浮输入舱 */
.chat.is-empty .scroller { display: flex; flex: 1 1 0; flex-direction: column; justify-content: flex-end; }
.chat.is-empty .thread { width: 100%; padding-bottom: 28px; }
.chat.is-empty .composer { flex: 1 1 0; margin-top: 0; background: transparent; padding-top: 8px; }
.chat.is-empty .empty { margin-top: 0; }
.chat.is-empty .composer__input { min-height: 64px; }
.meter-wrap { display: inline-flex; align-items: center; }
.narrow-only { display: none; }
.more-menu { position: relative; }
.more-menu__panel {
  position: absolute; top: calc(100% + 8px); right: 0; z-index: 30; display: grid; gap: 2px; min-width: 164px; padding: 6px;
  border: 0; border-radius: 16px; background: #ffffff;
  box-shadow: var(--ku-shadow-pop);
}
.more-menu__panel button {
  display: flex; align-items: center; gap: 10px; height: 40px; padding: 0 12px; border-radius: 12px;
  color: var(--color-ink); font-size: 14px; transition: background-color .15s ease;
}
.more-menu__panel button:hover { background: var(--md-state-hover); }
.more-menu__panel .is-danger { color: var(--color-danger); }

.greet {
  display: flex; align-items: center; justify-content: center; gap: 12px; margin: 0 0 10px;
  font-family: var(--font-sans); font-size: clamp(30px, 3.8vw, 42px); font-weight: 500;
  letter-spacing: -.03em; line-height: 1.18; color: var(--color-ink);
}
.greet__logo { width: .92em; height: .92em; object-fit: contain; }
.sidebar.is-merged { display: none; }
.scroller { flex: 1; overflow-y: auto; }
.thread { max-width: 864px; margin: 0 auto; padding: 68px 28px 20px; }
.more { text-align: center; margin-bottom: 14px; }
.empty { margin-top: 12vh; text-align: center; }
.empty h2 {
  font-family: var(--font-sans); font-size: clamp(28px, 3.8vw, 40px); font-weight: 500;
  line-height: 1.18; letter-spacing: -.03em; margin-bottom: 12px; color: var(--color-ink);
}
.empty p { max-width: 520px; margin: 0 auto; font-size: 15px; line-height: 1.68; }
.day { display: flex; align-items: center; gap: 14px; margin: 18px 0 12px; color: var(--color-muted); font-size: 12px; letter-spacing: .02em; }
.day::before, .day::after { content: ''; flex: 1; height: 1px; background: rgba(20, 20, 19, .07); }
.msg { display: flex; flex-direction: column; margin: 6px 0 16px; }
.msg.is-fresh { animation: msg-in 360ms var(--md-ease) both; }
.msg.user.is-fresh { animation-name: msg-in-user; }
@keyframes msg-in { from { opacity: 0; transform: translateY(10px); } }
@keyframes msg-in-user { from { opacity: 0; transform: translateY(10px) scale(.985); transform-origin: right bottom; } }
.thinking__live { animation: breathe 1.6s ease-in-out infinite; }
@keyframes breathe { 50% { opacity: .45; } }
.persona-chip {
  display: inline-flex; align-items: center; gap: 8px; max-width: 100%; height: 36px; margin-top: 12px; padding: 0 6px 0 14px;
  border: 0; border-radius: 9999px; background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .08); color: var(--color-text-secondary); font-size: 13px; white-space: nowrap;
  transition: background-color .16s var(--ease-kokonut), box-shadow .16s ease, color .16s ease;
}
.persona-chip > span:not(.persona-chip__go) { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.persona-chip:hover { background: #fafafa; box-shadow: 0 2px 6px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .14); color: var(--color-ink); }
.persona-chip__go {
  flex-shrink: 0; padding: 4px 10px; border-radius: 9999px; background: var(--md-primary-container);
  color: var(--md-on-primary-container); font-size: 12px; font-weight: 600; white-space: nowrap;
}
.empty__sugg { margin-top: 22px; }
.jump-wrap { position: relative; height: 0; z-index: 8; }
.jump {
  position: absolute; left: 50%; bottom: 14px; z-index: 8; display: inline-flex; align-items: center; gap: 5px; height: 34px;
  padding: 0 15px 0 10px; transform: translateX(-50%); border: 0; border-radius: 9999px;
  background: #ffffff;
  box-shadow: 0 4px 14px rgba(0, 0, 0, .08), 0 0 0 1px rgba(0, 0, 0, .08); color: var(--color-ink); font-size: 12.5px; font-weight: 500;
  transition: color .15s ease, box-shadow .15s ease, background-color .15s ease, transform .15s var(--ease-kokonut);
}
.jump:hover { background: #f4f4f5; box-shadow: 0 6px 18px rgba(0, 0, 0, .1), 0 0 0 1px rgba(0, 0, 0, .14); transform: translateX(-50%) translateY(-1px); }
.jump__icon { transform: rotate(90deg); }
.quota-note {
  display: flex; align-items: center; gap: 7px; max-width: 800px; margin: 0 auto 8px; padding: 10px 16px;
  border: 0; border-radius: 16px; background: var(--color-danger-tint);
  color: var(--color-danger); font-size: 13px;
}

/* 消息气泡与 Kokonut 清透排版（zinc-100 非对称用户气泡 + 纯白直出回答） */
.msg.user { align-items: flex-end; }
.msg.user :deep(.att-list) { margin-bottom: 6px; }
.bubble:not(.bubble--bot) {
  max-width: min(600px, 84%); padding: 9px 14px; border: 0;
  border-radius: 16px 16px 6px 16px; background: #f4f4f5;
  box-shadow: none;
  color: var(--color-ink); font-size: 14.5px; line-height: 1.55; white-space: pre-wrap; word-break: break-word;
}
/* 助手回复排版清透舒展，多条气泡自然分段出现 */
.bubbles { display: grid; gap: 10px; justify-items: start; max-width: min(740px, 100%); }
.bubbles:empty { display: none; }
.bubble--bot {
  max-width: 100%; min-width: 0; padding: 2px 0; border: 0; border-radius: 0; background: transparent;
  box-shadow: none;
  color: var(--color-ink); font-size: 15px; line-height: 1.72; white-space: normal;
}
.bubble--bot :deep(p) { margin: 0 0 .72em; }
.bubble--bot :deep(p:last-child) { margin-bottom: 0; }
.bubble--bot :deep(pre) {
  max-width: 100%; padding: 14px 16px; border: 0;
  border-radius: 16px; background: var(--md-surface-container-low); overflow-x: auto;
}
.bubble--bot :deep(code) { padding: 2px 6px; border-radius: 6px; background: var(--md-surface-container-low); font-size: 13px; }
.bubble--bot :deep(pre code) { padding: 0; background: none; font-size: 12.5px; line-height: 1.62; }
.bubble--bot :deep(blockquote) {
  margin: .65em 0; padding: 2px 0 2px 14px; border-left: 2px solid rgba(0, 0, 0, .14);
  color: var(--color-text-secondary);
}
.bubble--bot :deep(.math-display) { max-width: 100%; }
.is-fresh .bubble--bot { animation: bubble-in 320ms var(--ease-kokonut) both; transform-origin: left top; }
@keyframes bubble-in { from { opacity: 0; transform: translate3d(0, 5px, 0); filter: blur(3px); } }

/* 思考过程与等待状态已由 AiReasoning / AiTextLoading 统一承载 */

/* 消息元信息与无框 M3 调性胶囊悬浮操作条 */
.meta { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; margin-top: 8px; color: var(--color-muted); font-size: 12px; }
.meta .err { color: var(--color-danger); }
.meta .diag { margin-left: 4px; }
.msg-actions { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 5px; margin-left: 4px; opacity: 0; transition: opacity .18s ease; }
.msg:hover .msg-actions, .msg:focus-within .msg-actions { opacity: 1; }
@media (hover: none) { .msg-actions { opacity: .88; } }
.msg-action {
  display: inline-flex; flex-shrink: 0; align-items: center; gap: 4px; height: 26px; padding: 0 10px;
  border: 0; border-radius: 9999px; background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .08);
  color: var(--color-text-secondary); font-size: 11.5px; font-weight: 500; line-height: 1; white-space: nowrap; cursor: pointer;
  transition: background-color .15s ease, color .15s ease, box-shadow .15s ease, transform .15s var(--ease-kokonut);
}
.msg-action:hover:not(:disabled) {
  background: #f4f4f5; color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .14);
}
.msg-action:active:not(:disabled) { transform: scale(.96); }
.msg-action.is-copied { background: var(--md-primary-container); color: var(--md-on-primary-container); box-shadow: 0 0 0 1px rgba(91, 122, 74, .2); }
.msg-action--danger:hover:not(:disabled) { background: #fff1f2; color: var(--color-danger); box-shadow: 0 0 0 1px rgba(181, 51, 51, .2); }
.msg-action:disabled { opacity: .4; cursor: default; }
.recall-toggle { cursor: pointer; height: 26px; font-size: 12px; margin-left: 4px; }
.recalled {
  display: grid; gap: 8px; max-width: min(680px, 100%); margin: 10px 0 0; padding: 14px 18px; list-style: none;
  border: 0; border-radius: 18px; background: #f4f4f5;
  color: var(--color-text-secondary); font-size: 13.5px; line-height: 1.5;
}
.recalled li { display: flex; align-items: baseline; gap: 8px; }
.recalled .badge-pill { flex-shrink: 0; background: #ffffff; }

/* 底部悬浮输入框：Kokonut 纯白细边抬升舱 + 顶部柔白羽化 */
.composer {
  position: relative; z-index: 6; margin-top: -16px;
  padding: 14px 28px calc(14px + env(safe-area-inset-bottom));
  background: linear-gradient(180deg, rgba(255, 255, 255, 0) 0%, rgba(255, 255, 255, .88) 28%, rgba(255, 255, 255, .99) 100%);
}
.composer__box {
  position: relative;
  display: flex; flex-direction: column; max-width: 800px; margin: 0 auto; padding: 13px 13px 11px 16px;
  border: 0; border-radius: 20px; background: #ffffff;
  box-shadow: 0 2px 10px rgba(0, 0, 0, .05), 0 0 0 1px rgba(0, 0, 0, .08);
  transition: box-shadow .18s var(--ease-kokonut), background-color .18s ease;
}
.composer__box:focus-within {
  box-shadow: 0 6px 20px rgba(0, 0, 0, .08), 0 0 0 1px rgba(0, 0, 0, .14), 0 0 0 3px rgba(91, 122, 74, .12);
}
.composer__input-wrap { position: relative; width: 100%; }
.composer__input {
  width: 100%; min-height: 36px; max-height: 220px; padding: 2px 4px 10px 0; border: 0; outline: 0; resize: none;
  background: transparent; color: var(--color-ink); font-size: 15px; line-height: 1.58;
}
.composer__input::placeholder { color: var(--color-tertiary); }
.composer__ghost {
  pointer-events: none; position: absolute; inset: 0 4px 10px 0; overflow: hidden;
  display: flex; align-items: flex-start; padding-top: 2px;
  color: rgba(24, 24, 27, .42); font-size: 15px; line-height: 1.58; white-space: nowrap; text-overflow: ellipsis;
}
.ghost-clip-enter-active {
  transition: clip-path .3s var(--ease-kokonut), opacity .18s var(--ease-kokonut);
}
.ghost-clip-leave-active {
  transition: opacity .15s var(--ease-kokonut);
}
.ghost-clip-enter-from { clip-path: inset(0 100% 0 0); opacity: .7; }
.ghost-clip-enter-to { clip-path: inset(0 0% 0 0); opacity: 1; }
.ghost-clip-leave-to { opacity: 0; }
.composer__bar { display: flex; align-items: center; gap: 8px; padding-top: 2px; }
.composer__attach {
  display: inline-grid; place-items: center; width: 32px; height: 32px; flex: 0 0 32px;
  border: 0; border-radius: 9999px; background: transparent;
  box-shadow: none;
  color: var(--color-text-secondary);
  transition: background-color .15s ease, color .15s ease, transform .15s var(--ease-kokonut);
}
.composer__attach:hover:not(:disabled) { background: rgba(0, 0, 0, .05); color: var(--color-ink); }
.composer__attach:active:not(:disabled) { transform: scale(.94); }
.composer__attach:disabled { opacity: .42; cursor: not-allowed; }
.composer__send {
  display: inline-grid; place-items: center; width: 32px; height: 32px; flex: 0 0 32px;
  border: 0; border-radius: 9999px; background: var(--color-ink); color: #fff;
  box-shadow: var(--ku-shadow-btn);
  transition: background-color .15s var(--ease-kokonut), transform .15s var(--ease-kokonut), color .15s ease;
}
.composer__send:hover:not(:disabled) { background: var(--color-ink-hover); transform: translateY(-1px); }
.composer__send:active:not(:disabled) { transform: scale(.94); background: #3f3f46; }
.composer__send:disabled { opacity: 1; background: #f4f4f5; color: #a1a1aa; cursor: not-allowed; box-shadow: none; }
.composer__send.is-stop { background: var(--color-ink); }
.spacer { flex: 1; }

/* 胶囊式模型选择器按钮与三栏 Kokonut 悬浮面板 */
.picker { position: static; min-width: 0; }
.picker__chip {
  display: inline-flex; max-width: 300px; height: 32px; align-items: center; gap: 6px; padding: 0 11px 0 9px;
  border: 0; border-radius: 9999px; background: #f4f4f5;
  box-shadow: none;
  color: var(--color-ink); font-size: 12.5px; font-weight: 500; white-space: nowrap;
  transition: background-color .15s ease, transform .15s var(--ease-kokonut);
}
.picker__chip:hover:not(:disabled) { background: #e4e4e7; }
.picker__chip:active:not(:disabled) { transform: scale(.97); }
.picker__chip:disabled { opacity: .5; cursor: not-allowed; }
.picker__model { min-width: 0; overflow: hidden; text-overflow: ellipsis; letter-spacing: -.01em; }
.picker__think {
  flex-shrink: 0; padding: 2px 7px; border-radius: 9999px; background: var(--md-primary-container);
  color: var(--md-on-primary-container); font-size: 11px; font-weight: 600; line-height: 1.25;
}
.picker__chev { flex-shrink: 0; color: var(--color-muted); transform: rotate(-90deg); transition: transform .18s var(--ease-kokonut); }
.picker__chev.is-open { transform: rotate(90deg); }
.picker__panel {
  position: absolute; left: 14px; right: auto; bottom: calc(100% + 10px); z-index: 20; display: flex;
  max-width: min(612px, calc(100vw - 32px));
  border: 0; border-radius: 20px; background: #ffffff;
  box-shadow: var(--ku-shadow-pop);
  overflow: hidden;
}
/* 三栏：左边厂商与收藏，中间搜索与模型，右边思考等级 */
.picker__rail {
  display: flex; flex-direction: column; gap: 4px; padding: 12px 10px;
  border-right: 1px solid rgba(0, 0, 0, .06); border-radius: 20px 0 0 20px; background: #fafafa;
  overflow-x: hidden; overflow-y: auto; scrollbar-width: none; max-height: min(420px, 56vh);
}
.picker__rail::-webkit-scrollbar { display: none; }
.picker__rail-btn {
  position: relative; display: grid; place-items: center; flex-shrink: 0; width: 42px; height: 42px; border-radius: 12px;
  color: var(--color-text-secondary); transition: background-color .15s ease, color .15s ease;
}
.picker__rail-btn:hover { background: var(--md-state-hover); color: var(--color-ink); }
.picker__rail-btn.is-active {
  background: var(--md-primary-container); color: var(--md-on-primary-container);
}
.picker__rail-name { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.picker__main { width: 336px; min-width: 240px; flex: 1 1 auto; padding: 14px; }
.picker__reason {
  width: 208px; flex: 0 0 208px; padding: 14px 12px;
  border-left: 1px solid rgba(0, 0, 0, .06); border-radius: 0 20px 20px 0; background: #fafafa;
  overflow-y: auto; max-height: min(420px, 56vh);
}
.picker__reason-head { margin: 0 6px 10px; color: var(--color-muted); font-size: 12px; font-weight: 600; letter-spacing: .04em; }
.picker__reason-head span { margin-left: 4px; color: var(--color-text-secondary); font-weight: 400; letter-spacing: 0; }
.picker__reason-opt {
  display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: 3px 8px; width: 100%; padding: 9px 12px;
  border-radius: 14px; color: var(--color-ink); font-size: 13.5px; font-weight: 500; text-align: left;
  transition: background-color .15s ease, color .15s ease;
}
.picker__reason-opt:hover { background: var(--md-state-hover); }
.picker__reason-opt.is-active {
  background: var(--md-primary-container); color: var(--md-on-primary-container); font-weight: 600;
}
.picker__reason-opt small { grid-column: 1 / -1; color: var(--color-muted); font-size: 11.5px; font-weight: 400; line-height: 1.48; }
.picker__reason-opt.is-active small { color: var(--md-on-primary-container); opacity: .78; }
.picker__panel.has-think .picker__think-box { display: none; }
.picker__fav {
  display: grid; place-items: center; flex-shrink: 0; width: 24px; height: 24px; border-radius: 9999px;
  color: var(--color-muted); opacity: 0; transition: opacity .14s ease, color .14s ease, background-color .14s ease;
}
.picker__fav:hover { color: var(--color-ink); background: var(--md-state-hover); }
.picker__opt:hover .picker__fav, .picker__opt:focus-within .picker__fav, .picker__fav.is-on { opacity: 1; }
.picker__fav.is-on { color: #c99416; }
.picker__fav.is-on :deep(path), .picker__fav.is-on path { fill: currentColor; }
@media (hover: none) { .picker__fav { opacity: .6; } }
div.picker__opt { cursor: pointer; }
.picker__search {
  display: flex; align-items: center; gap: 8px; height: 40px; margin-bottom: 10px; padding: 0 16px;
  border: 0; border-radius: 9999px; background: var(--md-surface-container-high); color: var(--color-muted);
  transition: background-color .16s ease, box-shadow .16s ease;
}
.picker__search:focus-within {
  background: var(--md-surface-container-lowest);
  box-shadow: var(--md-elev-1), 0 0 0 2px rgba(91, 122, 74, .2);
}
.picker__search input { flex: 1; min-width: 0; border: 0; outline: 0; background: transparent; color: var(--color-ink); font: inherit; font-size: 13.5px; }
.picker__search input::-webkit-search-cancel-button { cursor: pointer; }
.picker__list { display: grid; gap: 2px; max-height: min(320px, calc(56vh - 80px)); overflow-y: auto; margin: 0 -2px; padding: 0 2px; }
.picker__group { margin: 10px 10px 4px; color: var(--color-muted); font-size: 11px; font-weight: 600; letter-spacing: .06em; }
.picker__opt {
  display: grid; grid-template-columns: 22px minmax(0, 1fr); column-gap: 10px; gap: 2px 10px;
  width: 100%; padding: 9px 12px; border-radius: 14px; color: var(--color-ink); text-align: left;
  transition: background-color .14s ease, color .14s ease;
}
.picker__opt:hover { background: var(--md-state-hover); }
.picker__opt.is-active { background: var(--md-primary-container); color: var(--md-on-primary-container); }
.picker__opt.is-active small { color: var(--md-on-primary-container); opacity: .78; }
.picker__opt > :not(.picker__opt-icon) { grid-column: 2; }
.picker__opt-icon { grid-row: 1 / span 2; grid-column: 1; align-self: center; }
.picker__opt-auto { display: grid; place-items: center; width: 22px; height: 22px; border-radius: 7px; background: var(--md-surface-container); color: var(--color-text-secondary); }
.picker__src { flex-shrink: 0; padding: 0 6px; border: 0; border-radius: 9999px; background: var(--md-surface-container); color: var(--color-muted); font-size: 10px; line-height: 15px; }
.picker__opt-main { display: flex; align-items: center; gap: 8px; min-width: 0; }
.picker__opt-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13.5px; font-weight: 500; }
.picker__check { flex-shrink: 0; color: var(--color-accent); }
.picker__opt small { display: block; color: var(--color-muted); font-size: 11.5px; line-height: 1.45; }
.picker__opt-meta { display: flex !important; justify-content: space-between; gap: 10px; }
.picker__price { flex-shrink: 0; display: inline-flex; align-items: center; gap: 5px; font-variant-numeric: tabular-nums; color: var(--color-text-secondary); }
.picker__tag {
  flex-shrink: 0; padding: 1px 7px; border-radius: 9999px; background: var(--md-primary-container);
  color: var(--md-on-primary-container); font-size: 10px; font-weight: 600; line-height: 16px; white-space: nowrap;
}
.picker__tag.is-peak { background: rgba(181, 120, 40, .16); color: #9a5b12; }
.picker__empty { margin: 14px 10px; color: var(--color-muted); font-size: 13px; }
.picker__note { margin: 8px 8px 0; color: var(--color-muted); font-size: 11px; line-height: 1.5; }
.picker__think-box { margin-top: 10px; padding: 12px 10px 4px; border-top: 1px solid rgba(20, 20, 19, .07); }
.picker__think-head { display: flex; justify-content: space-between; align-items: baseline; margin-bottom: 8px; color: var(--color-muted); font-size: 12px; font-weight: 600; letter-spacing: .04em; }
.picker__think-head strong { color: var(--color-ink); font-size: 13px; letter-spacing: 0; }

.reconnecting { animation: breathe 1.6s ease-in-out infinite; }
.temp-end { border-radius: 9999px; color: var(--color-text-secondary); }
.empty__icon {
  display: inline-grid; place-items: center; width: 58px; height: 58px; margin-bottom: 16px;
  border: 0; border-radius: 20px; background: var(--md-surface-container-low);
  color: var(--color-text-secondary);
}
.temp-bar {
  display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px 12px;
  max-width: 800px; margin: 0 auto 8px; padding: 0 8px; color: var(--color-muted); font-size: 12.5px;
}
.temp-bar__label { display: inline-flex; align-items: center; gap: 6px; }
.cos-bar .temp-bar__label { color: var(--color-accent-active); font-weight: 500; }
.empty--cosplay .btn { margin-top: 16px; }
.temp-switch { display: inline-flex; align-items: center; gap: 8px; color: var(--color-text-secondary); cursor: pointer; user-select: none; }
.temp-switch input { position: absolute; opacity: 0; pointer-events: none; }
.temp-switch__track {
  position: relative; width: 40px; height: 22px; border-radius: 9999px;
  border: 0; background: rgba(0, 0, 0, .14); box-shadow: inset 0 1px 2px rgba(0, 0, 0, .08);
  transition: background-color .2s var(--ease-kokonut);
}
.temp-switch__track span {
  position: absolute; top: 2px; left: 2px; width: 18px; height: 18px; border-radius: 50%; background: #ffffff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, .18);
  transform: translateX(0); transition: transform .24s var(--ease-kokonut);
}
.temp-switch input:checked + .temp-switch__track { background: var(--color-accent); }
.temp-switch input:checked + .temp-switch__track span {
  transform: translateX(18px);
}
.temp-switch input:focus-visible + .temp-switch__track { outline: 2px solid var(--color-accent); outline-offset: 2px; }
.temp-switch input:disabled + .temp-switch__track { opacity: .5; }
.composer__box.is-temp { border: 1.5px dashed rgba(0, 0, 0, .2); background: #f4f4f5; box-shadow: none; }
.composer.is-dragging .composer__box { box-shadow: 0 0 0 2px var(--color-accent), 0 8px 24px rgba(0, 0, 0, .08); }

/* 待发附件卡片：Kokonut ai-attachment / ai-upload 进度环与翡翠绿自绘对勾 */
.pending { display: flex; flex-wrap: wrap; gap: 8px; max-width: 800px; margin: 0 auto 10px; }
.pending__item {
  position: relative; display: flex; align-items: center; gap: 8px; height: 54px; min-width: 54px; max-width: 248px;
  border: 0; border-radius: 14px; background: #ffffff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .08); overflow: hidden;
  transition: box-shadow .16s var(--ease-kokonut), transform .16s var(--ease-kokonut);
}
.pending__item:hover { box-shadow: 0 4px 12px rgba(0, 0, 0, .08), 0 0 0 1px rgba(0, 0, 0, .14); }
.pending__item.is-error { box-shadow: 0 0 0 1.5px rgba(181, 51, 51, .45); }
.pending__thumb { width: 54px; height: 54px; object-fit: cover; display: block; }
.pending__file { display: flex; align-items: center; gap: 8px; min-width: 0; padding: 0 36px 0 9px; }
.pending__ico {
  display: inline-grid; place-items: center; flex: 0 0 28px; width: 28px; height: 28px;
  border-radius: 8px; background: #f4f4f5; color: var(--color-ink);
}
.pending__meta { display: grid; gap: 1px; min-width: 0; }
.pending__meta b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12.5px; font-weight: 500; color: var(--color-ink); }
.pending__meta small { font-size: 11px; color: var(--color-muted); font-variant-numeric: tabular-nums; }
.pending__badge {
  position: absolute; bottom: 5px; left: 5px; display: inline-grid; place-items: center;
  width: 20px; height: 20px; border-radius: 9999px; background: rgba(255, 255, 255, .94);
  box-shadow: 0 1px 3px rgba(0, 0, 0, .12);
}
.pending__file ~ .pending__badge { left: auto; bottom: auto; right: 28px; top: 50%; transform: translateY(-50%); box-shadow: none; background: transparent; }
.pending__badge.is-uploading { color: #0284c7; }
.pending__badge.is-done { color: #10b981; }
.pending__badge.is-error { color: var(--color-danger); }
.pending__ring { animation: pending-spin 1s linear infinite; }
@keyframes pending-spin { to { transform: rotate(360deg); } }
.pending__errdot { width: 7px; height: 7px; border-radius: 9999px; background: currentColor; }
.pending__bar { position: absolute; left: 0; right: 0; bottom: 0; height: 2.5px; background: rgba(14, 165, 233, .14); overflow: hidden; }
.pending__bar i {
  display: block; width: 46%; height: 100%; border-radius: 9999px; background: #0284c7;
  animation: pending-sweep 1.1s ease-in-out infinite;
}
@keyframes pending-sweep {
  0% { transform: translateX(-100%); }
  100% { transform: translateX(240%); }
}
.pending__remove {
  position: absolute; top: 5px; right: 5px; display: inline-grid; place-items: center; width: 18px; height: 18px;
  border-radius: 9999px; background: rgba(24, 24, 27, .64); color: #fff;
  transition: background-color .15s ease, transform .15s ease;
}
.pending__remove:hover { background: var(--color-ink); transform: scale(1.06); }

@media (max-width: 960px) {
  .sidebar {
    position: fixed; top: 0; bottom: 0; left: 0; z-index: 30; width: min(var(--sidebar-width), 86vw);
    box-shadow: var(--md-elev-3); transform: translateX(-102%);
    transition: transform var(--motion-page) var(--md-ease);
  }
  .sidebar.is-open { transform: none; }
  .drawer-backdrop { display: block; position: fixed; inset: 0; z-index: 25; background: var(--color-backdrop); }
  .menu-btn { display: inline-flex; }
}
@media (max-width: 767px) {
  .wide-only { display: none !important; }
  .narrow-only { display: block; }
  .meter-wrap :deep(.meter__cache) { display: none; }
  .topbar__actions { gap: 6px; }
  .glass-group .glass-group__item { padding: 0 9px; }
  .glass-group .glass-group__item--icon { width: 30px; padding: 0; }
  .top-pill__label { display: none; }
  .conv-title { font-size: 15px; }
  .thread { padding: 66px var(--mobile-gutter) 16px; }
  .composer { padding: 14px var(--mobile-gutter) calc(12px + env(safe-area-inset-bottom)); }
  .composer__box { padding: 13px 13px 11px 16px; border-radius: 24px; }
  .picker__chip { max-width: calc(100vw - 140px); padding: 0 12px 0 10px; }
  .picker__think { display: none; }
  .composer__box { position: relative; }
  .picker { position: static; }
  .hide-sm { display: none; }
  .picker__panel {
    position: fixed; left: 0; right: 0; top: auto; bottom: 0; width: auto; max-width: none; max-height: 84dvh; flex-direction: column;
    border-radius: 28px 28px 0 0; border-bottom: 0; padding-bottom: env(safe-area-inset-bottom); overflow-y: auto; z-index: 60;
    box-shadow: var(--md-elev-3);
  }
  .picker__rail {
    flex-direction: row; gap: 6px; padding: 10px 12px; max-height: none; border-radius: 28px 28px 0 0;
    overflow-x: auto; overflow-y: hidden;
  }
  .picker__rail-btn { display: inline-flex; flex-shrink: 0; gap: 6px; width: auto; height: 34px; padding: 0 12px; border-radius: 9999px; white-space: nowrap; }
  .picker__rail-name { position: static; width: auto; height: auto; overflow: visible; clip: auto; font-size: 13px; }
  .picker__main { width: auto; min-width: 0; }
  .picker__list { max-height: 46dvh; }
  .picker__reason { display: none; }
  .picker__panel.has-think .picker__think-box { display: block; }
  .thinking__body { padding: 2px 8px 2px 12px; }
}
@media (prefers-reduced-motion: reduce) {
  .msg.is-fresh, .is-fresh .bubble--bot, .reconnecting, .picker__panel { animation: none; }
  .top-pill, .top-circle, .persona-chip, .jump, .msg-actions, .msg-action,
  .composer__box, .composer__attach, .composer__send, .picker__chip, .picker__chev, .picker__rail-btn, .picker__reason-opt,
  .picker__opt, .picker__fav, .picker__search, .temp-switch__track, .temp-switch__track span, .pending__item, .pending__remove,
  .ghost-clip-enter-active, .ghost-clip-leave-active {
    transition: none;
  }
}
</style>
