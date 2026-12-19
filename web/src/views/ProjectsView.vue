<script setup lang="ts">
// 公开项目展示页：延续首页与文章页的渐进模糊顶栏与编辑式卡片布局，支持分类筛选与关键词检索。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import StackedEmptyState from '../components/StackedEmptyState.vue'
import {
  PROJECT_CATEGORIES,
  PUBLIC_PROJECTS,
  type ProjectCategory,
  type ProjectItem,
} from '../projectsData'
import {
  ensurePublicHomeConfig,
  prefetchPublicRoute,
  publicBrandName,
  publicHeaderScrolled,
  publicHeaderTransparent,
  schedulePublicIdlePrefetch,
} from '../publicSite'
import { setPageSeo, toAbsoluteUrl } from '../seo'
import { needsLogin } from '../session'

const name = publicBrandName
const homeTo = computed(() => (!needsLogin() ? '/' : '/welcome'))
const siteEl = ref<HTMLElement | null>(null)

const activeCategory = ref<'全部' | ProjectCategory>('全部')
const searchInput = ref('')

const openSourceCount = computed(
  () => PUBLIC_PROJECTS.filter((p) => p.primaryAction?.kind === 'github' || p.secondaryAction?.kind === 'github').length,
)
const liveSiteCount = computed(
  () => PUBLIC_PROJECTS.filter((p) => p.status.tone === 'live').length,
)

const categoryTabs = computed(() => [
  { key: '全部' as const, label: '全部', count: PUBLIC_PROJECTS.length },
  ...PROJECT_CATEGORIES.map((cat) => ({
    key: cat,
    label: cat,
    count: PUBLIC_PROJECTS.filter((p) => p.category === cat).length,
  })),
])

const hasActiveFilter = computed(
  () => activeCategory.value !== '全部' || searchInput.value.trim() !== '',
)

const filteredProjects = computed<readonly ProjectItem[]>(() => {
  const cat = activeCategory.value
  const q = searchInput.value.trim().toLowerCase()
  return PUBLIC_PROJECTS.filter((project) => {
    if (cat !== '全部' && project.category !== cat) return false
    if (!q) return true
    const haystack = [
      project.title,
      project.subtitle,
      project.category,
      project.platform,
      project.summary,
      ...project.highlights,
      ...project.tags,
    ]
      .join(' ')
      .toLowerCase()
    return haystack.includes(q)
  })
})

function clearFilters() {
  activeCategory.value = '全部'
  searchInput.value = ''
}

function onHomeHover() {
  if (homeTo.value === '/welcome') {
    prefetchPublicRoute('welcome')
  }
}

function onPostsHover() {
  prefetchPublicRoute('posts')
}

let scrollRaf = 0
function updateScrollState() {
  scrollRaf = 0
  publicHeaderScrolled.value = (siteEl.value?.scrollTop ?? 0) > 12
}

function onSiteScroll() {
  if (scrollRaf) return
  scrollRaf = requestAnimationFrame(updateScrollState)
}

watch(
  name,
  (siteName) => {
    const desc = `集中展示${siteName}相关的在线应用、校园效率工具、桌面软件与开源作品。`
    const homeUrl = toAbsoluteUrl('/welcome')
    const projectsUrl = toAbsoluteUrl('/projects')
    setPageSeo({
      title: `项目与开源 - ${siteName}`,
      description: desc,
      robots: 'index, follow',
      canonicalPath: '/projects',
      ogType: 'website',
      siteName,
      image: '/icon-512.png',
      jsonLd: [
        {
          '@context': 'https://schema.org',
          '@type': 'CollectionPage',
          name: `项目与开源 - ${siteName}`,
          description: desc,
          url: projectsUrl,
          inLanguage: 'zh-CN',
        },
        {
          '@context': 'https://schema.org',
          '@type': 'BreadcrumbList',
          itemListElement: [
            { '@type': 'ListItem', position: 1, name: '首页', item: homeUrl },
            { '@type': 'ListItem', position: 2, name: '项目与开源', item: projectsUrl },
          ],
        },
      ],
    })
  },
  { immediate: true },
)

onMounted(() => {
  publicHeaderTransparent.value = false
  updateScrollState()
  schedulePublicIdlePrefetch()
  void ensurePublicHomeConfig()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(scrollRaf)
  scrollRaf = 0
  publicHeaderScrolled.value = false
})
</script>

