// 布谷 HTTP API 客户端。
import { getConsoleToken } from './consoleToken'
import { recordError } from './diag'

export interface User {
  id: number
  username: string
  display_name: string
  is_admin: boolean
  proactive: boolean
  created_at: string
  avatar_seed: string
}

export interface Session {
  token: string
  expires_at: string
  user: User
}

export interface Meta {
  name: string
  version: string
  mode: 'single' | 'multi'
  password_required: boolean
  registration: 'open' | 'invite' | 'closed'
  embedding_ready: boolean
  // any_file：能运行代码时，表格、压缩包等读不出文字的文件也可以上传
  uploads: { max_file_bytes: number; max_files: number; any_file?: boolean } | null
  reminders?: boolean
  /** OpenCode Go 一键添加是否开放（多用户版默认关闭） */
  opencode?: boolean
  bg_tasks?: boolean
  channels?: boolean
  ledger?: boolean
  // billing 为 true 时有会员系统（多用户版）。
  billing?: boolean
  // home 是多用户版未登录时介绍主页的标题和标语，空字符串表示用内置的。
  home?: { title: string; tagline: string }
}

export interface Attachment {
  id: number
  // file 是读不出文字的其他文件（表格、压缩包等），只能下载或交给代码处理
  kind: 'image' | 'document' | 'file'
  filename: string
  mime: string
  size: number
  // 已经在文件管理中删除（聊天记录里显示占位）
  deleted?: boolean
}

// FileItem 是文件管理中的一个文件：用户上传的，或对话中代码生成的图片。
export interface FileItem extends Attachment {
  source: 'upload' | 'generated'
  created_at: string
  conversation_id: number | null
  conversation_title: string
}

export interface Usage {
  used_bytes: number
  // 其中运行代码保存在对话工作目录里的文件（删除对话时一起删除）
  workspace_bytes: number
  quota_bytes: number // 0 表示不限
  full: boolean
}

export type Repeat = '' | 'daily' | 'weekdays' | 'weekly' | 'monthly' | 'interval' | 'cron'

// Reminder 是提醒（到点提醒一句）或定时任务（到点去做一件事，再把结果发过来）。
export interface Reminder {
  id: number
  kind: 'remind' | 'task'
  content: string
  due_at: string
  time: string // 下次时间的本地写法 YYYY-MM-DD HH:MM
  repeat: Repeat
  every_minutes: number
  cron: string
  repeat_label: string
  paused: boolean
}

export interface ReminderInput {
  kind?: 'remind' | 'task'
  content: string
  time?: string
  repeat: Repeat | 'none'
  every_minutes?: number
  cron?: string
}

export interface WeixinLogin {
  qrcode?: string
  status: 'wait' | 'scaned' | 'confirmed' | 'expired' | 'error'
  error?: string
}

export interface WeixinAccount {
  user_id: number
  account: string
  login_at: string
  error?: string
  legacy?: boolean
}

// WeixinUser 是自己的微信连接情况。
export interface WeixinUser {
  account: WeixinAccount | null
  login: WeixinLogin | null
  notice?: string
}

export interface ChannelInfo {
  name: 'weixin' | 'qq' | 'telegram'
  label: string
  account?: string
  connected: boolean
}

export interface Binding {
  id: number
  channel: string
  label: string
  peer_name: string
  created_at: string
  last_message_at: string | null
}

export interface PersonaPreset {
  id: string // 空字符串为默认
  label: string
  summary: string
  catchphrases: string[]
}

export interface ToolEvent {
  id: string
  name: string
  label: string
  status: 'running' | 'done' | 'error'
  input?: string
  summary?: string
  detail?: string
  // 代码生成的图片（已保存为附件）
  images?: Attachment[]
  // 发给用户的文件（已保存为附件）
  files?: Attachment[]
}

export type Thinking = 'off' | 'low' | 'medium' | 'high'
export type ThinkingStyle = 'none' | 'deepseek' | 'reasoning_effort' | 'enable_thinking' | 'model_switch'

export interface Conversation {
  id: number
  title: string
  model_id: number | null
  thinking: Thinking
  created_at: string
  last_message_at: string | null
  // 来自哪个聊天软件，网页上的对话没有
  channel?: 'weixin' | 'qq' | 'telegram'
  /** 对话是否已在侧栏置顶，按置顶时间倒序排在最前面 */
  pinned?: boolean
  pinned_at?: string | null
  /** 临时对话：不在列表里、不写记忆和情绪，结束后删除 */
  temporary?: boolean
  /** 临时对话里是否参考记忆和心情 */
  use_context?: boolean
  /** Cosplay 对话：扮演的角色卡和记忆方式 */
  character?: ConversationCharacter
}

/** Cosplay 对话的记忆方式：full 和普通对话一样；read 能看不写；off 完全隔离 */
export type CharacterMemory = 'full' | 'read' | 'off'

export interface ConversationCharacter {
  id: number
  name: string
  memory: CharacterMemory
}

/** Cosplay 角色卡（列表里不含全文） */
export interface CharacterCard {
  id: number
  name: string
  description: string
  public: boolean
  /** 自己导入的，可以修改、删除 */
  mine: boolean
  source?: string
  runes: number
  tokens: number
  updated_at: string
}

export interface CharacterDetail {
  id: number
  name: string
  description: string
  prompt: string
  public: boolean
  mine: boolean
  source?: string
  runes: number
}

/** 解析出来、还没保存的角色卡 */
export interface CharacterCandidate {
  name: string
  description: string
  tags?: string[]
  prompt: string
  source?: string
  runes: number
  tokens: number
  too_long?: boolean
}

export interface CharacterInput {
  name: string
  description: string
  prompt: string
  source?: string
  public?: boolean
}

// ContextStatus 是一段对话的上下文用量。
export interface ContextStatus {
  used: number
  size: number
  percent: number
  compact_at: number
  keep_recent: number
  pending: boolean
  summary: string
  summarized: boolean
  enabled: boolean
  model: string
  // cache_rate 是最近一条回复命中服务商缓存的比例（%），cache_total 是这段对话合计的；服务商不返回缓存信息时没有。
  cache_rate?: number
  cache_total?: number
}

export interface UtilityView {
  model_id: number | null
  name: string
  model: string
  /** 配置文件里的辅助模型名 */
  config: string
  /** 选的模型已经删了或不能用，暂时用配置文件里的 */
  missing?: boolean
}

