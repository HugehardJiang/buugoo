// 公开站点共享状态与首页配置缓存：让官网首页、文章列表页与文章详情页共用同一套主题变量、
// 顶栏配置与渐进模糊状态，避免路由切换时顶栏重新拉取或闪烁割裂。
import { computed, ref } from 'vue'
import {
  api,
  type CmsHomeConfig,
  type CmsHomeSection,
  type CmsHomeSectionId,
  type CmsPostDetailResponse,
  type CmsPostListResponse,
  type CmsPublicPostsParams,
} from './api'
import { prefetchRouteByName } from './router'
import { needsLogin, session } from './session'

export const VALID_SECTION_IDS: readonly CmsHomeSectionId[] = [
  'hero',
  'showcase',
  'news',
  'capabilities',
  'spotlight',
  'custom',
  'footer',
]

export function buildDefaultHomeConfig(siteName: string, fallbackTitle: string, fallbackTagline: string): CmsHomeConfig {
  const safeName = siteName.trim() || '布谷'
  const heroTitle = fallbackTitle.trim() || `${safeName}，一个真的\n记得你的 AI 朋友`
  const heroSubtitle =
    fallbackTagline.trim() ||
    '像老朋友一样自然相处：记得你说过的细节，有自己的情绪与脾气，到了时间会主动来找你。'

  return {
    theme: {
      canvas_color: '#ffffff',
      accent_color: '#5b7a4a',
      hero_glow_primary: '#8fa67f',
      hero_glow_secondary: '#bcd1ca',
      hero_height: 'full',
      header_blur: true,
      font_style: 'sans',
      card_radius: 24,
    },
    header: {
      brand_name: '',
      nav_links: [
        { label: '能力', url: '#capabilities' },
        { label: '项目', url: '/projects' },
        { label: '文章', url: '/posts' },
      ],
      primary_cta_label: '',
      primary_cta_url: '',
      secondary_cta_label: '',
      secondary_cta_url: '',
    },
    sections: [
      { id: 'hero', label: '首屏主视觉', visible: true },
      { id: 'showcase', label: '焦点展示卡', visible: true },
      { id: 'news', label: '最新动态', visible: true },
      { id: 'capabilities', label: '能力与生态', visible: true },
      { id: 'spotlight', label: '真实相处舞台', visible: true },
      { id: 'custom', label: '自定义内容', visible: true },
      { id: 'footer', label: '页脚', visible: true },
    ],
    hero: {
      title: heroTitle,
      subtitle: heroSubtitle,
      primary_label: `开始认识${safeName}`,
      primary_url: '/login?tab=register',
      secondary_label: '阅读最新文章',
      secondary_url: '/posts',
      bg_image_url: '',
      bg_overlay: 28,
    },
    showcase: {
      cards: [
        {
          id: 'memory',
          title: '长期记忆引擎',
          subtitle: '跨对话自然记住你说过的细节与人际关系',
          theme: 'dark',
          image_url: '',
          primary_label: '了解能力',
          primary_url: '#capabilities',
          secondary_label: '开始体验',
          secondary_url: '/login?tab=register',
        },
        {
          id: 'emotion',
          title: '有脾气的情绪系统',
          subtitle: '会开心、担心、想念，也能自由切换六种性格',
          theme: 'olive',
          image_url: '',
          primary_label: '看相处片段',
          primary_url: '#spotlight',
          secondary_label: '开始体验',
          secondary_url: '/login?tab=register',
        },
        {
          id: 'arena',
          title: 'BuugooArena 盲测竞技场',
          subtitle: '布谷旗下免登录真人双盲评测站，测测谁更像活人',
          theme: 'dark',
          image_url: '',
          primary_label: '查看实时总榜',
          primary_url: 'https://arena.buugoo.com',
          secondary_label: '去盲测一局',
          secondary_url: 'https://arena.buugoo.com/arena',
        },
        {
          id: 'channels',
          title: '微信、QQ 与多端同步',
          subtitle: '网页与聊天软件共用记忆、提醒和文件工具',
          theme: 'mist',
          image_url: '',
          primary_label: '了解更多',
          primary_url: '#capabilities',
          secondary_label: '开始聊天',
          secondary_url: '/login',
        },
      ],
    },
    news: {
      title: '最新动态',
      view_all_label: '查看全部文章',
      view_all_url: '/posts',
      category: '',
      limit: 6,
    },
    capabilities: {
      title: '能力与生态',
      subtitle: '围绕长期陪伴打磨的每一处细节',
      cta_label: '阅读使用指南',
      cta_url: '/posts',
      items: [
        {
          id: 'cap-memory',
          icon: 'brain',
          badge: '',
          title: '长期记忆',
          description: `你说过的人、事和偏好，${safeName}会悄悄记在心里，下次聊到时自然接上，也能随时翻开整理或删除。`,
          links_heading: '适用场景',
          links: [
            { label: '跨对话共用记忆', url: '#spotlight' },
            { label: '记忆整理与合并', url: '/posts' },
          ],
          learn_more_label: '了解更多',
          learn_more_url: '#spotlight',
        },
        {
          id: 'cap-emotion',
          icon: 'sparkle',
          badge: '新',
          title: '情绪与性格',
          description: '有自己的开心、担心和想念，提供六种可随时切换的相处性格，换了性格也不会忘掉旧回忆。',
          links_heading: '相处方式',
          links: [
            { label: '真实相处演示', url: '#spotlight' },
            { label: '立即开始对话', url: '/login?tab=register' },
          ],
          learn_more_label: '了解更多',
          learn_more_url: '#spotlight',
        },
        {
          id: 'cap-remind',
          icon: 'clock',
          badge: '',
          title: '提醒与定时任务',
          description: '到点提醒只是基础，更能按每天、每周或自定义周期主动联网搜索、整理结果并按时发给你。',
          links_heading: '常用指令',
          links: [
            { label: '一次与周期提醒', url: '#spotlight' },
            { label: '定时联网简报', url: '/posts' },
          ],
          learn_more_label: '了解更多',
          learn_more_url: '#spotlight',
        },
        {
          id: 'cap-memo',
          icon: 'note',
          badge: '',
          title: '备忘录与待办',
          description: '聊到一半顺口说一句，自动归类写进多页备忘录或待办清单，网页端同样可直接查看编辑。',
          links_heading: '随时记录',
          links: [
            { label: '多页长期保存', url: '/login' },
            { label: '阅读使用技巧', url: '/posts' },
          ],
          learn_more_label: '了解更多',
          learn_more_url: '/posts',
        },
        {
          id: 'cap-arena',
          icon: 'globe',
          badge: '',
          title: 'BuugooArena 评测站',
          description: '布谷旗下免登录大模型真人双盲竞技场，剥离提示词包装，实测各模型中文原生表达与帕累托性价比。',
          links_heading: '直达榜单',
          links: [
            { label: '网感与接梗', url: 'https://arena.buugoo.com/' },
            { label: '说人话', url: 'https://arena.buugoo.com/?col=plain' },
            { label: '直接参与盲测', url: 'https://arena.buugoo.com/arena' },
          ],
          learn_more_label: '访问评测站',
          learn_more_url: 'https://arena.buugoo.com',
        },
      ],
    },
    spotlight: {
      title: '真实相处',
      subtitle: '不是有问必答的工具，而是懂分寸的朋友',
      cta_label: '立即体验',
      cta_url: '/login?tab=register',
      items: [
        {
          id: 'spot-memory',
          title: '上周说过的话，今天还记得',
          description: '不需要重复交代背景，也不必写冗长提示词。聊起近况时，它自然知道你在意的事情，并顺手设好到点提醒。',
          stage_type: 'chat-demo',
          image_url: '',
          stage_title: '记忆与提醒联动',
          stage_body: '自动关联过往对话中的重要事件，在合适的节点主动设好提醒。',
          stage_cta_label: `和${safeName}打个招呼`,
          stage_cta_url: '/login?tab=register',
        },
        {
          id: 'spot-arena',
          title: 'BuugooArena 真人双盲评测',
          description: '常见跑分测不出谁接得住梗、谁会好好说话。我们开放了匿名双盲评测站，用独立 Elo 积分与帕累托前沿曲线看清模型真实手感。',
          stage_type: 'arena-preview',
          image_url: '',
          stage_title: '匿名双盲 · 实时排榜',
          stage_body: '零系统提示词干扰，直接对比两个模型的中文原生表达，免登录即可投票或围观榜单。',
          stage_cta_label: '访问 BuugooArena',
          stage_cta_url: 'https://arena.buugoo.com',
        },
        {
          id: 'spot-proactive',
          title: '到了时间，它会主动找你',
          description: '支持微信、QQ、Telegram 与网页端同步。无论是半小时后的活动提醒，还是每天早八点的新闻简报，都会准时送到你手边。',
          stage_type: 'editorial',
          image_url: '',
          stage_title: '主动关怀，但懂得边界',
          stage_body: '所有提醒、定时任务与主动问候都可在设置里一键开关、暂停或修改，聊天节奏始终由你掌握。',
          stage_cta_label: '查看全部文章',
          stage_cta_url: '/posts',
        },
        {
          id: 'spot-start',
          title: '三步开始，认识新朋友',
          description: '第一步创建账号，第二步挑一种顺眼的性格预设，第三步随便说一句近况。需要连微信或 QQ 时，扫码即可同步全部记忆。',
          stage_type: 'editorial',
          image_url: '',
          stage_title: '一分钟完成上手',
          stage_body: '无需折腾复杂参数，打开网页即可直接对话；你的记忆、情绪与备忘录随时可查看、编辑或清空。',
          stage_cta_label: '立即开始',
          stage_cta_url: '/login?tab=register',
        },
      ],
    },
    custom_blocks: [],
    footer: {
      show_cta_bar: true,
      cta_heading: `准备好认识${safeName}了吗`,
      cta_note: '和它聊过的内容只属于你自己，记忆与心情随时可翻开查看或删除。',
      cta_placeholder: '说一句「你好」开始第一段对话',
      cta_button_label: '立即开始',
      cta_button_url: '/login?tab=register',
      mission: '做有温度、记得住、\n也守得住边界的 AI 朋友',
      columns: [
        {
          title: '产品与能力',
          links: [
            { label: '核心能力', url: '#capabilities', icon: 'sparkle' },
            { label: '真实相处', url: '#spotlight', icon: 'message' },
            { label: '登录工作台', url: '/login', icon: 'settings' },
          ],
        },
        {
          title: '文章与动态',
          links: [
            { label: '全部文章', url: '/posts', icon: 'book' },
            { label: '最新动态', url: '#news', icon: 'note' },
            { label: 'RSS 订阅', url: '/rss.xml', icon: 'link' },
          ],
        },
        {
          title: '旗下生态',
          links: [
            { label: '项目作品', url: '/projects', icon: 'grid' },
            { label: 'BuugooArena 总榜', url: 'https://arena.buugoo.com', icon: 'globe' },
            { label: '网感与接梗榜单', url: 'https://arena.buugoo.com/', icon: 'star' },
            { label: '说人话榜单', url: 'https://arena.buugoo.com/?col=plain', icon: 'message' },
            { label: '参与匿名盲测', url: 'https://arena.buugoo.com/arena', icon: 'code' },
          ],
        },
      ],
      bottom_note: `和${safeName}聊的内容只属于你自己：记忆和心情可以在设置里翻开查看，也可以随时删除。`,
      bottom_links: [
        { label: '项目作品', url: '/projects' },
        { label: '文章专栏', url: '/posts' },
        { label: 'RSS 订阅', url: '/rss.xml' },
        { label: 'BuugooArena', url: 'https://arena.buugoo.com' },
      ],
    },
  }
}