<template>
  <div ref="siteEl" class="site" @scroll.passive="onSiteScroll">
    <main class="wrap projects-main">
      <!-- 页面导言、数据概览与搜索栏 -->
      <section class="projects-hero">
        <div class="projects-hero__copy">
          <span class="meta-pill">项目与开源</span>
          <h1>实用工具与开源作品</h1>
          <p class="projects-hero__desc">
            围绕学习备考、校园教务、摄影选片与算力管理打磨的小工具，多数已在 GitHub 开源，部分可直接在线使用。
          </p>
          <div class="hero-stats" aria-label="项目统计">
            <span><strong>{{ PUBLIC_PROJECTS.length }}</strong> 个项目</span>
            <span class="hero-stats__dot" aria-hidden="true" />
            <span><strong>{{ openSourceCount }}</strong> 个开源</span>
            <span class="hero-stats__dot" aria-hidden="true" />
            <span><strong>{{ liveSiteCount }}</strong> 个在线直连</span>
          </div>
        </div>

        <div class="projects-hero__tools">
          <form class="search-bar" role="search" @submit.prevent>
            <Icon name="search" :size="17" class="search-bar__ico" />
            <input
              v-model="searchInput"
              type="search"
              placeholder="搜索项目名称、平台或技术栈"
              aria-label="搜索项目"
            />
            <button
              v-if="searchInput"
              type="button"
              class="search-bar__clear"
              aria-label="清空搜索"
              @click="searchInput = ''"
            >
              <Icon name="x" :size="15" />
            </button>
          </form>
        </div>
      </section>

      <!-- 分类筛选栏 -->
      <section class="filter-bar" aria-label="项目分类筛选">
        <div class="filter-row">
          <button
            v-for="tab in categoryTabs"
            :key="tab.key"
            type="button"
            class="filter-pill"
            :class="{ 'is-active': activeCategory === tab.key }"
            @click="activeCategory = tab.key"
          >
            <span>{{ tab.label }}</span>
            <span class="filter-pill__count">{{ tab.count }}</span>
          </button>
          <button v-if="hasActiveFilter" type="button" class="filter-reset" @click="clearFilters">
            清除筛选
          </button>
        </div>
      </section>

      <!-- 项目双列卡片网格 -->
      <section v-if="filteredProjects.length > 0" class="projects-grid">
        <article
          v-for="(project, idx) in filteredProjects"
          :key="project.id"
          class="project-card-wrap"
          :style="{ '--card-i': Math.min(idx, 11) }"
        >
          <div class="project-card">
            <div class="project-card__cover" :class="`cover-art--${project.theme}`">
              <svg class="cover-art__geo" viewBox="0 0 640 260" fill="none" aria-hidden="true">
                <circle cx="540" cy="48" r="132" stroke="currentColor" stroke-opacity="0.22" stroke-width="1.2" />
                <circle cx="540" cy="48" r="76" stroke="currentColor" stroke-opacity="0.3" stroke-width="1.2" />
                <path d="M24 220 C 170 120, 330 198, 616 64" stroke="currentColor" stroke-opacity="0.24" stroke-width="1.4" />
              </svg>

              <div class="cover-top">
                <span class="cover-icon" aria-hidden="true">
                  <Icon :name="project.icon" :size="20" />
                </span>
                <span class="status-pill" :class="`status-pill--${project.status.tone}`">
                  <span v-if="project.status.tone === 'live'" class="status-dot" aria-hidden="true" />
                  <span>{{ project.status.label }}</span>
                </span>
              </div>

              <div class="cover-bottom">
                <span class="cover-cat">{{ project.category }}</span>
                <span class="cover-platform">{{ project.platform }}</span>
              </div>
            </div>

            <div class="project-card__body">
              <div class="project-card__head">
                <h2>{{ project.title }}</h2>
                <p class="project-card__subtitle">{{ project.subtitle }}</p>
              </div>

              <p class="project-card__summary">{{ project.summary }}</p>

              <ul class="project-highlights">
                <li v-for="(item, hIdx) in project.highlights" :key="`${project.id}-h-${hIdx}`">
                  {{ item }}
                </li>
              </ul>

              <div class="project-tags">
                <span v-for="tag in project.tags" :key="`${project.id}-${tag}`" class="project-tag">
                  {{ tag }}
                </span>
              </div>

              <div class="project-card__foot">
                <a
                  v-if="project.primaryAction"
                  :href="project.primaryAction.url"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="pill-btn pill-btn--ink pill-btn--sm"
                >
                  <Icon
                    :name="project.primaryAction.kind === 'github' ? 'code' : project.primaryAction.kind === 'release' ? 'download' : 'globe'"
                    :size="14"
                  />
                  <span>{{ project.primaryAction.label }}</span>
                </a>

                <a
                  v-if="project.secondaryAction"
                  :href="project.secondaryAction.url"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="pill-btn pill-btn--outline pill-btn--sm"
                >
                  <Icon
                    :name="project.secondaryAction.kind === 'release' ? 'download' : 'code'"
                    :size="14"
                  />
                  <span>{{ project.secondaryAction.label }}</span>
                </a>

                <span v-if="!project.primaryAction && project.note" class="project-note">
                  {{ project.note }}
                </span>
              </div>
            </div>
          </div>
        </article>
      </section>

      <!-- 空状态 -->
      <section v-else class="state-panel">
        <StackedEmptyState
          icon="grid"
          tint="accent"
          title="没有找到匹配的项目"
          description="可以换个关键词，或者切换回全部分类再浏览。"
        >
          <button type="button" class="pill-btn pill-btn--ink" @click="clearFilters">查看全部项目</button>
          <RouterLink :to="homeTo" class="pill-btn pill-btn--outline" @pointerenter="onHomeHover" @focus="onHomeHover">
            返回首页
          </RouterLink>
        </StackedEmptyState>
      </section>
    </main>

    <footer class="dm-footer">
      <div class="wrap dm-footer__row">
        <RouterLink :to="homeTo" class="dm-brand dm-brand--foot" @pointerenter="onHomeHover" @focus="onHomeHover">
          <img src="/logo.png" :alt="`${name}标志`" width="22" height="22" />
          <strong>{{ name }}</strong>
        </RouterLink>
        <div class="dm-footer__links">
          <RouterLink :to="homeTo" @pointerenter="onHomeHover" @focus="onHomeHover">首页</RouterLink>
          <RouterLink to="/posts" @pointerenter="onPostsHover" @focus="onPostsHover">全部文章</RouterLink>
          <a href="/rss.xml" target="_blank" rel="noopener noreferrer">RSS 订阅</a>
          <a href="https://arena.buugoo.com" target="_blank" rel="noopener noreferrer">BuugooArena</a>
        </div>
      </div>
    </footer>
  </div>