export interface ModelView {
  id: number
  name: string
  base_url: string
  model: string
  thinking_style: ThinkingStyle
  thinking_model: string
  temperature: number
  max_tokens: number
  vision: boolean
  tools: boolean
  // context_tokens 是手动填写的上下文长度（0 自动识别），context 是实际使用的长度与来源
  context_tokens: number
  context: { tokens: number; source: 'manual' | 'api' | 'table' | 'default' }
  scope: 'builtin' | 'public' | 'personal'
  is_default: boolean
  key_mask: string
  editable: boolean
  /** 只有授权用户能用（公共模型） */
  restricted: boolean
  /** 所属供应商（配置文件模型为 0，provider 按地址猜的名字） */
  provider_id: number
  provider: string
}

/** 模型供应商：一个地址和 Key，下面挂多个模型 */
export interface ProviderView {
  id: number
  name: string
  base_url: string
  key_mask: string
  scope: 'public' | 'personal'
  editable: boolean
}

export interface ProviderInput {
  name: string
  base_url: string
  api_key: string
  public: boolean
}

/** 供应商接口列出的模型（能力是猜的，添加前可以改） */
export interface RemoteModel {
  id: string
  added: boolean
  chat: boolean
  vision: boolean
  tools: boolean
  thinking_style: ThinkingStyle
  /** 开思考时换用的模型（列表里有「-thinking」版本时） */
  thinking_model?: string
  context_tokens?: number
}

export interface ModelInput {
  name: string
  base_url: string
  api_key: string
  model: string
  thinking_style: ThinkingStyle
  thinking_model: string
  temperature: number
  max_tokens: number
  vision: boolean
  tools: boolean
  context_tokens: number
  public: boolean
  restricted?: boolean
  /** 挂在供应商下面时地址和 Key 用供应商的 */
  provider_id?: number
}

/** 批量修改模型：只改写了的项 */
export interface ModelPatch {
  thinking_style?: ThinkingStyle
  thinking_model?: string
  vision?: boolean
  tools?: boolean
  restricted?: boolean
  context_tokens?: number
  max_tokens?: number
  temperature?: number
}

export interface TestResult {
  ok: boolean
  latency_ms: number
  reply?: string
  error?: string
}

export interface EmbeddingView {
  base_url: string
  model: string
  dim: number
  key_mask: string
  ready: boolean
  source: 'web' | 'config'
}

export interface EmbeddingInput {
  base_url: string
  api_key: string
  model: string
  dim: number
}

export interface ReembedStatus {
  running: boolean
  model: string
  total: number
  done: number
  failed: number
  error?: string
  started_at?: string
  finished_at?: string
}

export interface Quota {
  day: string
  messages: number
  tokens: number
  searches: number
  messages_limit: number
  tokens_limit: number
  searches_limit: number
  exempt: boolean
  // free 为 false 表示没有免费额度（按量扣费模式下没有套餐）；paying 为 true 表示额度用完了，正在扣余额。
  free: boolean
  paying: boolean
  mode?: 'quota_first' | 'pay'
  period?: 'day' | 'month'
  reset_at?: string
  member?: Member
}

export interface Message {
  id: number
  role: 'user' | 'assistant'
  content: string
  reasoning?: string
  model?: string
  attachments?: Attachment[]
  tools?: ToolEvent[]
  status: 'complete' | 'interrupted' | 'error'
  created_at: string
}

export interface ScoreBreakdown {
  recency: number
  importance: number
  relevance: number
  total: number
}

export interface UsedMemory {
  id: number
  content: string
  source: 'stated' | 'inferred'
  score: ScoreBreakdown
}

export interface Memory {
  id: number
  type: 'episodic' | 'semantic'
  content: string
  importance: number
  emotion: number
  strength: number
  source: 'stated' | 'inferred'
  access_count: number
  created_at: string
  last_accessed_at: string | null
}

export interface EmotionLevel {
  name: string
  label: string
  intensity: number
}

export interface EmotionEvent {
  kind: 'message' | 'absence' | 'pace'
  cause: string
  changes: Record<string, number>
  created_at: string
}

export interface EmotionView {
  enabled: boolean
  emotions?: EmotionLevel[]
  mood?: number
  affinity?: number
  trust?: number
  summary?: string
  cause?: string
  relation?: string
  events?: EmotionEvent[]
}

export interface Invite {
  id: number
  code: string
  max_uses: number
  used_count: number
  expires_at: string | null
  note: string
  created_at: string
}

export interface DiagEntry {
  time: string
  level: string
  msg: string
  attrs?: Record<string, string>
}

export interface Plan {
  id: number
  name: string
  description: string
  price: string
  // pack 是已经停用的旧余额包，只在管理后台里显示。
  // addon 是附加包：只加权限（API 接入、后台任务），不改额度，可以和时长套餐叠加；days 为 0 表示永久。
  kind: 'period' | 'recharge' | 'addon' | 'pack'
  days: number
  cycle: 'day' | 'month' | ''
  // 时长套餐每周期的额度，0 表示不限。
  quota_messages: number
  quota_tokens: number
  quota_searches: number
  // 充值到账的金额（微元）。
  amount: number
  buy_url: string
  visible?: boolean
  sort?: number
  /** 时长套餐包含 API 接入 */
  api_access?: boolean
  /** 包含后台任务；后台任务的沙箱可以联网 */
  task_access?: boolean
  sandbox_network?: boolean
}

export type BgTaskStatus = 'pending' | 'queued' | 'running' | 'done' | 'failed' | 'canceled' | 'interrupted'

/** 后台长任务 */
export interface BgTask {
  id: number
  conversation_id: number
  title: string
  goal: string
  status: BgTaskStatus
  budget_tokens: number
  used_tokens: number
  rounds: number
  network: boolean
  result: string
  message_id: number | null
  error?: string
  created_at: string
  started_at: string | null
  finished_at: string | null
  /** 详情里才有 */
  steps?: ToolEvent[]
  /** 排队时前面还有几个 */
  position?: number
}

/** 管理员发布的强制弹窗通知 */
export interface Notice {
  id: number
  title: string
  content: string
  seconds: number
  created_at: string
  read_at?: string
  /** 管理后台：已经看过的人数 */
  reads?: number
}

/** API 接入里能用的一个模型 */
export interface APIModel {
  /** 请求里填的 model */
  name: string
  id: number
  display_name: string
  scope: string
  vision: boolean
  tools: boolean
  is_default: boolean
  /** 价格倍率（自己添加的模型为 0：不计费） */
  scale: number
  personal: boolean
}

export interface APIKeyInfo {
  id: number
  name: string
  hint: string
  last_used_at?: string
  created_at: string
}

export interface APISettings {
  default: number
  models: Record<string, number>
}

export interface Member {
  active: boolean
  plan_name?: string
  cycle?: string
  quota_messages?: number
  quota_tokens?: number
  quota_searches?: number
  expires_at?: string
  balance: number
}

export interface CostItem {
  key: string
  amount: number
  calls: number
  tokens: number
}