function normalizeSections(raw: CmsHomeSection[] | undefined, fallback: CmsHomeSection[]): CmsHomeSection[] {
  if (!Array.isArray(raw) || raw.length === 0) return fallback
  const fallbackMap = new Map(fallback.map((s) => [s.id, s]))
  const seen = new Set<CmsHomeSectionId>()
  const out: CmsHomeSection[] = []
  for (const item of raw) {
    if (!item || !VALID_SECTION_IDS.includes(item.id) || seen.has(item.id)) continue
    seen.add(item.id)
    out.push({
      id: item.id,
      label: item.label || fallbackMap.get(item.id)?.label || item.id,
      visible: Boolean(item.visible),
    })
  }
  for (const def of fallback) {
    if (!seen.has(def.id)) out.push(def)
  }
  return out
}

const remoteConfig = ref<CmsHomeConfig | null>(null)
export const publicHomeLoaded = ref(false)
let inflightLoad: Promise<void> | null = null

export async function ensurePublicHomeConfig(force = false): Promise<void> {
  if (publicHomeLoaded.value && !force) return
  if (inflightLoad && !force) return inflightLoad
  inflightLoad = (async () => {
    try {
      const res = await api.cmsHome()
      if (res?.config) {
        remoteConfig.value = res.config
        publicHomeLoaded.value = true
      }
    } catch {
      // 接口异常时继续保留本地默认配置，保证公开页零闪烁可用。
    } finally {
      inflightLoad = null
    }
  })()
  return inflightLoad
}

