<script setup lang="ts">
// 公开文章详情页：延续 DeepMind 渐进模糊顶栏与大留白阅读体验，Markdown 经 DOMPurify 清理并按需渲染 KaTeX 公式。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import Icon from '../Icon.vue'
import { ApiError, api, type CmsPostDetail, type CmsPostSummary } from '../api'
import { renderMarkdown } from '../markdown'
import {
  ensurePublicHomeConfig,
  fetchCmsPostCached,
  formatViewCount,
  getCachedCmsPost,
  prefetchPostDetail,
  prefetchPostsList,
  prefetchPublicRoute,
  publicBrandName,
  publicHeaderScrolled,
  publicHeaderTransparent,
  schedulePublicIdlePrefetch,
  updateCachedPostViewCount,
} from '../publicSite'
import { setPageSeo, toAbsoluteUrl } from '../seo'
import { needsLogin } from '../session'

const route = useRoute()

const name = publicBrandName
const homeTo = computed(() => (!needsLogin() ? '/' : '/welcome'))

const root = ref<HTMLElement | null>(null)
const proseRef = ref<HTMLElement | null>(null)
const tocListRef = ref<HTMLElement | null>(null)
const mobileTocElRef = ref<HTMLElement | null>(null)
const mobileTocBodyRef = ref<HTMLElement | null>(null)
const post = ref<CmsPostDetail | null>(null)
const related = ref<CmsPostSummary[]>([])
const loading = ref(true)
const notFound = ref(false)
const loadError = ref('')
const failedCovers = ref<Record<string, boolean>>({})

interface TocItem {
  id: string
  text: string
  level: number
  depth: number
}

const tocItems = ref<TocItem[]>([])
const activeTocId = ref('')
const activeTocIdx = computed(() => {
  const idx = tocItems.value.findIndex((x) => x.id === activeTocId.value)
  return idx >= 0 ? idx : 0
})
const railHoverY = ref<number | null>(null)
const railEl = ref<HTMLElement | null>(null)

function onRailMove(e: PointerEvent) {
  const el = railEl.value
  if (!el) return
  const r = el.getBoundingClientRect()
  railHoverY.value = e.clientY - r.top
}
function onRailLeave() {
  railHoverY.value = null
}
function tickScale(i: number, total: number) {
  if (railHoverY.value == null || !railEl.value || total <= 1) return 1
  const h = railEl.value.clientHeight || 180
  const y = (i / Math.max(1, total - 1)) * h
  const d = Math.abs(railHoverY.value - y)
  if (d >= 26) return 1
  const k = 0.5 * (1 + Math.cos((Math.PI * d) / 26))
  return 1 + 0.65 * k
}
const mobileTocOpen = ref(false)
const mobileSheetOpen = ref(false)
const showFloatingToc = ref(false)

const hasToc = computed(() => tocItems.value.length > 0)
const hasArticleHero = computed(() => Boolean(post.value && !loading.value && !notFound.value && !loadError.value))
const activeTocLabel = computed(
  () => tocItems.value.find((item) => item.id === activeTocId.value)?.text || tocItems.value[0]?.text || '',
)

// renderMarkdown 内部自动处理 DOMPurify 清理与 KaTeX 按需懒加载（通过 mathReady 响应式重渲）
const renderedHtml = computed(() => (post.value?.content ? renderMarkdown(post.value.content) : ''))