/** 用户开通的附加包；expires_at 为空表示永久 */
export interface UserAddon {
  id: number
  plan_name: string
  api_access: boolean
  task_access: boolean
  sandbox_network: boolean
  expires_at: string | null
}

export interface BillingAccount {
  subscription?: { plan_name: string; cycle: string; quota_messages: number; quota_tokens: number; quota_searches: number; expires_at: string }
  addons?: UserAddon[]
  balance: number
  today: CostItem[]
  month: CostItem[]
  logs: { id: number; kind: string; detail: string; created_at: string }[]
}

export interface PricingItem {
  key: string
  label: string
  kind: 'tokens' | 'calls'
  group: string
  hint?: string
  model?: string
}

export interface Price {
  input?: number
  // cache_input 是命中缓存的输入价格，不填和 input 一样。
  cache_input?: number
  output?: number
  per_k?: number
  // off_peak 是空闲时段的价格（开了分时段计价时才用）。
  off_peak?: Price
}

export interface PeakRule {
  // days 是星期几（0 是星期日）。
  days: number[]
  ranges: string[]
  holidays: string[]
}

export interface Pricing {
  mode: 'quota_first' | 'pay'
  prices: Record<string, Price>
  peak?: PeakRule
}

/** 模型价格（元 / 百万 token）；off_peak 是分时段计价时的空闲价 */
export interface ModelPrice {
  input?: number
  cache_input?: number
  output?: number
  off_peak?: { input?: number; cache_input?: number; output?: number }
}

export interface Todo {
  id: number
  title: string
  note: string
  due_at?: string
  /** 截止时间（服务器时区），「YYYY-MM-DD」或「YYYY-MM-DD HH:MM」，没有时为空 */
  due: string
  all_day: boolean
  done: boolean
  done_at?: string
  created_at: string
}

export interface TodoInput {
  title?: string
  note?: string
  /** 空字符串表示去掉截止时间 */
  due?: string
  done?: boolean
}

export interface MemoPageInfo {
  id: number
  title: string
  size: number
  preview: string
  updated_at: string
}

export interface MemoPage {
  id: number
  title: string
  content: string
  updated_at: string
}

export interface CompactReport {
  before: number
  after: number
  merged: number
  created: number
}

export interface Extension {
  kind: 'skill' | 'plugin'
  name: string
  description: string
  enabled: boolean
}

export interface AgentAction {
  id: number
  kind: string
  summary: string
  admin: boolean
  status: 'pending' | 'running' | 'done' | 'canceled' | 'failed'
  result?: string
  created_at: string
  option?: { key: string; label: string; value: boolean }
}

export interface AgentMessage {
  id: number
  role: 'user' | 'assistant'
  content: string
  tools?: { name: string; label: string; summary: string }[]
  actions?: AgentAction[]
  created_at: string
}

export interface AgentState {
  messages: AgentMessage[]
  admin: boolean
  model_id: number | null
  model?: { id: number; name: string; tools: boolean }
}

export type CmsCoverTheme = 'obsidian' | 'aurora' | 'cobalt' | 'sage' | 'sand'

export interface CmsPostSummary {
  id: number
  slug: string
  category: string
  tags: string[]
  title: string
  summary: string
  author: string
  cover_url: string
  cover_theme: string
  status: 'draft' | 'published' | 'archived'
  featured: boolean
  pinned: boolean
  sort_order: number
  view_count?: number
  published_at: string | null
  created_at: string
  updated_at: string
}

export interface CmsPostDetail extends CmsPostSummary {
  content: string
}

export interface CmsPublicPostsParams {
  category?: string
  tag?: string
  q?: string
  featured?: boolean
  limit?: number
}

export interface CmsPostListResponse {
  posts: CmsPostSummary[]
  categories: string[]
  tags: string[]
}

export interface CmsPostDetailResponse {
  post: CmsPostDetail
  related: CmsPostSummary[]
}

export interface CmsMedia {
  id: number
  key: string
  url: string
  filename: string
  kind: 'image' | 'file'
  mime: string
  size: number
  width: number
  height: number
  created_at: string
}

export interface CmsMediaList {
  items: CmsMedia[]
  total: number
  total_bytes: number
  image_count: number
  file_count: number
}

export type CmsHomeSectionId = 'hero' | 'showcase' | 'news' | 'capabilities' | 'spotlight' | 'custom' | 'footer'
export type CmsHomeHeroHeight = 'full' | 'compact'
export type CmsHomeFontStyle = 'sans' | 'serif'
export type CmsHomeShowcaseTheme = 'dark' | 'olive' | 'mist' | 'sand'
export type CmsHomeCapabilityIcon = 'brain' | 'sparkle' | 'clock' | 'note' | 'message' | 'globe' | 'code' | 'mask' | 'star'
export type CmsHomeStageType = 'chat-demo' | 'arena-preview' | 'image' | 'editorial'
export type CmsHomeCustomTheme = 'light' | 'card' | 'dark'

export interface CmsHomeLink {
  label: string
  url: string
}

export interface CmsHomeTheme {
  canvas_color: string
  accent_color: string
  hero_glow_primary: string
  hero_glow_secondary: string
  hero_height: CmsHomeHeroHeight
  header_blur: boolean
  font_style: CmsHomeFontStyle
  card_radius: number
}

export interface CmsHomeHeader {
  brand_name: string
  nav_links: CmsHomeLink[]
  primary_cta_label: string
  primary_cta_url: string
  secondary_cta_label: string
  secondary_cta_url: string
}

export interface CmsHomeSection {
  id: CmsHomeSectionId
  label: string
  visible: boolean
}

export interface CmsHomeHero {
  title: string
  subtitle: string
  primary_label: string
  primary_url: string
  secondary_label: string
  secondary_url: string
  bg_image_url: string
  bg_overlay: number
}

export interface CmsHomeShowcaseCard {
  id: string
  title: string
  subtitle: string
  theme: CmsHomeShowcaseTheme
  image_url: string
  primary_label: string
  primary_url: string
  secondary_label: string
  secondary_url: string
}

export interface CmsHomeShowcase {
  cards: CmsHomeShowcaseCard[]
}

export interface CmsHomeNews {
  title: string
  view_all_label: string
  view_all_url: string
  category: string
  limit: number
}

export interface CmsHomeCapabilityItem {
  id: string
  icon: CmsHomeCapabilityIcon
  badge: string
  title: string
  description: string
  links_heading: string
  links: CmsHomeLink[]
  learn_more_label: string
  learn_more_url: string
}

export interface CmsHomeCapabilities {
  title: string
  subtitle: string
  cta_label: string
  cta_url: string
  items: CmsHomeCapabilityItem[]
}