const metaName = computed(() => session.meta?.name?.trim() || '布谷')
const metaTitle = computed(() => session.meta?.home?.title?.trim() || '')
const metaTagline = computed(() => session.meta?.home?.tagline?.trim() || '')

export const publicHomeConfig = computed<CmsHomeConfig>(() => {
  const def = buildDefaultHomeConfig(metaName.value, metaTitle.value, metaTagline.value)
  const raw = remoteConfig.value
  if (!raw) return def
  return {
    theme: { ...def.theme, ...(raw.theme ?? {}) },
    header: {
      ...def.header,
      ...(raw.header ?? {}),
      nav_links: Array.isArray(raw.header?.nav_links) ? raw.header.nav_links : def.header.nav_links,
    },
    sections: normalizeSections(raw.sections, def.sections),
    hero: { ...def.hero, ...(raw.hero ?? {}) },
    showcase: {
      cards: Array.isArray(raw.showcase?.cards) ? raw.showcase.cards : def.showcase.cards,
    },
    news: { ...def.news, ...(raw.news ?? {}) },
    capabilities: {
      ...def.capabilities,
      ...(raw.capabilities ?? {}),
      items: Array.isArray(raw.capabilities?.items) ? raw.capabilities.items : def.capabilities.items,
    },
    spotlight: {
      ...def.spotlight,
      ...(raw.spotlight ?? {}),
      items: Array.isArray(raw.spotlight?.items) ? raw.spotlight.items : def.spotlight.items,
    },
    custom_blocks: Array.isArray(raw.custom_blocks) ? raw.custom_blocks : def.custom_blocks,
    footer: {
      ...def.footer,
      ...(raw.footer ?? {}),
      columns: Array.isArray(raw.footer?.columns) ? raw.footer.columns : def.footer.columns,
      bottom_links: Array.isArray(raw.footer?.bottom_links) ? raw.footer.bottom_links : def.footer.bottom_links,
    },
  }
})