</template>

<style scoped>
.site {
  height: 100%;
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-gutter: stable;
  background: var(--dm-canvas, #ffffff);
  color: var(--color-ink);
}

.site h1,
.site h2 {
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
  font-size: 17px;
  font-weight: 500;
  letter-spacing: -0.02em;
}

/* 胶囊按钮 */
.pill-btn {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  gap: 7px;
  height: 40px;
  padding: 0 18px;
  border-radius: 9999px;
  font-size: 14px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  text-decoration: none;
  transition:
    background-color 0.2s cubic-bezier(0.22, 1, 0.36, 1),
    border-color 0.2s cubic-bezier(0.22, 1, 0.36, 1),
    box-shadow 0.2s cubic-bezier(0.22, 1, 0.36, 1),
    transform 0.22s cubic-bezier(0.34, 1.56, 0.64, 1);
}
.pill-btn:active {
  transform: scale3d(0.975, 0.975, 1);
}
.pill-btn--sm {
  height: 36px;
  padding: 0 15px;
  font-size: 13.5px;
}
.pill-btn--ink {
  background: var(--color-ink);
  color: var(--color-on-dark);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.14), 0 1px 2px rgba(0, 0, 0, 0.16);
}
.pill-btn--ink:hover {
  background: var(--color-ink-hover);
  color: #fff;
}
.pill-btn--outline {
  border: 1px solid rgba(20, 20, 19, 0.12);
  background: transparent;
  color: var(--color-ink);
}
.pill-btn--outline:hover {
  border-color: rgba(20, 20, 19, 0.26);
  background: rgba(20, 20, 19, 0.03);
}

.meta-pill {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  height: 28px;
  padding: 0 12px;
  border-radius: 9999px;
  background: rgba(20, 20, 19, 0.05);
  color: var(--color-text-secondary);
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
}

/* 页面主体 */
.projects-main {
  padding-top: 112px;
  padding-bottom: 84px;
}

.projects-hero {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 24px 36px;
  padding-bottom: 34px;
  border-bottom: 1px solid rgba(20, 20, 19, 0.07);
  animation: projects-rise-in 0.54s cubic-bezier(0.22, 1, 0.36, 1) both;
}
.projects-hero__copy {
  max-width: 700px;
}
.projects-hero h1 {
  margin: 16px 0 12px;
  font-family: var(--dm-heading-font, var(--font-sans));
  font-size: clamp(34px, 4.4vw, 56px);
  font-weight: 500;
  line-height: 1.1;
  letter-spacing: -0.03em;
}
.projects-hero__desc {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: 17px;
  line-height: 1.65;
}