export interface CmsHomeSpotlightItem {
  id: string
  title: string
  description: string
  stage_type: CmsHomeStageType
  image_url: string
  stage_title: string
  stage_body: string
  stage_cta_label: string
  stage_cta_url: string
}

export interface CmsHomeSpotlight {
  title: string
  subtitle: string
  cta_label: string
  cta_url: string
  items: CmsHomeSpotlightItem[]
}

export interface CmsHomeCustomBlock {
  id: string
  eyebrow: string
  title: string
  subtitle: string
  body_md: string
  image_url: string
  theme: CmsHomeCustomTheme
  cta_label: string
  cta_url: string
  secondary_label: string
  secondary_url: string
}

export interface CmsHomeFooterLink {
  label: string
  url: string
  icon?: string
}

export interface CmsHomeFooterColumn {
  title: string
  links: CmsHomeFooterLink[]
}

export interface CmsHomeFooter {
  show_cta_bar: boolean
  cta_heading: string
  cta_note: string
  cta_placeholder: string
  cta_button_label: string
  cta_button_url: string
  mission: string
  columns: CmsHomeFooterColumn[]
  bottom_note: string
  bottom_links: CmsHomeLink[]
}

export interface CmsHomeConfig {
  theme: CmsHomeTheme
  header: CmsHomeHeader
  sections: CmsHomeSection[]
  hero: CmsHomeHero
  showcase: CmsHomeShowcase
  news: CmsHomeNews
  capabilities: CmsHomeCapabilities
  spotlight: CmsHomeSpotlight
  custom_blocks: CmsHomeCustomBlock[]
  footer: CmsHomeFooter
}

export type LedgerDirection = 'expense' | 'income' | 'refund'
export type LedgerSource = 'chat' | 'manual' | 'image'

export interface LedgerCategoryDef {
  id?: number
  direction: 'expense' | 'income'
  name: string
  color: string
  custom: boolean
}

export interface LedgerGroup {
  id: number
  title: string
  direction: 'expense' | 'income'
  reported_total_cents: number
  start_date: string
  end_date: string
  source: LedgerSource
  conversation_id?: number
  note: string
  created_at: string
  updated_at: string
}

export interface LedgerEntry {
  id: number
  group_id?: number
  direction: LedgerDirection
  record_kind: 'item' | 'summary'
  amount_cents: number
  category: string
  title: string
  note: string
  account: string
  start_date: string
  end_date: string
  exclude_from_stats: boolean
  is_large: boolean
  source: LedgerSource
  conversation_id?: number
  created_at: string
  updated_at: string
}

export interface LedgerBudget {
  id: number
  month: string
  category: string
  limit_cents: number
  updated_at: string
}

export interface LedgerItemInput {
  direction?: LedgerDirection
  amount_cents: number
  category: string
  title?: string
  note?: string
  account?: string
  start_date?: string
  end_date?: string
  is_large?: boolean
  exclude_from_stats?: boolean
  source?: LedgerSource
}

export interface LedgerBatchInput {
  title?: string
  direction?: LedgerDirection
  start_date?: string
  end_date?: string
  reported_total_cents?: number
  reconcile_existing?: boolean
  account?: string
  note?: string
  source?: LedgerSource
  breakdown_items?: LedgerItemInput[]
  extra_items?: LedgerItemInput[]
}

export interface LedgerReceipt {
  group_id?: number
  title: string
  direction: LedgerDirection
  start_date: string
  end_date: string
  reported_total_cents: number
  existing_deducted_cents: number
  remainder_cents: number
  total_added_cents: number
  effective_total_cents: number
  entries: LedgerEntry[]
}

export interface LedgerBatchResult {
  group?: LedgerGroup
  entries: LedgerEntry[]
  receipt: LedgerReceipt
}

export interface LedgerDeleteSnapshot {
  group?: LedgerGroup
  entries: LedgerEntry[]
}

export interface LedgerOverview {
  start_date: string
  end_date: string
  mode: 'prorated' | 'recorded'
  exclude_large: boolean
  summary: {
    net_expense_cents: number
    gross_expense_cents: number
    refund_cents: number
    income_cents: number
    net_balance_cents: number
    daily_avg_expense_cents: number
    prev_net_expense_cents: number
    prev_income_cents: number
    prev_net_balance_cents: number
    expense_delta_pct: number
    income_delta_pct: number
    itemized_expense_cents: number
    unitemized_expense_cents: number
    itemized_ratio_pct: number
    large_expense_cents: number
    excluded_expense_cents: number
    entry_count: number
    days: number
  }
  budget: {
    month: string
    total_budget_id?: number
    total_limit_cents: number
    month_spent_cents: number
    remaining_cents: number
    pct: number
    days_in_month: number
    days_elapsed: number
    days_remaining: number
    safe_daily_cents: number
    projected_month_cents: number
    warn: boolean
    over_budget: boolean
    category_budgets: {
      id: number
      month: string
      category: string
      limit_cents: number
      spent_cents: number
      pct: number
      over_budget: boolean
    }[]
  }
  segment_names: string[]
  daily: {
    date: string
    expense_cents: number
    income_cents: number
    balance_cents: number
    prev_expense_cents: number
    prev_income_cents: number
    prev_balance_cents: number
    prorated_expense_cents: number
    has_summary: boolean
    segments: number[]
  }[]
  events: { date: string; label: string }[]
  categories: {
    direction: string
    category: string
    color: string
    cents: number
    count: number
    pct: number
    is_summary: boolean
  }[]
  available_categories: LedgerCategoryDef[]
  budgets: LedgerBudget[]
  groups: LedgerGroup[]
  entries: LedgerEntry[]
}

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    // requestId 是服务器给这次请求的编号（响应头 X-Request-Id），复制诊断信息时带上，方便在服务器日志里找。
    public requestId = '',
    public path = '',
  ) {
    super(message)
    recordError({ time: new Date().toISOString(), status, code, message, requestId, path })
  }
}

const TOKEN_KEY = 'buugoo.token'

// IMP_KEY 是管理员临时登录到别人账号时用的令牌：只存在这个标签页里（sessionStorage），
// 不会顶掉自己在别的标签页里的登录，关掉标签页就没了。
const IMP_KEY = 'buugoo.imp'

// impersonating 报告这个标签页是不是管理员的临时登录。
export function impersonating(): boolean {
  try {
    return !!sessionStorage.getItem(IMP_KEY)
  } catch {
    return false
  }
}

// startImpersonation 在这个标签页里改用临时登录的令牌。
export function startImpersonation(token: string) {
  try {
    sessionStorage.setItem(IMP_KEY, token)
  } catch {
    // 存不下就没法临时登录。
  }
}