export const publicBrandName = computed(() => publicHomeConfig.value.header.brand_name?.trim() || metaName.value)
export const isPublicSerifTheme = computed(() => publicHomeConfig.value.theme.font_style === 'serif')

export function safeHexColor(raw: string | undefined, fallback: string): string {
  const s = (raw ?? '').trim()
  if (/^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/.test(s)) return s
  return fallback
}

export function hexToRgbTuple(hex: string): string {
  const clean = hex.replace('#', '')
  const full = clean.length === 3 ? clean.split('').map((c) => c + c).join('') : clean
  const num = Number.parseInt(full, 16)
  if (Number.isNaN(num)) return '255, 255, 255'
  const r = (num >> 16) & 255
  const g = (num >> 8) & 255
  const b = num & 255
  return `${r}, ${g}, ${b}`
}

export const publicCardRadius = computed(() => {
  const n = Number(publicHomeConfig.value.theme.card_radius)
  if (!Number.isFinite(n)) return 24
  return Math.min(32, Math.max(16, Math.round(n)))
})

export const publicThemeStyle = computed(() => {
  const t = publicHomeConfig.value.theme
  const canvas = safeHexColor(t.canvas_color, '#ffffff')
  const accent = safeHexColor(t.accent_color, '#5b7a4a')
  const glow1 = safeHexColor(t.hero_glow_primary, '#8fa67f')
  const glow2 = safeHexColor(t.hero_glow_secondary, '#bcd1ca')
  return {
    '--dm-canvas': canvas,
    '--dm-canvas-rgb': hexToRgbTuple(canvas),
    '--dm-accent': accent,
    '--dm-accent-rgb': hexToRgbTuple(accent),
    '--dm-glow-1': glow1,
    '--dm-glow-1-rgb': hexToRgbTuple(glow1),
    '--dm-glow-2': glow2,
    '--dm-glow-2-rgb': hexToRgbTuple(glow2),
    '--dm-radius': `${publicCardRadius.value}px`,
  }
})

export type LinkTarget =
  | { kind: 'none'; href: '' }
  | { kind: 'hash'; href: string; hashId: string }
  | { kind: 'route'; href: string }
  | { kind: 'native'; href: string }
  | { kind: 'external'; href: string }