.hero-stats {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  margin-top: 18px;
  font-size: 14px;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}
.hero-stats strong {
  font-weight: 600;
  color: var(--color-ink);
}
.hero-stats__dot {
  width: 3px;
  height: 3px;
  border-radius: 9999px;
  background: rgba(20, 20, 19, 0.25);
}

.projects-hero__tools {
  display: flex;
  align-items: center;
  width: min(380px, 100%);
}
.search-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: 1 1 260px;
  min-width: 0;
  height: 46px;
  padding: 0 16px;
  border-radius: 9999px;
  background: var(--md-surface-container-high);
  transition: background-color 0.2s var(--md-ease), box-shadow 0.2s var(--md-ease);
}
.search-bar:focus-within {
  background: var(--md-surface-container-lowest);
  box-shadow: var(--md-elev-1);
}
.search-bar__ico {
  color: var(--color-muted);
  flex-shrink: 0;
}
.search-bar input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: transparent;
  color: var(--color-ink);
  font-size: 14.5px;
}
.search-bar input::-webkit-search-cancel-button {
  display: none;
}
.search-bar__clear {
  display: inline-grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 9999px;
  color: var(--color-muted);
}
.search-bar__clear:hover {
  background: rgba(20, 20, 19, 0.06);
  color: var(--color-ink);
}

/* 分类筛选栏 */
.filter-bar {
  padding: 24px 0 30px;
  animation: projects-rise-in 0.54s cubic-bezier(0.22, 1, 0.36, 1) 70ms both;
}
.filter-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.filter-pill {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  gap: 7px;
  height: 36px;
  padding: 0 15px;
  border: 1px solid var(--md-outline-variant);
  border-radius: 9999px;
  font-size: 14px;
  font-weight: 500;
  color: var(--color-text-secondary);
  background: transparent;
  white-space: nowrap;
  transition:
    background-color 0.18s var(--md-ease),
    color 0.18s var(--md-ease),
    border-color 0.18s var(--md-ease),
    transform 0.18s cubic-bezier(0.34, 1.56, 0.64, 1);
}
.filter-pill:hover {
  color: var(--color-ink);
  background: var(--md-state-hover);
  border-color: rgba(20, 20, 19, 0.24);
}
.filter-pill:active {
  transform: scale3d(0.96, 0.96, 1);
}
.filter-pill.is-active {
  background: var(--color-ink);
  color: var(--color-on-dark);
  border-color: transparent;
}
.filter-pill.is-active:hover {
  background: var(--color-ink-hover);
  color: #fff;
}
.filter-pill__count {
  font-size: 12px;
  opacity: 0.7;
  font-variant-numeric: tabular-nums;
}
.filter-reset {
  margin-left: 6px;
  font-size: 13px;
  color: var(--color-muted);
  text-decoration: underline;
  text-underline-offset: 3px;
  white-space: nowrap;
}
.filter-reset:hover {
  color: var(--color-ink);
}

/* 项目网格 */
.projects-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 24px;
  padding-top: 4px;
}

.project-card-wrap {
  display: flex;
  min-width: 0;
  animation: projects-card-in 0.52s cubic-bezier(0.22, 1, 0.36, 1) calc(var(--card-i, 0) * 45ms) both;
}

@keyframes projects-rise-in {
  from {
    opacity: 0;
    transform: translate3d(0, 14px, 0);
  }
  to {
    opacity: 1;
    transform: translate3d(0, 0, 0);
  }
}
@keyframes projects-card-in {
  from {
    opacity: 0;
    transform: translate3d(0, 18px, 0) scale(0.985);
  }
  to {
    opacity: 1;
    transform: translate3d(0, 0, 0) scale(1);
  }
}

.project-card {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  border-radius: var(--dm-card-radius, 22px);
  background: var(--ku-card, #ffffff);
  box-shadow: var(--ku-card-ring, 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.07));
  overflow: hidden;
  transition:
    transform 0.28s var(--ease-kokonut),
    box-shadow 0.28s var(--ease-kokonut);
}
.project-card:hover {
  transform: translate3d(0, -3px, 0);
  box-shadow: var(--md-elev-2);
}