export const tokenStore = {
  get(): string {
    try {
      const imp = sessionStorage.getItem(IMP_KEY)
      if (imp) return imp
      return localStorage.getItem(TOKEN_KEY) ?? ''
    } catch {
      return ''
    }
  },
  set(token: string) {
    try {
      // 临时登录的标签页里退出或令牌失效，只结束临时登录，不动自己保存的登录。
      if (sessionStorage.getItem(IMP_KEY)) {
        if (token) sessionStorage.setItem(IMP_KEY, token)
        else sessionStorage.removeItem(IMP_KEY)
        return
      }
      if (token) localStorage.setItem(TOKEN_KEY, token)
      else localStorage.removeItem(TOKEN_KEY)
    } catch {
      // 无痕模式等情况下无法持久化，仅本次会话有效。
    }
  },
}

let onUnauthorized: () => void = () => {}

// setUnauthorizedHandler 设置令牌失效时的回调（跳转登录页）。
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn
}

function headers(json: boolean): HeadersInit {
  const h: Record<string, string> = {}
  if (json) h['Content-Type'] = 'application/json'
  const t = tokenStore.get()
  if (t) h['Authorization'] = `Bearer ${t}`
  // 在这个浏览器登录了管理后台时带上，牛马助手据此决定能不能改系统设置。
  const c = getConsoleToken()
  if (c) h['X-Console-Token'] = c
  return h
}