export function safeMediaUrl(raw?: string): string {
  const u = (raw ?? '').trim()
  if (!u || /[\u0000-\u001f\u007f]/.test(u)) return ''
  if (u.startsWith('/') && !u.startsWith('//')) return u
  if (/^https?:\/\//i.test(u)) return u
  return ''
}

export function resolvePublicLink(raw?: string): LinkTarget {
  const u = (raw ?? '').trim()
  if (!u || /[\u0000-\u001f\u007f]/.test(u)) return { kind: 'none', href: '' }
  if (u.startsWith('#')) {
    const id = u.slice(1).trim()
    if (/^[a-zA-Z][a-zA-Z0-9_-]*$/.test(id)) return { kind: 'hash', href: `#${id}`, hashId: id }
    return { kind: 'none', href: '' }
  }
  if (u.startsWith('/') && !u.startsWith('//')) {
    if (/\.(xml|txt|json)$/i.test(u) || u.startsWith('/api/')) {
      return { kind: 'native', href: u }
    }
    return { kind: 'route', href: u }
  }
  if (/^https?:\/\//i.test(u)) {
    return { kind: 'external', href: u }
  }
  return { kind: 'none', href: '' }
}

export function resolveAuthAwareUrl(rawUrl: string | undefined, fallbackForGuest: string): LinkTarget {
  const isLoggedIn = !needsLogin()
  const canRegister = (session.meta?.registration ?? 'closed') !== 'closed'
  const candidate = (rawUrl ?? '').trim() || fallbackForGuest
  if (isLoggedIn && (candidate === '/login' || candidate.startsWith('/login?'))) {
    return { kind: 'route', href: '/' }
  }
  if (!canRegister && candidate.startsWith('/login?tab=register')) {
    return { kind: 'route', href: '/login' }
  }
  return resolvePublicLink(candidate)
}

// 顶栏跨路由共享交互状态
export const publicHeaderScrolled = ref(false)
export const publicHeaderTransparent = ref(false)
export const pendingWelcomeHash = ref('')

// ===== 公开文章共享缓存、预取引擎与阅读量格式化 =====
const POSTS_LIST_TTL_MS = 60_000
const POSTS_LIST_MAX = 40
const POST_DETAIL_TTL_MS = 120_000
const POST_DETAIL_MAX = 60

interface CacheEntry<T> {
  data: T
  expiresAt: number
}

const postsCache = new Map<string, CacheEntry<CmsPostListResponse>>()
const postsInflight = new Map<string, Promise<CmsPostListResponse>>()
const postDetailCache = new Map<string, CacheEntry<CmsPostDetailResponse>>()
const postDetailInflight = new Map<string, Promise<CmsPostDetailResponse>>()

/** 格式化文章阅读量：无效或小于 0 返回 '0'，万以下返回整数，万及以上保留一位小数。 */
export function formatViewCount(n?: number | null): string {
  if (typeof n !== 'number' || !Number.isFinite(n) || n < 0) return '0'
  const count = Math.floor(n)
  if (count < 10000) return String(count)
  return `${(count / 10000).toFixed(1).replace(/\.0$/, '')} 万`
}

function normalizePostsParams(params: CmsPublicPostsParams = {}): CmsPublicPostsParams {
  const out: CmsPublicPostsParams = {}
  const category = params.category?.trim()
  const tag = params.tag?.trim()
  const q = params.q?.trim()
  if (category) out.category = category
  if (tag) out.tag = tag
  if (q) out.q = q
  if (params.featured) out.featured = true
  if (params.limit !== undefined && params.limit > 0) out.limit = Math.trunc(params.limit)
  return out
}

function postsCacheKey(params: CmsPublicPostsParams = {}): string {
  const p = normalizePostsParams(params)
  return JSON.stringify([p.category ?? '', p.tag ?? '', p.q ?? '', p.featured ? 1 : 0, p.limit ?? 0])
}

function getValidCache<T>(map: Map<string, CacheEntry<T>>, key: string): T | null {
  const entry = map.get(key)
  if (!entry) return null
  if (Date.now() > entry.expiresAt) {
    map.delete(key)
    return null
  }
  return entry.data
}

function setBoundedCache<T>(
  map: Map<string, CacheEntry<T>>,
  key: string,
  data: T,
  ttlMs: number,
  maxEntries: number,
): void {
  const now = Date.now()
  if (map.has(key)) map.delete(key)
  map.set(key, { data, expiresAt: now + ttlMs })
  if (map.size <= maxEntries) return
  // 先清理已过期条目，仍超出上限时按写入顺序淘汰最旧条目。
  for (const [k, v] of map) {
    if (v.expiresAt <= now) map.delete(k)
    if (map.size <= maxEntries) return
  }
  while (map.size > maxEntries) {
    const oldestKey = map.keys().next().value
    if (oldestKey === undefined) break
    map.delete(oldestKey)
  }
}

export function getCachedCmsPosts(params?: CmsPublicPostsParams): CmsPostListResponse | null {
  return getValidCache(postsCache, postsCacheKey(params))
}

export function fetchCmsPostsCached(
  params?: CmsPublicPostsParams,
  opts?: { force?: boolean },
): Promise<CmsPostListResponse> {
  const normalized = normalizePostsParams(params)
  const key = postsCacheKey(normalized)
  if (!opts?.force) {
    const cached = getValidCache(postsCache, key)
    if (cached) return Promise.resolve(cached)
    const pending = postsInflight.get(key)
    if (pending) return pending
  }
  const req = api
    .cmsPosts(normalized)
    .then((res) => {
      setBoundedCache(postsCache, key, res, POSTS_LIST_TTL_MS, POSTS_LIST_MAX)
      return res
    })
    .finally(() => {
      if (postsInflight.get(key) === req) postsInflight.delete(key)
    })
  postsInflight.set(key, req)
  return req
}

export function getCachedCmsPost(slug: string): CmsPostDetailResponse | null {
  const key = slug.trim()
  if (!key) return null
  return getValidCache(postDetailCache, key)
}

export function fetchCmsPostCached(
  slug: string,
  opts?: { force?: boolean },
): Promise<CmsPostDetailResponse> {
  const key = slug.trim()
  if (!opts?.force && key) {
    const cached = getValidCache(postDetailCache, key)
    if (cached) return Promise.resolve(cached)
    const pending = postDetailInflight.get(key)
    if (pending) return pending
  }
  const req = api
    .cmsPost(key)
    .then((res) => {
      if (key) setBoundedCache(postDetailCache, key, res, POST_DETAIL_TTL_MS, POST_DETAIL_MAX)
      return res
    })
    .finally(() => {
      if (postDetailInflight.get(key) === req) postDetailInflight.delete(key)
    })
  if (key) postDetailInflight.set(key, req)
  return req
}

export function updateCachedPostViewCount(slug: string, viewCount: number): void {
  const cleanSlug = slug.trim()
  if (!cleanSlug || typeof viewCount !== 'number' || !Number.isFinite(viewCount) || viewCount < 0) return

  for (const entry of postDetailCache.values()) {
    if (entry.data.post.slug === cleanSlug) {
      entry.data = {
        ...entry.data,
        post: { ...entry.data.post, view_count: viewCount },
      }
    }
    if (entry.data.related.some((item) => item.slug === cleanSlug)) {
      entry.data = {
        ...entry.data,
        related: entry.data.related.map((item) =>
          item.slug === cleanSlug ? { ...item, view_count: viewCount } : item,
        ),
      }
    }
  }

  for (const entry of postsCache.values()) {
    if (!entry.data.posts.some((item) => item.slug === cleanSlug)) continue
    entry.data = {
      ...entry.data,
      posts: entry.data.posts.map((item) =>
        item.slug === cleanSlug ? { ...item, view_count: viewCount } : item,
      ),
    }
  }
}

export function prefetchPublicRoute(name: 'welcome' | 'projects' | 'posts' | 'post-detail' | 'login'): void {
  prefetchRouteByName(name)
}

export function prefetchPostsList(params?: CmsPublicPostsParams): void {
  prefetchPublicRoute('posts')
  void fetchCmsPostsCached(params).catch(() => {})
}

export function prefetchPostDetail(slug: string): void {
  const cleanSlug = slug.trim()
  if (!cleanSlug) return
  prefetchPublicRoute('post-detail')
  void fetchCmsPostCached(cleanSlug).catch(() => {})
}

let idlePrefetchScheduled = false

export function schedulePublicIdlePrefetch(): void {
  if (idlePrefetchScheduled || typeof window === 'undefined') return
  idlePrefetchScheduled = true

  const run = () => {
    prefetchPublicRoute('welcome')
    prefetchPublicRoute('projects')
    prefetchPublicRoute('posts')
    prefetchPublicRoute('post-detail')
    prefetchPublicRoute('login')
    void fetchCmsPostsCached().catch(() => {})
  }

  const idleWindow = window as Window & {
    requestIdleCallback?: (cb: () => void, opts?: { timeout: number }) => number
  }
  if (typeof idleWindow.requestIdleCallback === 'function') {
    idleWindow.requestIdleCallback(run, { timeout: 1500 })
  } else {
    window.setTimeout(run, 900)
  }
}