/* 顶部几何封面带 */
.project-card__cover {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  min-height: 142px;
  padding: 20px 22px;
  overflow: hidden;
}
.cover-art__geo {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
.cover-top,
.cover-bottom {
  position: relative;
  z-index: 1;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.cover-icon {
  display: inline-grid;
  place-items: center;
  width: 40px;
  height: 40px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.16);
  -webkit-backdrop-filter: blur(8px);
  backdrop-filter: blur(8px);
}
.cover-art--sand .cover-icon {
  background: rgba(20, 20, 19, 0.08);
}

.status-pill {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 6px;
  height: 26px;
  padding: 0 11px;
  border-radius: 9999px;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  background: rgba(255, 255, 255, 0.16);
  -webkit-backdrop-filter: blur(8px);
  backdrop-filter: blur(8px);
}
.cover-art--sand .status-pill {
  background: rgba(20, 20, 19, 0.08);
}
.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 9999px;
  background: #8fd175;
  box-shadow: 0 0 0 3px rgba(143, 209, 117, 0.24);
  animation: live-pulse 2.2s ease-in-out infinite;
}
@keyframes live-pulse {
  0%,
  100% {
    box-shadow: 0 0 0 2px rgba(143, 209, 117, 0.24);
  }
  50% {
    box-shadow: 0 0 0 5px rgba(143, 209, 117, 0.08);
  }
}

.cover-cat {
  font-size: 12.5px;
  font-weight: 500;
  padding: 4px 10px;
  border-radius: 9999px;
  background: rgba(255, 255, 255, 0.14);
  -webkit-backdrop-filter: blur(8px);
  backdrop-filter: blur(8px);
  white-space: nowrap;
}
.cover-art--sand .cover-cat {
  background: rgba(20, 20, 19, 0.08);
}
.cover-platform {
  font-size: 12.5px;
  font-weight: 500;
  opacity: 0.88;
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

/* 卡片正文 */
.project-card__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  padding: 22px 24px 22px;
}
.project-card__head h2 {
  margin: 0;
  font-family: var(--dm-heading-font, var(--font-sans));
  font-size: 21px;
  font-weight: 500;
  line-height: 1.3;
  letter-spacing: -0.022em;
  color: var(--color-ink);
}
.project-card__subtitle {
  margin: 5px 0 0;
  font-size: 13.5px;
  color: var(--color-muted);
  line-height: 1.5;
}
.project-card__summary {
  margin: 14px 0 0;
  font-size: 14.5px;
  line-height: 1.66;
  color: var(--color-text-secondary);
}

.project-highlights {
  list-style: none;
  margin: 16px 0 0;
  padding: 14px 0 0;
  border-top: 1px solid rgba(20, 20, 19, 0.06);
  display: grid;
  gap: 8px;
}
.project-highlights li {
  position: relative;
  padding-left: 14px;
  font-size: 13.5px;
  line-height: 1.58;
  color: var(--color-text-secondary);
}
.project-highlights li::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.62em;
  width: 5px;
  height: 5px;
  border-radius: 9999px;
  background: var(--color-accent);
  opacity: 0.72;
}

.project-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 18px 0 18px;
}
.project-tag {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 10px;
  border-radius: 9999px;
  background: rgba(20, 20, 19, 0.045);
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
}

.project-card__foot {
  margin-top: auto;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  padding-top: 14px;
  border-top: 1px solid rgba(20, 20, 19, 0.06);
}
.project-note {
  font-size: 13px;
  color: var(--color-muted);
}

/* 空状态 */
.state-panel {
  margin-top: 20px;
  padding: 56px 32px;
  border-radius: 24px;
  background: var(--md-surface-container-low);
  text-align: center;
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
.dm-footer__links {
  display: flex;
  flex-wrap: wrap;
  gap: 20px;
  font-size: 14px;
  color: var(--color-text-secondary);
}
.dm-footer__links a:hover {
  color: var(--color-ink);
}

@media (prefers-reduced-motion: reduce) {
  .projects-hero,
  .filter-bar,
  .project-card-wrap,
  .status-dot {
    animation: none;
  }
  .project-card,
  .filter-pill,
  .pill-btn {
    transition: none;
  }
  .project-card:hover,
  .filter-pill:active,
  .pill-btn:active {
    transform: none;
  }
}

@media (max-width: 1080px) {
  .wrap {
    padding-left: 40px;
    padding-right: 40px;
  }
}

@media (max-width: 959px) {
  .projects-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 20px;
  }
}

@media (max-width: 900px) {
  .wrap {
    padding-left: 20px;
    padding-right: 20px;
  }
  .projects-main {
    padding-top: 92px;
    padding-bottom: 56px;
  }
  .projects-hero__tools {
    width: 100%;
  }
}

@media (max-width: 480px) {
  .project-card__cover {
    padding: 18px;
    min-height: 132px;
  }
  .project-card__body {
    padding: 18px;
  }
}
</style>