async function toError(resp: Response): Promise<ApiError> {
  let code = 'http_error'
  let message = `请求失败（HTTP ${resp.status}）`
  try {
    const body = await resp.json()
    if (body?.error) {
      code = body.error.code ?? code
      message = body.error.message ?? message
    }
  } catch {
    // 非 JSON 响应（例如反向代理返回的错误页）。
  }
  if (resp.status === 401) onUnauthorized()
  if (resp.status === 502 || resp.status === 503 || resp.status === 504) {
    if (code === 'http_error') message = `没有收到布谷的回复（HTTP ${resp.status}）：可能是布谷的服务停了或在重启，也可能是前面的反向代理（Nginx、宝塔、Cloudflare）把错误换成了自己的页面`
  }
  return new ApiError(resp.status, code, message, resp.headers.get('X-Request-Id') ?? '', new URL(resp.url, location.href).pathname)
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let resp: Response
  try {
    resp = await fetch(`/api/v1${path}`, {
      method,
      headers: headers(body !== undefined),
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'network', '无法连接到服务器，请检查网络', '', `/api/v1${path}`)
  }
  if (!resp.ok) throw await toError(resp)
  if (resp.status === 204) return undefined as T
  return (await resp.json()) as T
}

// uploadFile 上传一个文件（聊天附件）。
async function uploadFile(file: File, signal?: AbortSignal): Promise<Attachment> {
  const form = new FormData()
  form.append('file', file, file.name)
  let resp: Response
  try {
    resp = await fetch('/api/v1/uploads', { method: 'POST', headers: headers(false), body: form, signal })
  } catch (e) {
    if ((e as Error).name === 'AbortError') throw e
    throw new ApiError(0, 'network', '上传失败，请检查网络')
  }
  if (!resp.ok) throw await toError(resp)
  return (await resp.json()) as Attachment
}

// fetchUpload 读取附件内容（需要登录令牌，不能直接用 <img src>）。
async function fetchUpload(id: number): Promise<Blob> {
  const resp = await fetch(`/api/v1/uploads/${id}`, { headers: headers(false) })
  if (!resp.ok) throw await toError(resp)
  return resp.blob()
}

// uploadCmsMedia 上传图床资源（使用管理后台令牌，不触发普通用户的未登录跳转）。
export async function uploadCmsMedia(token: string, file: File): Promise<CmsMedia> {
  const form = new FormData()
  form.append('file', file, file.name)
  const path = '/api/v1/console/cms/media'
  let resp: Response
  try {
    resp = await fetch(path, {
      method: 'POST',
      headers: { 'X-Console-Token': token },
      body: form,
    })
  } catch {
    throw new ApiError(0, 'network', '上传失败，请检查网络', '', path)
  }
  const reqId = resp.headers.get('X-Request-Id') ?? ''
  let body: { media?: CmsMedia; error?: { code?: string; message?: string } } | null = null
  try {
    body = await resp.json()
  } catch {
    // 非 JSON 响应
  }
  if (!resp.ok) {
    const code = body?.error?.code ?? 'http_error'
    const message = body?.error?.message ?? `上传失败（HTTP ${resp.status}）`
    throw new ApiError(resp.status, code, message, reqId, path)
  }
  if (!body?.media) {
    throw new ApiError(resp.status, 'invalid_response', '服务器返回的数据不完整', reqId, path)
  }
  return body.media
}

export const api = {
  uploadFile,
  fetchUpload,
  deleteUpload: (id: number) => request<void>('DELETE', `/uploads/${id}`),
  meta: () => request<Meta>('GET', '/meta'),
  login: (username: string, password: string) =>
    request<Session>('POST', '/auth/login', { username, password }),
  register: (input: { username: string; password: string; display_name?: string; invite_code?: string }) =>
    request<Session>('POST', '/auth/register', input),
  logoutAll: () => request<void>('POST', '/auth/logout-all'),
  changePassword: (old_password: string, new_password: string) =>
    request<Session>('POST', '/auth/password', { old_password, new_password }),
  me: () => request<{ user: User; quota: Quota; has_model: boolean; embedding_ready: boolean; impersonated?: boolean }>('GET', '/me'),
  conversations: () => request<{ conversations: Conversation[] }>('GET', '/conversations'),
  createConversation: (
    input: {
      title?: string
      model_id?: number | null
      thinking?: Thinking
      temporary?: boolean
      use_context?: boolean
      character_id?: number
      character_memory?: CharacterMemory
    } = {},
  ) => request<Conversation>('POST', '/conversations', input),
  updateConversation: (id: number, patch: { title?: string; model_id?: number | null; thinking?: Thinking; use_context?: boolean; pinned?: boolean }) =>
    request<Conversation>('PATCH', `/conversations/${id}`, patch),
  characters: () => request<{ characters: CharacterCard[]; max_runes: number }>('GET', '/characters'),
  character: (id: number) => request<CharacterDetail>('GET', `/characters/${id}`),
  createCharacter: (input: CharacterInput) => request<CharacterCard>('POST', '/characters', input),
  updateCharacter: (id: number, input: CharacterInput) => request<CharacterCard>('PUT', `/characters/${id}`, input),
  deleteCharacter: (id: number) => request<void>('DELETE', `/characters/${id}`),
  /** 角色卡的修改记录（自我进化或手动修改前的样子） */
  characterRevisions: (id: number) =>
    request<{ revisions: { id: number; note: string; created_at: string; runes: number }[] }>('GET', `/characters/${id}/revisions`),
  /** 公共卡不能改：按填写的内容另存为自己的副本，自己用原卡的对话都换成副本 */
  forkCharacter: (id: number, input: CharacterInput) => request<CharacterCard>('POST', `/characters/${id}/fork`, input),
  restoreCharacter: (id: number, rid: number) => request<CharacterCard>('POST', `/characters/${id}/revisions/${rid}/restore`),
  /** 解析粘贴或上传的角色卡（不保存） */
  parseCharacter: (text: string, filename = '') =>
    request<{ characters: CharacterCandidate[]; max_runes: number }>('POST', '/characters/parse', { text, filename }),
  /** 打开网址，解析出里面的角色卡（不保存） */
  fetchCharacters: (url: string) => request<{ characters: CharacterCandidate[]; max_runes: number }>('POST', '/characters/fetch', { url }),
  bgTasks: () => request<{ allowed: boolean; tasks: BgTask[]; default_budget: number; max_budget: number }>('GET', '/bg-tasks'),
  bgTask: (id: number) => request<BgTask>('GET', `/bg-tasks/${id}`),
  confirmBgTask: (id: number, budget = 0) => request<BgTask>('POST', `/bg-tasks/${id}/confirm`, { budget }),
  cancelBgTask: (id: number) => request<BgTask>('POST', `/bg-tasks/${id}/cancel`),
  resumeBgTask: (id: number) => request<BgTask>('POST', `/bg-tasks/${id}/resume`),
  pendingNotices: () => request<{ notices: Notice[] }>('GET', '/notices/pending'),
  readNotice: (id: number) => request<void>('POST', `/notices/${id}/read`),
  notices: () => request<{ notices: Notice[] }>('GET', '/notices'),
  apiAccess: () => request<{ allowed: boolean; keys?: APIKeyInfo[]; models?: APIModel[] }>('GET', '/api-access'),
  createAPIKey: (name: string) => request<{ key: string; info: APIKeyInfo }>('POST', '/api-keys', { name }),
  deleteAPIKey: (id: number) => request<void>('DELETE', `/api-keys/${id}`),
  deleteConversation: (id: number) => request<void>('DELETE', `/conversations/${id}`),
  /** 停止正在后台生成的回复（已经生成的部分会保存） */
  stopReply: (id: number) => request<void>('POST', `/conversations/${id}/stop`),
  /** 关页面时删掉临时对话（keepalive：页面关掉后请求也能发完） */
  discardConversation: (id: number) => {
    fetch(`/api/v1/conversations/${id}`, { method: 'DELETE', headers: headers(false), keepalive: true }).catch(() => {})
  },
  messages: (conversationId: number, beforeId = 0, limit = 50) =>
    request<{ conversation_id: number; messages: Message[]; has_more: boolean; generating?: boolean }>(
      'GET',
      `/conversations/${conversationId}/messages?limit=${limit}${beforeId ? `&before_id=${beforeId}` : ''}`,
    ),
  /** prices：计费开着时各公共模型现在的价格（元 / 百万 token）；peak：现在是不是高峰时段 */
  models: () =>
    request<{ models: ModelView[]; providers: ProviderView[]; prices?: Record<string, ModelPrice>; peak?: boolean }>('GET', '/models'),
  createProvider: (input: ProviderInput) => request<ProviderView>('POST', '/providers', input),
  updateProvider: (id: number, input: ProviderInput) => request<ProviderView>('PUT', `/providers/${id}`, input),
  deleteProvider: (id: number) => request<{ removed: number }>('DELETE', `/providers/${id}`),
  remoteModels: (id: number) => request<{ models: RemoteModel[] }>('GET', `/providers/${id}/remote`),
  addProviderModels: (id: number, models: { model: string; name?: string; vision: boolean; tools: boolean; thinking_style: ThinkingStyle; thinking_model?: string; context_tokens?: number }[], restricted: boolean) =>
    request<{ added: number }>('POST', `/providers/${id}/models`, { models, restricted }),
  createModel: (input: ModelInput) => request<ModelView>('POST', '/models', input),
  updateModel: (id: number, input: ModelInput) => request<ModelView>('PUT', `/models/${id}`, input),
  deleteModel: (id: number) => request<void>('DELETE', `/models/${id}`),
  /** 多选模型后一起改同一项设置（patch 里没写的项不改），或者一起删除 */
  batchModels: (ids: number[], patch: ModelPatch | null, del = false) =>
    request<{ done: number; failed: { id: number; name: string; error: string }[] }>('POST', '/models/batch', { ids, patch: patch ?? {}, delete: del }),
  setDefaultModel: (id: number) => request<void>('POST', `/models/${id}/default`),
  clearDefaultModel: () => request<void>('DELETE', '/models/default'),
  // 不带 input 时测试已保存的模型；带 input 时测试表单中的配置（id 为 0 表示尚未保存）。
  testModel: (id: number, input?: ModelInput) =>
    input && !id ? request<TestResult>('POST', '/models/test', input) : request<TestResult>('POST', `/models/${id}/test`, input),
  /** 辅助模型（管理员）：model_id 为 null 表示用配置文件里的 */
  utility: () => request<UtilityView>('GET', '/admin/utility'),
  setUtility: (modelId: number | null) => request<UtilityView>('PUT', '/admin/utility', { model_id: modelId }),
  embedding: () =>
    request<{ embedding: EmbeddingView; pending: number; counts: Record<string, number>; reembed: ReembedStatus }>(
      'GET',
      '/admin/embedding',
    ),
  setEmbedding: (input: EmbeddingInput) =>
    request<{ embedding: EmbeddingView; changed: boolean; pending: number }>('PUT', '/admin/embedding', input),
  testEmbedding: (input: EmbeddingInput) => request<TestResult>('POST', '/admin/embedding/test', input),
  reembedStatus: () => request<ReembedStatus>('GET', '/admin/embedding/reembed'),
  startReembed: (all = false) => request<ReembedStatus>('POST', '/admin/embedding/reembed', { all }),
  memories: (params: { type?: string; source?: string; q?: string; limit?: number; offset?: number }) => {
    const qs = new URLSearchParams()
    for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') qs.set(k, String(v))
    return request<{ memories: Memory[]; total: number }>('GET', `/memories?${qs}`)
  },
  deleteMemory: (id: number) => request<void>('DELETE', `/memories/${id}`),
  emotion: () => request<EmotionView>('GET', '/emotion'),
  resetEmotion: () => request<void>('DELETE', '/emotion'),
  invites: () => request<{ invites: Invite[] }>('GET', '/admin/invites'),
  createInvite: (input: { max_uses: number; ttl_hours: number; note: string }) =>
    request<Invite>('POST', '/admin/invites', input),
  deleteInvite: (id: number) => request<void>('DELETE', `/admin/invites/${id}`),
  reminders: () => request<{ reminders: Reminder[]; enabled: boolean; care: boolean; timezone: string }>('GET', '/reminders'),
  createReminder: (input: ReminderInput) => request<Reminder>('POST', '/reminders', input),
  updateReminder: (id: number, input: ReminderInput) => request<Reminder>('PUT', `/reminders/${id}`, input),
  pauseReminder: (id: number, pause: boolean) => request<Reminder>('POST', `/reminders/${id}/${pause ? 'pause' : 'resume'}`),
  cancelReminder: (id: number) => request<void>('DELETE', `/reminders/${id}`),
  profile: () => request<{ user: User; avatar_left: number; avatar_limit: number }>('GET', '/me/profile'),
  updateProfile: (display_name: string) => request<{ user: User }>('PUT', '/me/profile', { display_name }),
  regenerateAvatar: () => request<{ user: User; avatar_left: number }>('POST', '/me/avatar'),
  setProactive: (on: boolean) => request<{ on: boolean }>('PUT', '/me/proactive', { on }),
  context: (conversationId: number) => request<ContextStatus>('GET', `/conversations/${conversationId}/context`),
  compact: (conversationId: number) => request<ContextStatus>('POST', `/conversations/${conversationId}/compact`),
  latestMessage: (conversationId: number) => request<{ latest_id: number }>('GET', `/conversations/${conversationId}/latest`),
  channels: () => request<{ channels: ChannelInfo[]; bindings: Binding[]; weixin: WeixinUser | null }>('GET', '/channels'),
  weixinLogin: () => request<WeixinLogin>('POST', '/channels/weixin/login'),
  weixinLogout: () => request<void>('POST', '/channels/weixin/logout'),
  bindCode: () => request<{ code: string; expires_at: string }>('POST', '/channels/code'),
  unbind: (id: number) => request<void>('DELETE', `/channels/bindings/${id}`),
  billing: () => request<{ account: BillingAccount; quota: Quota; plans: Plan[]; labels: Record<string, string> }>('GET', '/billing'),
  redeem: (code: string) => request<{ message: string }>('POST', '/billing/redeem', { code }),
  diagnostics: () => request<{ server: Record<string, unknown>; recent: DiagEntry[] }>('GET', '/diagnostics'),
  memos: () => request<{ pages: MemoPageInfo[] }>('GET', '/memos'),
  memo: (id: number) => request<MemoPage>('GET', `/memos/${id}`),
  createMemo: (title: string, content = '') => request<MemoPage>('POST', '/memos', { title, content }),
  updateMemo: (id: number, patch: { title?: string; content?: string }) => request<MemoPage>('PUT', `/memos/${id}`, patch),
  deleteMemo: (id: number) => request<void>('DELETE', `/memos/${id}`),
  deleteMessage: (conversationId: number, id: number) => request<void>('DELETE', `/conversations/${conversationId}/messages/${id}`),
  openCodeCatalog: () =>
    request<{ models: { id: string; name: string; vision?: boolean; free?: boolean; note?: string }[]; mine: string[]; date: string }>('GET', '/opencode/catalog'),
  removeMyOpenCode: (models: string[]) => request<{ removed: number }>('POST', '/opencode/mine/remove', { models }),
  addMyOpenCode: (apiKey: string, models: string[]) => request<{ added: number; updated: number }>('POST', '/opencode/mine', { api_key: apiKey, models }),
  todos: () => request<{ items: Todo[] }>('GET', '/todos'),
  createTodo: (input: { title: string; note?: string; due?: string }) => request<Todo>('POST', '/todos', input),
  updateTodo: (id: number, patch: TodoInput) => request<Todo>('PUT', `/todos/${id}`, patch),
  deleteTodo: (id: number) => request<void>('DELETE', `/todos/${id}`),
  clearDoneTodos: () => request<{ deleted: number }>('POST', '/todos/clear-done'),
  compactMemories: () => request<CompactReport>('POST', '/memories/compact'),
  extensions: () => request<{ extensions: Extension[] }>('GET', '/me/extensions'),
  toggleExtension: (kind: Extension['kind'], name: string, enabled: boolean) =>
    request<void>('PUT', '/me/extensions', { kind, name, enabled }),
  agent: () => request<AgentState>('GET', '/agent'),
  agentSend: (content: string) => request<AgentMessage>('POST', '/agent/messages', { content }),
  agentConfirm: (id: number, options?: Record<string, boolean>) =>
    request<AgentAction>('POST', `/agent/actions/${id}/confirm`, options ? { options } : undefined),
  agentCancel: (id: number) => request<AgentAction>('POST', `/agent/actions/${id}/cancel`),
  agentModel: (id: number | null) => request<void>('PUT', '/agent/model', { id }),
  agentClear: () => request<void>('DELETE', '/agent'),
  presets: () => request<{ current: string; presets: PersonaPreset[] }>('GET', '/persona/presets'),
  setPreset: (id: string) => request<{ current: string }>('PUT', '/persona/preset', { id }),
  files: (params: { kind?: string; limit?: number; offset?: number }) => {
    const qs = new URLSearchParams()
    for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') qs.set(k, String(v))
    return request<{ files: FileItem[]; total: number; usage: Usage }>('GET', `/files?${qs}`)
  },
  usage: () => request<Usage>('GET', '/files/usage'),
  deleteFiles: (input: { ids: number[] } | { older_than_days: number }) =>
    request<{ deleted: number; usage: Usage }>('POST', '/files/delete', input),
  cmsHome: () => request<{ config: CmsHomeConfig; is_default: boolean }>('GET', '/cms/home'),
  cmsPosts: (params: CmsPublicPostsParams = {}) => {
    const qs = new URLSearchParams()
    if (params.category) qs.set('category', params.category)
    if (params.tag) qs.set('tag', params.tag)
    if (params.q) qs.set('q', params.q)
    if (params.featured) qs.set('featured', 'true')
    if (params.limit !== undefined && params.limit > 0) qs.set('limit', String(params.limit))
    const query = qs.toString()
    return request<CmsPostListResponse>('GET', `/cms/posts${query ? `?${query}` : ''}`)
  },
  cmsPost: (slug: string) =>
    request<CmsPostDetailResponse>('GET', `/cms/posts/${encodeURIComponent(slug)}`),
  recordCmsPostView: (slug: string) =>
    request<{ view_count: number; counted: boolean }>('POST', `/cms/posts/${encodeURIComponent(slug)}/view`),
  ledgerOverview: (params: { start_date?: string; end_date?: string; exclude_large?: boolean; mode?: 'prorated' | 'recorded' } = {}) => {
    const qs = new URLSearchParams()
    if (params.start_date) qs.set('start_date', params.start_date)
    if (params.end_date) qs.set('end_date', params.end_date)
    if (params.exclude_large) qs.set('exclude_large', '1')
    if (params.mode) qs.set('mode', params.mode)
    const query = qs.toString()
    return request<LedgerOverview>('GET', `/ledger/overview${query ? `?${query}` : ''}`)
  },
  ledgerCreateBatch: (input: LedgerBatchInput) => request<LedgerBatchResult>('POST', '/ledger/batches', input),
  ledgerSplitGroup: (groupId: number, item: LedgerItemInput) => request<LedgerBatchResult>('POST', `/ledger/groups/${groupId}/split`, item),
  ledgerUpdateEntry: (id: number, patch: Partial<LedgerItemInput> & { adjust_remainder?: boolean }) =>
    request<LedgerEntry>('PUT', `/ledger/entries/${id}`, patch),
  ledgerDeleteEntry: (id: number) => request<LedgerDeleteSnapshot>('DELETE', `/ledger/entries/${id}`),
  ledgerDeleteGroup: (id: number) => request<LedgerDeleteSnapshot>('DELETE', `/ledger/groups/${id}`),
  ledgerRestore: (snapshot: LedgerDeleteSnapshot) => request<{ ok: boolean }>('POST', '/ledger/restore', snapshot),
  ledgerUpsertBudget: (input: { month?: string; category?: string; limit_cents: number }) =>
    request<LedgerBudget>('PUT', '/ledger/budgets', input),
  ledgerDeleteBudget: (id: number) => request<void>('DELETE', `/ledger/budgets/${id}`),
  ledgerCreateCategory: (input: { direction: 'expense' | 'income'; name: string; color?: string }) =>
    request<LedgerCategoryDef>('POST', '/ledger/categories', input),
  ledgerDeleteCategory: (id: number) => request<void>('DELETE', `/ledger/categories/${id}`),
  ledgerExportBlob: async (format: 'csv' | 'json', startDate?: string, endDate?: string): Promise<Blob> => {
    const qs = new URLSearchParams({ format })
    if (startDate) qs.set('start_date', startDate)
    if (endDate) qs.set('end_date', endDate)
    const resp = await fetch(`/api/v1/ledger/export?${qs}`, { headers: headers(false) })
    if (!resp.ok) throw await toError(resp)
    return resp.blob()
  },
}

export interface ChatHandlers {
  onStart?: (data: {
    conversation: Conversation
    user_message: Message
    assistant_message_id: number
    model: { id: number; name: string }
  }) => void
  onMemories?: (memories: UsedMemory[]) => void
  onReasoning?: (text: string) => void
  onDelta: (text: string) => void
  onTool?: (ev: ToolEvent) => void
}

// sendChat 发送消息并解析 SSE 事件流。正常结束时返回最终的助手消息。
export function sendChat(
  conversationId: number,
  content: string,
  attachmentIds: number[],
  h: ChatHandlers,
  signal?: AbortSignal,
): Promise<Message> {
  return streamChat('/api/v1/chat', { conversation_id: conversationId, content, attachment_ids: attachmentIds, stream: true }, h, signal)
}

// regenerateChat 重新生成对话里最后一条回复，事件和 sendChat 一样。
export function regenerateChat(conversationId: number, h: ChatHandlers, signal?: AbortSignal): Promise<Message> {
  return streamChat(`/api/v1/conversations/${conversationId}/regenerate`, {}, h, signal)
}

// followChat 接上一段正在后台生成的回复：先收到已经生成的部分，再接着收。没有在生成的回复时返回 null。
export async function followChat(conversationId: number, h: ChatHandlers, signal?: AbortSignal): Promise<Message | null> {
  return streamChat(`/api/v1/conversations/${conversationId}/live`, undefined, h, signal)
}

// isLostStream 报告是不是连接断了（手机切到后台、网络断开）：回复还在服务器上生成，可以重新接上。
export function isLostStream(e: unknown) {
  return e instanceof ApiError && (e.code === 'network' || e.code === 'stream')
}

async function streamChat(url: string, body: unknown, h: ChatHandlers, signal?: AbortSignal): Promise<Message>
async function streamChat(url: string, body: undefined, h: ChatHandlers, signal?: AbortSignal): Promise<Message | null>
async function streamChat(url: string, body: unknown, h: ChatHandlers, signal?: AbortSignal): Promise<Message | null> {
  let resp: Response
  try {
    resp = await fetch(url, {
      method: body === undefined ? 'GET' : 'POST',
      headers: headers(body !== undefined),
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    })
  } catch (e) {
    if ((e as Error).name === 'AbortError') throw e
    throw new ApiError(0, 'network', '无法连接到服务器，请检查网络')
  }
  if (!resp.ok) throw await toError(resp)
  if (resp.status === 204) return null
  if (!resp.body) throw new ApiError(0, 'stream', '浏览器不支持流式响应')

  const reader = resp.body.getReader()
  const decoder = new TextDecoder()
  let buf = ''
  let final: Message | null = null
  for (;;) {
    let chunk: ReadableStreamReadResult<Uint8Array>
    try {
      chunk = await reader.read()
    } catch (e) {
      if ((e as Error).name === 'AbortError') throw e
      throw new ApiError(0, 'network', '连接断开了', resp.headers.get('X-Request-Id') ?? '', url)
    }
    const { value, done } = chunk
    if (done) break
    buf += decoder.decode(value, { stream: true })
    let idx: number
    while ((idx = buf.indexOf('\n\n')) >= 0) {
      const raw = buf.slice(0, idx)
      buf = buf.slice(idx + 2)
      let event = 'message'
      const data: string[] = []
      for (const line of raw.split('\n')) {
        if (line.startsWith(':')) continue
        if (line.startsWith('event:')) event = line.slice(6).trim()
        else if (line.startsWith('data:')) data.push(line.slice(5).trimStart())
      }
      if (data.length === 0) continue
      const payload = JSON.parse(data.join('\n'))
      switch (event) {
        case 'start':
          h.onStart?.(payload)
          break
        case 'memories':
          h.onMemories?.(payload.memories ?? [])
          break
        case 'reasoning':
          h.onReasoning?.(payload.text)
          break
        case 'tool':
          h.onTool?.(payload)
          break
        case 'delta':
          h.onDelta(payload.text)
          break
        case 'done':
          final = payload.message
          break
        case 'error':
          throw new ApiError(502, payload.error?.code ?? 'error', payload.error?.message ?? '生成失败', resp.headers.get('X-Request-Id') ?? '', '/api/v1/chat')
      }
    }
  }
  if (!final) throw new ApiError(0, 'stream', '连接意外中断，回复可能不完整', resp.headers.get('X-Request-Id') ?? '', '/api/v1/chat')
  return final
}