const readingMinutes = computed(() => {
  const text = (post.value?.content ?? '').replace(/[#*_`>\-\s]/g, '')
  if (!text) return 1
  return Math.max(1, Math.round(text.length / 360))
})

function safeCoverUrl(raw?: string): string {
  const u = (raw ?? '').trim()
  if (!u) return ''
  if (u.startsWith('/') && !u.startsWith('//')) return u
  if (/^https?:\/\//i.test(u)) return u
  return ''
}

function resolveCoverSrc(item: CmsPostSummary): string {
  const url = safeCoverUrl(item.cover_url)
  if (!url || failedCovers.value[item.slug]) return ''
  return url
}

function onCoverError(slug: string) {
  failedCovers.value = { ...failedCovers.value, [slug]: true }
}

const VALID_THEMES = ['obsidian', 'aurora', 'cobalt', 'sage', 'sand'] as const
function coverThemeClass(theme?: string, index = 0): string {
  const t = (theme ?? '').trim().toLowerCase()
  if ((VALID_THEMES as readonly string[]).includes(t)) return `cover-art--${t}`
  return `cover-art--${VALID_THEMES[index % VALID_THEMES.length]}`
}

function formatDate(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return `${d.getFullYear()} 年 ${d.getMonth() + 1} 月 ${d.getDate()} 日`
}

let reqSeq = 0
let viewedSlug = ''
let scrollRaf = 0
let tocClickLockUntil = 0

function onPostsListHover() {
  prefetchPublicRoute('posts')
  prefetchPostsList()
}

function onRelatedHover(slug: string) {
  if (!slug) return
  prefetchPublicRoute('post-detail')
  prefetchPostDetail(slug)
}

function onHomeHover() {
  if (homeTo.value === '/welcome') {
    prefetchPublicRoute('welcome')
  }
}

function syncTocFromDom() {
  const prose = proseRef.value
  if (!prose || !post.value || loading.value || notFound.value || loadError.value) {
    tocItems.value = []
    activeTocId.value = ''
    showFloatingToc.value = false
    return
  }
  const nodes = Array.from(prose.querySelectorAll('h1, h2, h3, h4')) as HTMLElement[]
  const raw: { id: string; text: string; level: number }[] = []
  nodes.forEach((node) => {
    const text = (node.textContent ?? '').replace(/\s+/g, ' ').trim()
    if (!text) return
    const id = `article-sec-${raw.length}`
    node.id = id
    const level = Number(node.tagName.slice(1)) || 2
    raw.push({ id, text, level })
  })
  if (raw.length === 0) {
    tocItems.value = []
    activeTocId.value = ''
    showFloatingToc.value = false
    return
  }
  const minLevel = Math.min(...raw.map((item) => item.level))
  tocItems.value = raw.map((item) => ({
    ...item,
    depth: Math.min(3, Math.max(0, item.level - minLevel)),
  }))
  if (!tocItems.value.some((item) => item.id === activeTocId.value)) {
    activeTocId.value = tocItems.value[0].id
  }
  updateScrollSpy()
}

function keepDesktopTocActiveVisible() {
  const listEl = tocListRef.value
  if (!listEl) return
  const activeEl = listEl.querySelector<HTMLElement>('.toc-item.is-active')
  if (!activeEl) return
  const top = activeEl.offsetTop
  const bottom = top + activeEl.offsetHeight
  const viewTop = listEl.scrollTop
  const viewBottom = viewTop + listEl.clientHeight
  if (top < viewTop + 12) {
    listEl.scrollTo({ top: Math.max(0, top - 16), behavior: 'auto' })
  } else if (bottom > viewBottom - 12) {
    listEl.scrollTo({ top: Math.max(0, bottom - listEl.clientHeight + 16), behavior: 'auto' })
  }
}

function updateScrollSpy() {
  const scroller = root.value
  const list = tocItems.value
  if (!scroller || list.length === 0) return
  if (performance.now() < tocClickLockUntil) return

  const nearBottom = scroller.scrollHeight - (scroller.scrollTop + scroller.clientHeight) <= 20
  let nextId = list[0].id
  if (nearBottom) {
    nextId = list[list.length - 1].id
  } else {
    const rootTop = scroller.getBoundingClientRect().top
    for (let i = 0; i < list.length; i++) {
      const target = document.getElementById(list[i].id)
      if (!target) continue
      const relTop = target.getBoundingClientRect().top - rootTop
      if (relTop <= 116) {
        nextId = list[i].id
      } else {
        break
      }
    }
  }
  if (nextId !== activeTocId.value) {
    activeTocId.value = nextId
    void nextTick().then(keepDesktopTocActiveVisible)
  }
}

function scrollToHeading(id: string, opts?: { fromMobileInline?: boolean; fromMobileSheet?: boolean }) {
  const scroller = root.value
  const target = document.getElementById(id)
  if (!scroller || !target) return

  let collapseDelta = 0
  if (opts?.fromMobileInline && mobileTocOpen.value) {
    const inlineEl = mobileTocElRef.value
    const bodyEl = mobileTocBodyRef.value
    if (inlineEl && bodyEl) {
      const targetTopRect = target.getBoundingClientRect().top
      const inlineBottom = inlineEl.getBoundingClientRect().bottom
      if (targetTopRect > inlineBottom) {
        collapseDelta = bodyEl.getBoundingClientRect().height
      }
    }
    mobileTocOpen.value = false
  }
  if (opts?.fromMobileSheet) {
    mobileSheetOpen.value = false
  }

  const scrollerRect = scroller.getBoundingClientRect()
  const targetRect = target.getBoundingClientRect()
  const nextTop = Math.max(0, scroller.scrollTop + (targetRect.top - scrollerRect.top) - 88 - collapseDelta)
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

  activeTocId.value = id
  tocClickLockUntil = performance.now() + 720
  scroller.scrollTo({ top: nextTop, behavior: reduced ? 'auto' : 'smooth' })
  void nextTick().then(keepDesktopTocActiveVisible)
}

function updateScrollProgress() {
  scrollRaf = 0
  const el = root.value
  if (!el) return
  const top = el.scrollTop
  publicHeaderScrolled.value = top > 12
  if (!post.value || loading.value || notFound.value || loadError.value) {
    el.style.setProperty('--read-progress', '0')
    el.style.setProperty('--hero-parallax', '0px')
    showFloatingToc.value = false
    return
  }
  const maxScroll = Math.max(0, el.scrollHeight - el.clientHeight)
  const progress = maxScroll > 8 ? Math.min(1, Math.max(0, top / maxScroll)) : 0
  el.style.setProperty('--read-progress', progress.toFixed(4))
  const parallax = Math.min(44, Math.max(0, top * 0.16))
  el.style.setProperty('--hero-parallax', `${parallax.toFixed(1)}px`)

  const inlineToc = mobileTocElRef.value
  if (inlineToc && hasToc.value) {
    showFloatingToc.value = inlineToc.getBoundingClientRect().bottom < 74
  } else {
    showFloatingToc.value = false
  }
  updateScrollSpy()
}

function onSiteScroll() {
  if (scrollRaf) return
  scrollRaf = requestAnimationFrame(updateScrollProgress)
}

function onWindowKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && mobileSheetOpen.value) {
    mobileSheetOpen.value = false
  }
}

async function recordViewOnce(slug: string, seq: number) {
  if (!slug || viewedSlug === slug) return
  viewedSlug = slug
  try {
    const res = await api.recordCmsPostView(slug)
    if (typeof res?.view_count !== 'number') return
    updateCachedPostViewCount(slug, res.view_count)
    if (seq === reqSeq && post.value && post.value.slug === slug) {
      post.value = { ...post.value, view_count: res.view_count }
    }
  } catch {
    // 浏览量上报异常不影响正文阅读
  }
}

async function fetchPost(slug: string) {
  const seq = ++reqSeq
  notFound.value = false
  loadError.value = ''

  const cached = getCachedCmsPost(slug)
  if (cached) {
    post.value = cached.post
    related.value = Array.isArray(cached.related) ? cached.related : []
    loading.value = false
    root.value?.scrollTo({ top: 0 })
    publicHeaderScrolled.value = false
    await nextTick()
    updateScrollProgress()
  } else {
    loading.value = true
    post.value = null
    related.value = []
  }

  try {
    const res = await fetchCmsPostCached(slug, { force: Boolean(cached) })
    if (seq !== reqSeq) return
    post.value = res.post
    related.value = Array.isArray(res.related) ? res.related : []
    loading.value = false
    if (!cached) {
      root.value?.scrollTo({ top: 0 })
      publicHeaderScrolled.value = false
    }
    await nextTick()
    updateScrollProgress()
    void recordViewOnce(slug, seq)
  } catch (e) {
    if (seq !== reqSeq) return
    if (e instanceof ApiError && e.status === 404) {
      post.value = null
      related.value = []
      notFound.value = true
    } else if (!cached) {
      loadError.value = e instanceof Error ? e.message : '加载文章失败，请稍后重试。'
    }
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

watch(
  () => String(route.params.slug ?? ''),
  (slug) => {
    mobileTocOpen.value = false
    mobileSheetOpen.value = false
    showFloatingToc.value = false
    if (!slug) {
      notFound.value = true
      loading.value = false
      return
    }
    fetchPost(slug)
  },
  { immediate: true },
)

watch(
  [renderedHtml, () => post.value?.slug, loading, notFound, loadError],
  () => {
    syncTocFromDom()
  },
  { flush: 'post', immediate: true },
)

function plainSnippet(markdownText: string): string {
  return markdownText
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`[^`]*`/g, ' ')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/[#>*_~\-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, 160)
}

watch(
  [name, post, notFound, loadError],
  () => {
    const siteName = name.value
    if (notFound.value) {
      setPageSeo({
        title: `文章不存在 - ${siteName}`,
        description: '这篇内容可能已经下线，或者链接地址有误。',
        robots: 'noindex, nofollow',
        siteName,
        jsonLd: null,
      })
      return
    }
    const p = post.value
    if (!p) return
    const desc = p.summary?.trim() || plainSnippet(p.content)
    const canonicalPath = `/posts/${encodeURIComponent(p.slug)}`
    const postUrl = toAbsoluteUrl(canonicalPath)
    const homeUrl = toAbsoluteUrl('/welcome')
    const postsUrl = toAbsoluteUrl('/posts')
    const coverImg = safeCoverUrl(p.cover_url) || '/icon-512.png'
    const absImg = toAbsoluteUrl(coverImg)
    setPageSeo({
      title: `${p.title} - ${siteName}`,
      description: desc,
      robots: 'index, follow',
      canonicalPath,
      ogType: 'article',
      siteName,
      image: coverImg,
      publishedTime: p.published_at || p.created_at,
      modifiedTime: p.updated_at,
      section: p.category,
      tags: p.tags,
      jsonLd: [
        {
          '@context': 'https://schema.org',
          '@type': 'BlogPosting',
          headline: p.title,
          description: desc,
          image: [absImg],
          datePublished: p.published_at || p.created_at,
          dateModified: p.updated_at || p.published_at || p.created_at,
          author: p.author
            ? { '@type': 'Person', name: p.author }
            : { '@type': 'Organization', name: siteName },
          publisher: {
            '@type': 'Organization',
            name: siteName,
            logo: { '@type': 'ImageObject', url: toAbsoluteUrl('/icon-512.png') },
          },
          mainEntityOfPage: { '@type': 'WebPage', '@id': postUrl },
          articleSection: p.category || undefined,
          keywords: p.tags?.length ? p.tags.join(', ') : undefined,
          inLanguage: 'zh-CN',
        },
        {
          '@context': 'https://schema.org',
          '@type': 'BreadcrumbList',
          itemListElement: [
            { '@type': 'ListItem', position: 1, name: '首页', item: homeUrl },
            { '@type': 'ListItem', position: 2, name: '文章与动态', item: postsUrl },
            { '@type': 'ListItem', position: 3, name: p.title, item: postUrl },
          ],
        },
      ],
    })
  },
  { immediate: true },
)

watch(
  hasArticleHero,
  (v) => {
    publicHeaderTransparent.value = v
  },
  { immediate: true },
)

onMounted(() => {
  publicHeaderTransparent.value = hasArticleHero.value
  window.addEventListener('resize', updateScrollProgress, { passive: true })
  window.addEventListener('keydown', onWindowKeydown)
  updateScrollProgress()
  syncTocFromDom()
  schedulePublicIdlePrefetch()
  void ensurePublicHomeConfig()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(scrollRaf)
  scrollRaf = 0
  window.removeEventListener('resize', updateScrollProgress)
  window.removeEventListener('keydown', onWindowKeydown)
  publicHeaderTransparent.value = false
  publicHeaderScrolled.value = false
})
</script>

<template>
  <div ref="root" class="site" @scroll.passive="onSiteScroll">
    <div
      v-if="hasArticleHero"
      class="read-progress"
      :class="{ 'is-visible': publicHeaderScrolled }"
      aria-hidden="true"
    >
      <span class="read-progress__bar" />
    </div>

    <!-- 全宽封面背景 Hero（无框渐进白色高斯模糊 + 顶部/底部无痕融合） -->
    <section
      v-if="hasArticleHero && post"
      class="article-hero"
      :class="{ 'has-photo': Boolean(resolveCoverSrc(post)) }"
    >
      <div class="article-hero__bg" aria-hidden="true">
        <img
          v-if="resolveCoverSrc(post)"
          :src="resolveCoverSrc(post)"
          :alt="post.title"
          class="article-hero__img"
          fetchpriority="high"
          decoding="async"
          @error="onCoverError(post.slug)"
        />
        <div v-else class="cover-art cover-art--hero" :class="coverThemeClass(post.cover_theme, 0)">
          <svg class="cover-art__geo" viewBox="0 0 1440 640" preserveAspectRatio="xMidYMid slice" fill="none">
            <circle cx="1140" cy="150" r="260" stroke="currentColor" stroke-opacity="0.22" stroke-width="1.3" />
            <circle cx="1140" cy="150" r="154" stroke="currentColor" stroke-opacity="0.3" stroke-width="1.3" />
            <path d="M40 520 C 360 340, 740 460, 1400 180" stroke="currentColor" stroke-opacity="0.25" stroke-width="1.5" />
            <circle cx="380" cy="420" r="7" fill="currentColor" fill-opacity="0.55" />
          </svg>
        </div>
      </div>
      <div class="article-hero__blur" aria-hidden="true" />
      <div class="article-hero__scrim" aria-hidden="true" />
      <div class="wrap article-hero__content">
        <div class="article-hero__inner" :class="{ 'has-toc': hasToc }">
          <div class="back-row back-row--hero">
            <RouterLink to="/posts" class="back-pill back-pill--glass" @pointerenter="onPostsListHover" @focus="onPostsListHover">
              <Icon name="chevron" :size="14" class="back-pill__ico" />
              <span>返回文章列表</span>
            </RouterLink>
          </div>

          <header class="article-head article-head--hero">
            <div class="post-meta">
              <RouterLink
                v-if="post.category"
                :to="{ path: '/posts', query: { category: post.category } }"
                class="post-cat"
              >
                {{ post.category }}
              </RouterLink>
              <time v-if="post.published_at || post.created_at" :datetime="post.published_at || post.created_at">
                {{ formatDate(post.published_at || post.created_at) }}
              </time>
              <span v-if="post.author">作者 · {{ post.author }}</span>
              <span>预计阅读 {{ readingMinutes }} 分钟</span>
              <span>阅读 {{ formatViewCount(post.view_count) }}</span>
            </div>

            <h1>{{ post.title }}</h1>
            <p v-if="post.summary" class="article-summary">{{ post.summary }}</p>

            <div v-if="post.tags && post.tags.length" class="article-tags">
              <RouterLink
                v-for="tag in post.tags"
                :key="tag"
                :to="{ path: '/posts', query: { tag } }"
                class="tag-chip"
              >
                #{{ tag }}
              </RouterLink>
            </div>
          </header>
        </div>
      </div>
    </section>

    <main class="wrap detail-main" :class="{ 'detail-main--post': hasArticleHero }">
      <div v-if="!hasArticleHero" class="back-row">
        <RouterLink to="/posts" class="back-pill" @pointerenter="onPostsListHover" @focus="onPostsListHover">
          <Icon name="chevron" :size="14" class="back-pill__ico" />
          <span>返回文章列表</span>
        </RouterLink>
      </div>

      <!-- 加载骨架 -->
      <article v-if="loading" class="article-shell" aria-busy="true">
        <div class="article-head">
          <div class="skel skel--meta" />
          <div class="skel skel--title" />
          <div class="skel skel--summary" />
        </div>
        <div class="skel skel--cover" />
        <div class="article-body-skel">
          <div class="skel skel--line" />
          <div class="skel skel--line" />
          <div class="skel skel--short" />
        </div>
      </article>

      <!-- 404 状态 -->
      <section v-else-if="notFound" class="state-panel">
        <h1>文章不存在或尚未发布</h1>
        <p>这篇内容可能已经下线，或者链接地址有误。</p>
        <div class="state-panel__actions">
          <RouterLink to="/posts" class="pill-btn pill-btn--ink" @pointerenter="onPostsListHover" @focus="onPostsListHover">浏览全部文章</RouterLink>
          <RouterLink :to="homeTo" class="pill-btn pill-btn--outline" @pointerenter="onHomeHover" @focus="onHomeHover">返回首页</RouterLink>
        </div>
      </section>

      <!-- 加载失败 -->
      <section v-else-if="loadError" class="state-panel">
        <h1>暂时无法打开文章</h1>
        <p>{{ loadError }}</p>
        <div class="state-panel__actions">
          <button type="button" class="pill-btn pill-btn--ink" @click="fetchPost(String(route.params.slug ?? ''))">重试</button>
          <RouterLink to="/posts" class="pill-btn pill-btn--outline" @pointerenter="onPostsListHover" @focus="onPostsListHover">返回文章列表</RouterLink>
        </div>
      </section>

      <!-- 文章正文 -->
      <template v-else-if="post">
        <article class="article-shell" :class="{ 'has-toc': hasToc }">
          <div class="article-body-layout" :class="{ 'has-toc': hasToc }">
            <div class="article-main-col">
              <!-- 移动端与窄屏页内折叠目录 -->
              <section
                v-if="hasToc"
                ref="mobileTocElRef"
                class="mobile-toc"
                :class="{ 'is-open': mobileTocOpen }"
                aria-label="文章目录"
              >
                <button
                  type="button"
                  class="mobile-toc__head"
                  :aria-expanded="mobileTocOpen"
                  aria-controls="mobile-toc-panel"
                  @click="mobileTocOpen = !mobileTocOpen"
                >
                  <span class="mobile-toc__title">
                    <Icon name="menu" :size="15" class="mobile-toc__ico" />
                    <span>文章目录</span>
                    <span class="mobile-toc__count">{{ tocItems.length }} 节</span>
                  </span>
                  <span class="mobile-toc__right">
                    <span v-if="!mobileTocOpen && activeTocLabel" class="mobile-toc__current">{{ activeTocLabel }}</span>
                    <Icon name="chevron" :size="15" class="mobile-toc__caret" :class="{ 'is-open': mobileTocOpen }" />
                  </span>
                </button>
                <div id="mobile-toc-panel" ref="mobileTocBodyRef" class="mobile-toc__body" :aria-hidden="!mobileTocOpen">
                  <div class="mobile-toc__inner">
                    <ul class="mobile-toc__list">
                      <li v-for="item in tocItems" :key="`mtoc-${item.id}`">
                        <button
                          type="button"
                          class="mobile-toc__item"
                          :class="[`is-d${item.depth}`, { 'is-active': activeTocId === item.id }]"
                          :tabindex="mobileTocOpen ? 0 : -1"
                          @click="scrollToHeading(item.id, { fromMobileInline: true })"
                        >
                          <span class="mobile-toc__dot" aria-hidden="true" />
                          <span class="mobile-toc__text">{{ item.text }}</span>
                        </button>
                      </li>
                    </ul>
                  </div>
                </div>
              </section>

              <!-- Markdown 与 KaTeX 正文容器 -->
              <div ref="proseRef" class="article-prose md" v-html="renderedHtml" />
            </div>

            <!-- 桌面端右侧粘性多级目录（融合 scroll-index 刻度轨与三态追踪） -->
            <aside v-if="hasToc" class="toc-aside" aria-label="文章目录">
              <div class="toc-card">
                <div class="toc-head">
                  <span>文章目录</span>
                  <small>{{ tocItems.length }} 节</small>
                </div>
                <div class="toc-body">
                  <div
                    ref="railEl"
                    class="toc-rail"
                    aria-hidden="true"
                    @pointermove="onRailMove"
                    @pointerleave="onRailLeave"
                  >
                    <span class="toc-rail__track" />
                    <span
                      v-for="(item, idx) in tocItems"
                      :key="`rail-${item.id}`"
                      class="toc-rail__tick"
                      :class="{
                        'is-passed': idx < activeTocIdx,
                        'is-current': idx === activeTocIdx,
                      }"
                      :style="{
                        top: tocItems.length > 1 ? `${(idx / (tocItems.length - 1)) * 100}%` : '0%',
                        transform: `translateY(-50%) scaleX(${tickScale(idx, tocItems.length).toFixed(2)})`,
                      }"
                      @click="scrollToHeading(item.id)"
                    />
                  </div>
                  <nav ref="tocListRef" class="toc-list">
                    <button
                      v-for="(item, idx) in tocItems"
                      :key="`dtoc-${item.id}`"
                      type="button"
                      class="toc-item"
                      :data-state="idx === activeTocIdx ? 'current' : idx < activeTocIdx ? 'passed' : 'ahead'"
                      :class="[`is-d${item.depth}`, { 'is-active': activeTocId === item.id, 'is-passed': idx < activeTocIdx }]"
                      :title="item.text"
                      @click="scrollToHeading(item.id)"
                    >
                      <span class="toc-item__text">{{ item.text }}</span>
                    </button>
                  </nav>
                </div>
              </div>
            </aside>
          </div>
        </article>

        <!-- 相关阅读 -->
        <section v-if="related.length > 0" class="related-block">
          <div class="related-head">
            <h2>相关阅读</h2>
            <RouterLink to="/posts" class="pill-btn pill-btn--outline pill-btn--sm" @pointerenter="onPostsListHover" @focus="onPostsListHover">查看全部</RouterLink>
          </div>
          <div class="related-grid">
            <article v-for="(item, idx) in related" :key="item.id" class="related-card-wrap">
              <RouterLink
                :to="`/posts/${item.slug}`"
                class="related-card"
                @pointerenter="onRelatedHover(item.slug)"
                @focus="onRelatedHover(item.slug)"
              >
                <div class="related-card__cover">
                  <img
                    v-if="resolveCoverSrc(item)"
                    :src="resolveCoverSrc(item)"
                    :alt="item.title"
                    loading="lazy"
                    decoding="async"
                    @error="onCoverError(item.slug)"
                  />
                  <div v-else class="cover-art cover-art--compact" :class="coverThemeClass(item.cover_theme, idx + 1)" aria-hidden="true">
                    <svg class="cover-art__geo" viewBox="0 0 360 220" fill="none">
                      <circle cx="280" cy="58" r="84" stroke="currentColor" stroke-opacity="0.26" stroke-width="1.2" />
                      <path d="M20 182 C 120 120, 210 156, 340 62" stroke="currentColor" stroke-opacity="0.28" stroke-width="1.2" />
                    </svg>
                  </div>
                </div>
                <div class="related-card__body">
                  <div class="post-meta">
                    <span v-if="item.category" class="post-cat">{{ item.category }}</span>
                    <time v-if="item.published_at || item.created_at" :datetime="item.published_at || item.created_at">
                      {{ formatDate(item.published_at || item.created_at) }}
                    </time>
                    <span>阅读 {{ formatViewCount(item.view_count) }}</span>
                  </div>
                  <h3>{{ item.title }}</h3>
                  <span class="read-more">
                    <span>阅读全文</span>
                    <Icon name="chevron" :size="14" class="read-more__arrow" />
                  </span>
                </div>
              </RouterLink>
            </article>
          </div>
        </section>
      </template>
    </main>

    <footer class="dm-footer">
      <div class="wrap dm-footer__row">
        <RouterLink :to="homeTo" class="dm-brand dm-brand--foot" @pointerenter="onHomeHover" @focus="onHomeHover">
          <img src="/logo.png" :alt="`${name}标志`" width="22" height="22" />
          <strong>{{ name }}</strong>
        </RouterLink>
        <div class="dm-footer__links">
          <RouterLink :to="homeTo" @pointerenter="onHomeHover" @focus="onHomeHover">首页</RouterLink>
          <RouterLink to="/projects" @pointerenter="prefetchPublicRoute('projects')" @focus="prefetchPublicRoute('projects')">项目</RouterLink>
          <RouterLink to="/posts" @pointerenter="onPostsListHover" @focus="onPostsListHover">全部文章</RouterLink>
          <a href="/rss.xml" target="_blank" rel="noopener noreferrer">RSS 订阅</a>
          <a href="https://arena.buugoo.com" target="_blank" rel="noopener noreferrer">BuugooArena</a>
        </div>
      </div>
    </footer>

    <!-- 移动端滚动下移后右下角悬浮目录按钮 -->
    <Transition name="toc-fab">
      <button
        v-if="hasToc && showFloatingToc && !mobileSheetOpen"
        type="button"
        class="toc-fab"
        aria-label="打开文章目录"
        @click="mobileSheetOpen = true"
      >
        <Icon name="menu" :size="16" />
        <span>目录</span>
      </button>
    </Transition>

    <!-- 移动端底部抽屉目录 -->
    <Transition name="toc-sheet">
      <div
        v-if="hasToc && mobileSheetOpen"
        class="toc-sheet-backdrop"
        @click.self="mobileSheetOpen = false"
      >
        <section class="toc-sheet" role="dialog" aria-modal="true" aria-label="文章目录">
          <div class="toc-sheet__head">
            <div>
              <strong>文章目录</strong>
              <small>共 {{ tocItems.length }} 节</small>
            </div>
            <button type="button" class="toc-sheet__close" aria-label="关闭目录" @click="mobileSheetOpen = false">
              <Icon name="x" :size="17" />
            </button>
          </div>
          <nav class="toc-sheet__list">
            <button
              v-for="item in tocItems"
              :key="`stoc-${item.id}`"
              type="button"
              class="mobile-toc__item"
              :class="[`is-d${item.depth}`, { 'is-active': activeTocId === item.id }]"
              @click="scrollToHeading(item.id, { fromMobileSheet: true })"
            >
              <span class="mobile-toc__dot" aria-hidden="true" />
              <span class="mobile-toc__text">{{ item.text }}</span>
            </button>
          </nav>
        </section>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.site {
  height: 100%;
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-gutter: stable;
  background: var(--dm-canvas, var(--color-canvas));
  color: var(--color-ink);
}

/* 顶部极细阅读进度条（贴合视口上缘渐显，避免悬在无边框顶栏下方左侧） */
.read-progress {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  height: 2px;
  z-index: 42;
  pointer-events: none;
  overflow: hidden;
  opacity: 0;
  transition: opacity 0.22s ease;
}
.read-progress.is-visible {
  opacity: 1;
}
.read-progress__bar {
  display: block;
  width: 100%;
  height: 100%;
  background: linear-gradient(90deg, var(--dm-accent, var(--color-accent)) 0%, rgba(20, 20, 19, 0.72) 100%);
  transform-origin: left center;
  transform: scaleX(var(--read-progress, 0));
  will-change: transform;
}

.site h1,
.site h2,
.site h3,
.site h4 {
  word-break: normal;
  overflow-wrap: anywhere;
  text-wrap: wrap;
}

.wrap {
  width: 100%;
  max-width: 1440px;
  margin: 0 auto;
  padding-left: 72px;
  padding-right: 72px;
}

.dm-brand {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  color: var(--color-ink);
  text-decoration: none;
}
.dm-brand strong {
  font-family: var(--dm-heading-font, var(--font-sans));
  font-size: 18px;
  font-weight: 500;
  letter-spacing: -0.02em;
}

/* 胶囊按钮 */
.pill-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 42px;
  padding: 0 20px;
  border-radius: 9999px;
  font-size: 14.5px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  text-decoration: none;
  transition:
    background-color 0.2s cubic-bezier(0.22, 1, 0.36, 1),
    box-shadow 0.2s cubic-bezier(0.22, 1, 0.36, 1),
    transform 0.22s cubic-bezier(0.34, 1.56, 0.64, 1);
}
.pill-btn:active {
  transform: scale3d(0.975, 0.975, 1);
}
.pill-btn--sm {
  height: 36px;
  padding: 0 16px;
  font-size: 14px;
}
.pill-btn--ink {
  background: var(--color-ink);
  color: var(--color-on-dark);
}
.pill-btn--ink:hover {
  background: var(--color-ink-hover);
  color: #fff;
}
.pill-btn--glass {
  background: #ffffff;
  color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.09);
}
.pill-btn--glass:hover {
  background: #fafafa;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.06), 0 0 0 1px rgba(0, 0, 0, 0.16);
}
.pill-btn--outline {
  border: 1px solid rgba(0, 0, 0, 0.1);
  background: #ffffff;
  color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04);
}
.pill-btn--outline:hover {
  border-color: rgba(0, 0, 0, 0.18);
  background: #fafafa;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.06);
}

/* ===== 全宽封面背景 Hero（无框渐进白色高斯模糊 + 顶部/底部无痕融合） ===== */
.article-hero {
  position: relative;
  width: 100%;
  min-height: clamp(420px, 54vh, 570px);
  padding: 112px 0 40px;
  display: flex;
  align-items: flex-end;
  overflow: hidden;
  background: var(--dm-canvas, #ffffff);
}
.article-hero__bg {
  position: absolute;
  inset: 0;
  z-index: 0;
  pointer-events: none;
  overflow: hidden;
}
.article-hero__img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center;
  display: block;
  transform: translate3d(0, var(--hero-parallax, 0px), 0) scale(1.06);
  will-change: transform;
}
.cover-art--hero {
  padding: 0;
  transform: translate3d(0, var(--hero-parallax, 0px), 0) scale(1.04);
  will-change: transform;
}
.article-hero__blur {
  position: absolute;
  inset: 0;
  z-index: 1;
  pointer-events: none;
  -webkit-backdrop-filter: blur(22px) saturate(1.14);
  backdrop-filter: blur(22px) saturate(1.14);
  -webkit-mask-image: linear-gradient(
    to bottom,
    rgba(0, 0, 0, 0.24) 0%,
    rgba(0, 0, 0, 0.08) 24%,
    rgba(0, 0, 0, 0.72) 54%,
    #000 78%,
    #000 100%
  );
  mask-image: linear-gradient(
    to bottom,
    rgba(0, 0, 0, 0.24) 0%,
    rgba(0, 0, 0, 0.08) 24%,
    rgba(0, 0, 0, 0.72) 54%,
    #000 78%,
    #000 100%
  );
}
.article-hero__scrim {
  position: absolute;
  inset: 0;
  z-index: 2;
  pointer-events: none;
  background:
    radial-gradient(
      ellipse 86% 76% at 32% 76%,
      rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.78) 0%,
      rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.34) 54%,
      transparent 82%
    ),
    linear-gradient(
      to bottom,
      rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.86) 0%,
      rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.34) 18%,
      rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.22) 34%,
      rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.68) 58%,
      rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.92) 82%,
      rgb(var(--dm-canvas-rgb, 255, 255, 255)) 100%
    );
}
.article-hero__content {
  position: relative;
  z-index: 3;
}
.article-hero__inner {
  max-width: 820px;
  margin: 0 auto;
}
.article-hero__inner.has-toc {
  max-width: 1240px;
}

/* ===== 文章主体 ===== */
.detail-main {
  padding-top: 96px;
  padding-bottom: 84px;
}
.detail-main--post {
  padding-top: 24px;
}

.back-row {
  max-width: 920px;
  margin: 0 auto 28px;
}
.back-row--hero {
  max-width: none;
  margin: 0 0 22px;
}
.back-pill {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 6px;
  height: 36px;
  padding: 0 14px 0 10px;
  border-radius: 9999px;
  color: var(--color-text-secondary);
  font-size: 14px;
  font-weight: 500;
  white-space: nowrap;
  transition:
    background-color 0.18s cubic-bezier(0.22, 1, 0.36, 1),
    color 0.18s ease,
    box-shadow 0.18s ease,
    transform 0.22s cubic-bezier(0.34, 1.56, 0.64, 1);
}
.back-pill--glass {
  background: rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.78);
  -webkit-backdrop-filter: blur(12px) saturate(1.12);
  backdrop-filter: blur(12px) saturate(1.12);
  color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.08);
}
.back-pill--glass:hover {
  background: rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.95);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.06), 0 0 0 1px rgba(0, 0, 0, 0.14);
}
.back-pill:hover {
  background: rgba(20, 20, 19, 0.05);
  color: var(--color-ink);
}
.back-pill:active {
  transform: scale3d(0.97, 0.97, 1);
}
.back-pill__ico {
  transform: rotate(180deg);
  transition: transform 0.24s cubic-bezier(0.34, 1.56, 0.64, 1);
}
.back-pill:hover .back-pill__ico {
  transform: rotate(180deg) translate3d(3px, 0, 0);
}

@keyframes detail-rise-in {
  from {
    opacity: 0;
    transform: translate3d(0, 16px, 0);
  }
  to {
    opacity: 1;
    transform: translate3d(0, 0, 0);
  }
}

.article-shell {
  max-width: 920px;
  margin: 0 auto;
}
.article-shell.has-toc {
  max-width: 1240px;
}

.article-head {
  max-width: 820px;
  margin: 0 auto 36px;
  animation: detail-rise-in 0.52s cubic-bezier(0.22, 1, 0.36, 1) both;
}
.article-head--hero {
  max-width: 820px;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 0;
  background: none;
  box-shadow: none;
}
.article-head--hero h1 {
  text-shadow: 0 1px 18px rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.88);
}
.article-head--hero .post-meta {
  color: rgba(20, 20, 19, 0.72);
  text-shadow: 0 1px 10px rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.85);
}
.article-head--hero .post-cat {
  background: rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.78);
  -webkit-backdrop-filter: blur(10px);
  backdrop-filter: blur(10px);
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.08);
  color: var(--color-ink);
}
.article-head--hero .post-cat:hover {
  background: var(--md-primary-container);
  color: var(--md-on-primary-container);
}
.article-head--hero .article-summary {
  color: rgba(20, 20, 19, 0.82);
  text-shadow: 0 1px 14px rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.85);
}
.article-head--hero .tag-chip {
  background: rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.74);
  -webkit-backdrop-filter: blur(10px);
  backdrop-filter: blur(10px);
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.07);
  color: rgba(20, 20, 19, 0.78);
}
.article-head--hero .tag-chip:hover {
  background: rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.96);
  color: var(--color-ink);
}

.post-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 14px;
  font-size: 13.5px;
  color: var(--color-muted);
}
.post-cat {
  display: inline-flex;
  align-items: center;
  height: 26px;
  padding: 0 12px;
  border-radius: 9999px;
  background: rgba(20, 20, 19, 0.048);
  box-shadow: none;
  color: var(--color-ink);
  font-size: 12.5px;
  font-weight: 500;
  text-decoration: none;
  transition: background-color 0.18s var(--md-ease), color 0.18s var(--md-ease);
}
.post-cat:hover {
  background: var(--md-primary-container);
  color: var(--md-on-primary-container);
}

.article-head h1 {
  margin: 18px 0 18px;
  font-family: var(--font-sans);
  font-size: clamp(32px, 4.2vw, 52px);
  font-weight: 500;
  line-height: 1.14;
  letter-spacing: -0.03em;
  word-break: normal;
  overflow-wrap: anywhere;
  text-wrap: wrap;
}

.article-summary {
  margin: 0 0 20px;
  color: var(--color-text-secondary);
  font-size: clamp(17px, 1.5vw, 19.5px);
  line-height: 1.7;
}

.article-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.tag-chip {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  height: 28px;
  padding: 0 12px;
  border-radius: 9999px;
  background: rgba(20, 20, 19, 0.048);
  box-shadow: none;
  color: var(--color-text-secondary);
  font-size: 13px;
  text-decoration: none;
  white-space: nowrap;
  transition: background-color 0.18s var(--md-ease), color 0.18s var(--md-ease);
}
.tag-chip:hover {
  background: var(--md-surface-container);
  color: var(--color-ink);
}

.article-cover {
  max-width: 920px;
  margin: 0 auto 44px;
  width: 100%;
  aspect-ratio: 16 / 9;
  border-radius: 24px;
  overflow: hidden;
  background: var(--md-surface-container-low);
  animation: detail-rise-in 0.58s cubic-bezier(0.22, 1, 0.36, 1) 70ms both;
}
.article-cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

/* 5 种 DeepMind 风格抽象几何渐变封面 */
.cover-art {
  position: relative;
  width: 100%;
  height: 100%;
  display: flex;
  align-items: flex-end;
  padding: 24px 28px;
  overflow: hidden;
}
.cover-art--compact {
  padding: 0;
}
.cover-art__geo {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}
.cover-art__label {
  position: relative;
  z-index: 1;
  font-size: 13px;
  font-weight: 500;
  padding: 6px 13px;
  border-radius: 9999px;
  background: rgba(255, 255, 255, 0.14);
  -webkit-backdrop-filter: blur(8px);
  backdrop-filter: blur(8px);
}
.cover-art--obsidian {
  color: #f4f3ee;
  background:
    radial-gradient(circle at 82% 20%, rgba(132, 168, 120, 0.42), transparent 52%),
    radial-gradient(circle at 18% 86%, rgba(128, 146, 204, 0.32), transparent 56%),
    linear-gradient(135deg, #15161a 0%, #24262b 100%);
}
.cover-art--aurora {
  color: #f4f7f4;
  background:
    radial-gradient(circle at 22% 18%, rgba(154, 198, 184, 0.58), transparent 54%),
    radial-gradient(circle at 82% 78%, rgba(164, 158, 212, 0.46), transparent 58%),
    linear-gradient(135deg, #1d2a30 0%, #2c3e45 55%, #37483c 100%);
}
.cover-art--cobalt {
  color: #f2f5fb;
  background:
    radial-gradient(circle at 76% 24%, rgba(120, 166, 224, 0.54), transparent 54%),
    radial-gradient(circle at 20% 82%, rgba(168, 178, 224, 0.36), transparent 56%),
    linear-gradient(135deg, #18233a 0%, #253b64 100%);
}
.cover-art--sage {
  color: #f5f7f2;
  background:
    radial-gradient(circle at 78% 22%, rgba(196, 218, 178, 0.48), transparent 52%),
    radial-gradient(circle at 22% 84%, rgba(114, 150, 98, 0.42), transparent 56%),
    linear-gradient(135deg, #253322 0%, #445d39 100%);
}
.cover-art--sand {
  color: #262522;
  background:
    radial-gradient(circle at 80% 24%, rgba(255, 255, 255, 0.65), transparent 52%),
    radial-gradient(circle at 22% 84%, rgba(198, 182, 154, 0.52), transparent 56%),
    linear-gradient(135deg, #e5dccb 0%, #f3eee4 100%);
}
.cover-art--sand .cover-art__label {
  background: rgba(20, 20, 19, 0.08);
}

/* ===== 正文与多级目录布局 ===== */
.article-body-layout {
  max-width: 820px;
  margin: 0 auto;
}
.article-body-layout.has-toc {
  display: grid;
  grid-template-columns: minmax(0, 820px) clamp(296px, 26vw, 360px);
  gap: clamp(32px, 3.6vw, 60px);
  justify-content: space-between;
  align-items: start;
  max-width: 1240px;
}
.article-main-col {
  min-width: 0;
}

/* 桌面端右侧粘性目录 */
.toc-aside {
  position: sticky;
  top: 92px;
  max-height: calc(100vh - 124px);
  display: flex;
  flex-direction: column;
  animation: detail-rise-in 0.58s cubic-bezier(0.22, 1, 0.36, 1) 160ms both;
}
.toc-card {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: calc(100vh - 124px);
  padding: 16px 14px 16px 18px;
  border-radius: 20px;
  background: var(--ku-card, #ffffff);
  box-shadow: var(--ku-card-ring, 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.07));
}
.toc-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
  padding-right: 4px;
}
.toc-head span {
  font-size: 13.5px;
  font-weight: 600;
  letter-spacing: -0.01em;
  color: var(--color-ink);
}
.toc-head small {
  font-size: 12px;
  color: var(--color-muted);
}
.toc-body {
  position: relative;
  display: flex;
  gap: 8px;
  min-height: 0;
  flex: 1;
}
.toc-rail {
  position: relative;
  flex: 0 0 12px;
  min-height: 120px;
  margin: 8px 0;
  cursor: pointer;
}
.toc-rail__track {
  position: absolute;
  left: 3px;
  top: 0;
  bottom: 0;
  width: 1px;
  background: rgba(20, 20, 19, 0.08);
}
.toc-rail__tick {
  position: absolute;
  left: 0;
  width: 8px;
  height: 2px;
  border-radius: 9999px;
  background: rgba(20, 20, 19, 0.22);
  transform-origin: left center;
  transition: transform 140ms var(--ease-kokonut, cubic-bezier(0.23, 1, 0.32, 1)), background-color 180ms ease;
}
.toc-rail__tick.is-passed {
  background: rgba(91, 122, 74, 0.45);
}
.toc-rail__tick.is-current {
  width: 11px;
  height: 2.5px;
  background: var(--dm-accent, var(--color-accent));
}
.toc-list {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  overflow-y: auto;
  padding-right: 4px;
  border-left: 1px solid rgba(20, 20, 19, 0.08);
}
.toc-item {
  position: relative;
  display: block;
  width: 100%;
  margin-left: -1px;
  padding: 7px 10px 7px 13px;
  border-left: 2px solid transparent;
  border-radius: 0 10px 10px 0;
  text-align: left;
  font-size: 13.5px;
  line-height: 1.48;
  color: var(--color-text-secondary);
  transition:
    color 0.18s ease,
    background-color 0.18s var(--md-ease),
    border-color 0.18s var(--md-ease),
    transform 0.18s var(--md-ease);
}
.toc-item.is-d0 {
  font-weight: 500;
}
.toc-item.is-d1 {
  padding-left: 24px;
  font-size: 13px;
}
.toc-item.is-d2 {
  padding-left: 34px;
  font-size: 12.5px;
  color: var(--color-muted);
}
.toc-item.is-d3 {
  padding-left: 44px;
  font-size: 12.5px;
  color: var(--color-muted);
}
.toc-item:hover {
  color: var(--color-ink);
  background: rgba(20, 20, 19, 0.04);
}
.toc-item:active {
  transform: scale3d(0.985, 0.985, 1);
}
.toc-item.is-passed {
  color: var(--color-muted);
}
.toc-item.is-active {
  border-left-color: var(--dm-accent, var(--color-accent));
  background: rgba(0, 0, 0, 0.05);
  box-shadow: none;
  color: var(--color-ink);
  font-weight: 600;
}
.toc-item__text {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
}

/* 移动端页内折叠目录（仅 < 1120px 显示） */
.mobile-toc {
  display: none;
  margin-bottom: 24px;
  border-radius: 18px;
  background: var(--ku-card, #ffffff);
  box-shadow: var(--ku-card-ring, 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.07));
  overflow: hidden;
}
.mobile-toc__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  min-height: 48px;
  padding: 10px 14px;
  text-align: left;
  transition: background-color 0.18s ease;
}
.mobile-toc__head:hover {
  background: rgba(20, 20, 19, 0.035);
}
.mobile-toc__title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--color-ink);
}
.mobile-toc__ico {
  color: var(--dm-accent, var(--color-accent));
}
.mobile-toc__count {
  padding: 2px 8px;
  border-radius: 9999px;
  background: var(--md-surface-container);
  font-size: 11.5px;
  font-weight: 500;
  color: var(--color-text-secondary);
}
.mobile-toc__right {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--color-muted);
}
.mobile-toc__current {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 44vw;
  font-size: 12.5px;
}
.mobile-toc__caret {
  flex-shrink: 0;
  transform: rotate(90deg);
  transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1);
}
.mobile-toc__caret.is-open {
  transform: rotate(270deg);
}
.mobile-toc__body {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition:
    grid-template-rows 0.28s cubic-bezier(0.22, 1, 0.36, 1),
    opacity 0.2s ease;
}
.mobile-toc.is-open .mobile-toc__body {
  grid-template-rows: 1fr;
  opacity: 1;
}
.mobile-toc__inner {
  min-height: 0;
  overflow: hidden;
}
.mobile-toc__list {
  list-style: none;
  margin: 0;
  padding: 4px 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  border-top: 1px solid rgba(20, 20, 19, 0.08);
}
.mobile-toc__item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 36px;
  padding: 6px 10px;
  border-radius: 12px;
  text-align: left;
  font-size: 13.5px;
  line-height: 1.4;
  color: var(--color-text-secondary);
  transition:
    background-color 0.16s var(--md-ease),
    color 0.16s ease,
    transform 0.16s var(--md-ease);
}
.mobile-toc__item.is-d1 {
  padding-left: 22px;
  font-size: 13px;
}
.mobile-toc__item.is-d2 {
  padding-left: 34px;
  font-size: 12.5px;
}
.mobile-toc__item.is-d3 {
  padding-left: 46px;
  font-size: 12.5px;
}
.mobile-toc__item:hover {
  background: rgba(20, 20, 19, 0.045);
  color: var(--color-ink);
}
.mobile-toc__item:active {
  transform: scale3d(0.985, 0.985, 1);
}
.mobile-toc__item.is-active {
  background: var(--md-primary-container);
  color: var(--md-on-primary-container);
  font-weight: 600;
}
.mobile-toc__dot {
  width: 5px;
  height: 5px;
  flex: 0 0 5px;
  border-radius: 50%;
  background: currentColor;
  opacity: 0.38;
}
.mobile-toc__item.is-active .mobile-toc__dot {
  opacity: 1;
}
.mobile-toc__text {
  min-width: 0;
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow-wrap: anywhere;
}

/* ===== Markdown 与 KaTeX 编辑排版 ===== */
.article-prose {
  max-width: 820px;
  margin: 0 auto;
  font-size: 16.5px;
  line-height: 1.85;
  color: var(--color-ink);
  overflow-wrap: break-word;
  animation: detail-rise-in 0.58s cubic-bezier(0.22, 1, 0.36, 1) 130ms both;
}
.article-prose :deep(h1),
.article-prose :deep(h2),
.article-prose :deep(h3),
.article-prose :deep(h4) {
  font-family: var(--font-sans);
  font-weight: 500;
  color: var(--color-ink);
  letter-spacing: -0.022em;
  line-height: 1.3;
  scroll-margin-top: 88px;
  word-break: normal;
  overflow-wrap: anywhere;
  text-wrap: wrap;
}
.article-prose :deep(h2) {
  margin: 44px 0 16px;
  font-size: clamp(24px, 2.4vw, 30px);
}
.article-prose :deep(h3) {
  margin: 32px 0 12px;
  font-size: clamp(19px, 1.8vw, 22px);
}
.article-prose :deep(p) {
  margin: 0 0 1.25em;
}
.article-prose :deep(ul),
.article-prose :deep(ol) {
  margin: 0 0 1.3em;
  padding-left: 1.5em;
}
.article-prose :deep(li) {
  margin-bottom: 0.45em;
}
.article-prose :deep(blockquote) {
  margin: 24px 0;
  padding: 16px 22px;
  border-left: 3px solid var(--color-accent);
  border-radius: 0 14px 14px 0;
  background: #fafafa;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.05);
  color: var(--color-text-secondary);
}
.article-prose :deep(blockquote p:last-child) {
  margin-bottom: 0;
}
.article-prose :deep(.md-code) {
  margin: 24px 0;
}
.article-prose :deep(pre:not(.md-code__pre)) {
  margin: 24px 0;
  padding: 18px 20px;
  border-radius: 16px;
  background: #1c1d21;
  color: #f4f3ee;
  overflow-x: auto;
  font-size: 13.5px;
  line-height: 1.65;
}
.article-prose :deep(pre:not(.md-code__pre) code) {
  background: none;
  color: inherit;
  padding: 0;
  font-size: inherit;
}
.article-prose :deep(code:not(.hljs)) {
  padding: 2px 6px;
  border-radius: 6px;
  background: var(--color-card-strong);
  font-size: 0.88em;
}
.article-prose :deep(hr) {
  margin: 36px 0;
  border: 0;
  border-top: 1px solid rgba(20, 20, 19, 0.1);
}
.article-prose :deep(img) {
  max-width: 100%;
  height: auto;
  border-radius: 16px;
  margin: 20px 0;
}
.article-prose :deep(table) {
  display: block;
  width: 100%;
  overflow-x: auto;
  border-collapse: collapse;
  margin: 24px 0;
  font-size: 14.5px;
}
.article-prose :deep(th),
.article-prose :deep(td) {
  padding: 10px 14px;
  border-bottom: 1px solid rgba(20, 20, 19, 0.1);
  text-align: left;
  white-space: nowrap;
}
.article-prose :deep(th) {
  font-weight: 600;
  background: var(--color-card);
}
.article-prose :deep(.math-display) {
  margin: 20px 0;
  padding: 8px 4px;
  overflow-x: auto;
  overflow-y: hidden;
  max-width: 100%;
}

/* ===== 相关阅读 ===== */
.related-block {
  max-width: 1240px;
  margin: 72px auto 0;
  padding-top: 48px;
  border-top: 1px solid rgba(20, 20, 19, 0.08);
  animation: detail-rise-in 0.58s cubic-bezier(0.22, 1, 0.36, 1) 180ms both;
}
.related-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 28px;
}
.related-head h2 {
  margin: 0;
  font-family: var(--font-sans);
  font-size: 28px;
  font-weight: 500;
  letter-spacing: -0.024em;
}
.related-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 20px;
}
.related-card-wrap {
  display: flex;
  min-width: 0;
}
.related-card {
  display: flex;
  flex: 1;
  flex-direction: column;
  border: 0;
  border-radius: 20px;
  background: var(--ku-card, #ffffff);
  box-shadow: var(--ku-card-ring, 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.07));
  overflow: hidden;
  text-decoration: none;
  color: inherit;
  transition:
    transform 0.28s var(--ease-kokonut),
    background-color 0.22s var(--ease-kokonut),
    box-shadow 0.28s var(--ease-kokonut);
}
.related-card:hover {
  transform: translate3d(0, -3px, 0);
  background: #ffffff;
  box-shadow: var(--md-elev-2);
}
.related-card:active {
  transform: translate3d(0, -1px, 0) scale3d(0.992, 0.992, 1);
}
.related-card__cover {
  aspect-ratio: 16 / 10;
  border-radius: 24px 24px 0 0;
  overflow: hidden;
  background: var(--md-surface-container);
}
.related-card__cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
  transition: transform 0.48s cubic-bezier(0.22, 1, 0.36, 1);
}
.related-card:hover .related-card__cover img {
  transform: scale3d(1.045, 1.045, 1);
}
.related-card__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  padding: 18px 20px 20px;
}
.related-card h3 {
  margin: 10px 0 14px;
  font-family: var(--font-sans);
  font-size: 18.5px;
  font-weight: 500;
  letter-spacing: -0.02em;
  line-height: 1.35;
  word-break: normal;
  overflow-wrap: anywhere;
}
.read-more {
  margin-top: auto;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 13.5px;
  font-weight: 500;
}
.read-more__arrow {
  transition: transform 0.26s cubic-bezier(0.34, 1.56, 0.64, 1);
}
.related-card:hover .read-more__arrow {
  transform: translate3d(4px, 0, 0);
}

/* 骨架与状态 */
.skel {
  border-radius: 12px;
  background: linear-gradient(90deg, var(--color-canvas-soft) 0%, var(--color-surface-hover) 45%, var(--color-canvas-soft) 90%);
  background-size: 200% 100%;
  animation: skel-move 1.4s linear infinite;
}
@keyframes skel-move {
  from {
    background-position: 100% 0;
  }
  to {
    background-position: -100% 0;
  }
}
.skel--meta {
  height: 20px;
  width: 36%;
  margin-bottom: 18px;
}
.skel--title {
  height: 44px;
  width: 84%;
  margin-bottom: 16px;
}
.skel--summary {
  height: 22px;
  width: 72%;
}
.skel--cover {
  aspect-ratio: 16 / 9;
  border-radius: 24px;
  margin-bottom: 36px;
}
.article-body-skel {
  max-width: 760px;
  margin: 0 auto;
  display: grid;
  gap: 14px;
}
.skel--line {
  height: 18px;
  width: 100%;
}
.skel--short {
  height: 18px;
  width: 68%;
}

.state-panel {
  max-width: 680px;
  margin: 32px auto;
  padding: 56px 32px;
  border: 0;
  border-radius: 20px;
  background: var(--ku-card, #ffffff);
  box-shadow: var(--ku-card-ring, 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.07));
  text-align: center;
}
.state-panel h1 {
  margin: 0 0 12px;
  font-family: var(--font-sans);
  font-size: 28px;
  font-weight: 500;
  letter-spacing: -0.024em;
}
.state-panel p {
  margin: 0 0 26px;
  color: var(--color-text-secondary);
  font-size: 15.5px;
  line-height: 1.7;
}
.state-panel__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 12px;
}

/* 页脚 */
.dm-footer {
  padding: 28px 0 40px;
  border-top: 1px solid rgba(20, 20, 19, 0.08);
}
.dm-footer__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.dm-brand--foot strong {
  font-size: 17px;
}
.dm-footer__links {
  display: flex;
  gap: 20px;
  font-size: 14px;
  color: var(--color-text-secondary);
}
.dm-footer__links a:hover {
  color: var(--color-ink);
}

/* 移动端悬浮目录胶囊与底部抽屉（< 1120px 显示） */
.toc-fab {
  display: none;
}
.toc-sheet-backdrop {
  display: none;
}

@media (max-width: 1119px) {
  .article-hero__inner.has-toc {
    max-width: 820px;
  }
  .article-shell.has-toc {
    max-width: 920px;
  }
  .article-body-layout.has-toc {
    display: block;
    max-width: 820px;
  }
  .toc-aside {
    display: none;
  }
  .mobile-toc {
    display: block;
  }
  .toc-fab {
    position: fixed;
    right: 16px;
    bottom: max(20px, env(safe-area-inset-bottom));
    z-index: 42;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 40px;
    padding: 0 15px 0 13px;
    border-radius: 9999px;
    background: rgba(255, 255, 255, 0.94);
    -webkit-backdrop-filter: blur(14px);
    backdrop-filter: blur(14px);
    color: var(--color-ink);
    font-size: 13.5px;
    font-weight: 600;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.09), 0 0 0 1px rgba(0, 0, 0, 0.08);
    transition:
      transform 0.2s cubic-bezier(0.34, 1.56, 0.64, 1),
      background-color 0.18s ease,
      box-shadow 0.2s ease;
  }
  .toc-fab:hover {
    background: rgba(255, 255, 255, 0.94);
  }
  .toc-fab:active {
    transform: scale3d(0.95, 0.95, 1);
  }
  .toc-fab-enter-active {
    transition: opacity 0.22s ease, transform 0.26s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .toc-fab-leave-active {
    transition: opacity 0.16s ease, transform 0.16s ease;
  }
  .toc-fab-enter-from,
  .toc-fab-leave-to {
    opacity: 0;
    transform: translate3d(0, 12px, 0) scale(0.94);
  }

  .toc-sheet-backdrop {
    position: fixed;
    inset: 0;
    z-index: 60;
    display: flex;
    align-items: flex-end;
    justify-content: center;
    background: rgba(20, 20, 19, 0.36);
    -webkit-backdrop-filter: blur(6px);
    backdrop-filter: blur(6px);
  }
  .toc-sheet {
    width: 100%;
    max-width: 560px;
    max-height: 74vh;
    display: flex;
    flex-direction: column;
    border-radius: 24px 24px 0 0;
    background: var(--dm-canvas, #ffffff);
    box-shadow: 0 -8px 32px rgba(0, 0, 0, 0.12), 0 0 0 1px rgba(0, 0, 0, 0.06);
    padding-bottom: max(14px, env(safe-area-inset-bottom));
    overflow: hidden;
  }
  .toc-sheet__head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 16px 16px 12px 20px;
    border-bottom: 1px solid rgba(20, 20, 19, 0.08);
  }
  .toc-sheet__head > div {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }
  .toc-sheet__head strong {
    font-size: 16px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .toc-sheet__head small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .toc-sheet__close {
    display: inline-grid;
    place-items: center;
    width: 34px;
    height: 34px;
    border-radius: 9999px;
    color: var(--color-text-secondary);
    transition: background-color 0.16s ease, color 0.16s ease;
  }
  .toc-sheet__close:hover {
    background: var(--md-state-hover);
    color: var(--color-ink);
  }
  .toc-sheet__list {
    overflow-y: auto;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .toc-sheet-enter-active {
    transition: opacity 0.22s ease;
  }
  .toc-sheet-leave-active {
    transition: opacity 0.16s ease;
  }
  .toc-sheet-enter-active .toc-sheet {
    transition: transform 0.28s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .toc-sheet-leave-active .toc-sheet {
    transition: transform 0.18s ease-in;
  }
  .toc-sheet-enter-from,
  .toc-sheet-leave-to {
    opacity: 0;
  }
  .toc-sheet-enter-from .toc-sheet,
  .toc-sheet-leave-to .toc-sheet {
    transform: translate3d(0, 100%, 0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .skel,
  .article-head,
  .article-cover,
  .article-prose,
  .toc-aside,
  .related-block {
    animation: none;
  }
  .related-card,
  .related-card__cover img,
  .read-more__arrow,
  .back-pill,
  .back-pill__ico,
  .pill-btn,
  .toc-item,
  .mobile-toc__head,
  .mobile-toc__caret,
  .mobile-toc__body,
  .mobile-toc__item,
  .toc-fab,
  .toc-sheet-enter-active,
  .toc-sheet-leave-active,
  .toc-sheet-enter-active .toc-sheet,
  .toc-sheet-leave-active .toc-sheet {
    transition: none;
  }
  .related-card:hover,
  .related-card:active,
  .related-card:hover .related-card__cover img,
  .related-card:hover .read-more__arrow,
  .back-pill:active,
  .back-pill:hover .back-pill__ico,
  .pill-btn:active,
  .toc-item:active,
  .mobile-toc__item:active,
  .toc-fab:active,
  .article-hero__img,
  .cover-art--hero {
    transform: none;
  }
}

@media (max-width: 1080px) {
  .wrap {
    padding-left: 40px;
    padding-right: 40px;
  }
}

@media (max-width: 900px) {
  .wrap {
    padding-left: 20px;
    padding-right: 20px;
  }
  .article-hero {
    min-height: 340px;
    padding: 88px 0 28px;
  }
  .back-row--hero {
    margin-bottom: 16px;
  }
  .article-head--hero {
    padding: 0;
  }
  .detail-main {
    padding-top: 84px;
    padding-bottom: 56px;
  }
  .detail-main--post {
    padding-top: 16px;
  }
  .article-cover {
    border-radius: 18px;
    margin-bottom: 32px;
  }
  .article-prose {
    font-size: 16px;
  }
  .related-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
