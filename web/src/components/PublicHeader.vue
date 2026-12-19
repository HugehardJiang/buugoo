<script setup lang="ts">
// 公开站点持久化顶栏：官网首页、文章列表与文章详情共用，保持结构一致、5 层渐进渐变模糊平滑过渡与激活胶囊滑动。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Icon from '../Icon.vue'
import {
  ensurePublicHomeConfig,
  pendingWelcomeHash,
  prefetchPostDetail,
  prefetchPostsList,
  prefetchPublicRoute,
  publicBrandName,
  publicHeaderScrolled,
  publicHeaderTransparent,
  publicHomeConfig,
  resolveAuthAwareUrl,
  resolvePublicLink,
  type LinkTarget,
} from '../publicSite'
import { prefetchRouteByName } from '../router'
import { needsLogin, session } from '../session'

const route = useRoute()
const router = useRouter()

const isLoggedIn = computed(() => !needsLogin())
const canRegister = computed(() => (session.meta?.registration ?? 'closed') !== 'closed')
const homeTo = computed(() => (isLoggedIn.value ? '/' : '/welcome'))

const mobileMenuOpen = ref(false)
const navRef = ref<HTMLElement | null>(null)
const navItemEls = ref<(HTMLElement | null)[]>([])

function setNavItemEl(idx: number, el: unknown) {
  if (el instanceof HTMLElement) {
    navItemEls.value[idx] = el
    return
  }
  if (el && typeof el === 'object' && '$el' in el) {
    const dom = (el as { $el?: unknown }).$el
    navItemEls.value[idx] = dom instanceof HTMLElement ? dom : null
    return
  }
  navItemEls.value[idx] = null
}

// 顶栏右侧按钮（与首页 1:1 共用逻辑）
const headerSecondaryCta = computed(() => {
  if (isLoggedIn.value) return null
  const customLabel = publicHomeConfig.value.header.secondary_cta_label?.trim()
  const customUrl = publicHomeConfig.value.header.secondary_cta_url?.trim()
  if (customLabel) {
    const target = resolveAuthAwareUrl(customUrl, '/login')
    return target.kind === 'none' ? null : { label: customLabel, target }
  }
  if (!canRegister.value) return null
  return { label: '登录', target: resolvePublicLink('/login') }
})

const headerPrimaryCta = computed(() => {
  if (isLoggedIn.value) {
    return { label: '回到聊天', target: resolvePublicLink('/') }
  }
  const customLabel = publicHomeConfig.value.header.primary_cta_label?.trim()
  const customUrl = publicHomeConfig.value.header.primary_cta_url?.trim()
  if (customLabel) {
    const target = resolveAuthAwareUrl(customUrl, canRegister.value ? '/login?tab=register' : '/login')
    return target.kind === 'none' ? null : { label: customLabel, target }
  }
  if (canRegister.value) {
    return { label: '免费注册', target: resolvePublicLink('/login?tab=register') }
  }
  return { label: '登录', target: resolvePublicLink('/login') }
})

// 当前高亮的导航项索引
const activeNavIndex = computed(() => {
  const links = publicHomeConfig.value.header.nav_links
  const rName = String(route.name ?? '')
  for (let i = 0; i < links.length; i++) {
    const target = resolvePublicLink(links[i].url)
    if (target.kind !== 'route') continue
    const basePath = target.href.split('?')[0]
    if (rName === 'projects' && basePath === '/projects') {
      return i
    }
    if ((rName === 'posts' || rName === 'post-detail') && basePath === '/posts') {
      return i
    }
    if (rName === 'welcome' && (basePath === '/welcome' || basePath === '/')) {
      return i
    }
  }
  return -1
})

// 滑动激活胶囊几何计算
const indicator = ref({ left: 0, width: 0, visible: false, ready: false })
const indicatorStyle = computed(() => ({
  transform: `translate3d(${indicator.value.left}px, 0, 0)`,
  width: `${indicator.value.width}px`,
  opacity: indicator.value.visible ? 1 : 0,
  transition: indicator.value.ready
    ? 'transform 340ms cubic-bezier(0.22, 1, 0.36, 1), width 340ms cubic-bezier(0.22, 1, 0.36, 1), opacity 200ms ease'
    : 'none',
}))

function prefetchTarget(target: LinkTarget) {
  if (target.kind !== 'route') return
  const path = target.href.split('?')[0]
  if (path === '/projects') {
    prefetchPublicRoute('projects')
    return
  }
  if (path === '/posts') {
    prefetchPostsList()
    return
  }
  if (path.startsWith('/posts/')) {
    const rawSlug = path.slice('/posts/'.length)
    try {
      prefetchPostDetail(decodeURIComponent(rawSlug))
    } catch {
      prefetchPostDetail(rawSlug)
    }
    return
  }
  if (path === '/welcome') {
    prefetchPublicRoute('welcome')
    return
  }
  if (path === '/login') {
    prefetchPublicRoute('login')
    return
  }
  if (path === '/') {
    prefetchRouteByName('chat')
  }
}

function prefetchPath(path: string) {
  prefetchTarget(resolvePublicLink(path))
}

let rafId = 0
function scheduleMeasure() {
  cancelAnimationFrame(rafId)
  rafId = requestAnimationFrame(() => {
    measureIndicator()
  })
}

async function measureIndicator() {
  await nextTick()
  const idx = activeNavIndex.value
  const nav = navRef.value
  const el = idx >= 0 ? navItemEls.value[idx] : null
  if (!nav || !el || idx < 0) {
    indicator.value = { ...indicator.value, visible: false, ready: true }
    return
  }
  const left = el.offsetLeft
  const width = el.offsetWidth
  if (width <= 0) {
    indicator.value = { ...indicator.value, visible: false }
    return
  }
  const hadVisible = indicator.value.visible
  indicator.value = { left, width, visible: true, ready: indicator.value.ready && hadVisible }
  if (!indicator.value.ready) {
    requestAnimationFrame(() => {
      indicator.value = { ...indicator.value, ready: true }
    })
  }
}

function handleBrandClick() {
  mobileMenuOpen.value = false
  if (route.name === 'welcome') {
    const el = document.querySelector('.dm-site')
    if (el instanceof HTMLElement) {
      const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
      el.scrollTo({ top: 0, behavior: reduced ? 'auto' : 'smooth' })
    }
  }
}

function handleHashNavigation(hashId: string) {
  mobileMenuOpen.value = false
  if (route.name === 'welcome') {
    const target = document.getElementById(hashId)
    if (target) {
      const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
      target.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'start' })
    }
    return
  }
  pendingWelcomeHash.value = hashId
  router.push(homeTo.value)
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && mobileMenuOpen.value) mobileMenuOpen.value = false
}

watch(
  [activeNavIndex, () => publicHomeConfig.value.header.nav_links.map((l) => l.label).join('|')],
  () => {
    scheduleMeasure()
  },
  { immediate: true },
)

watch(
  () => route.fullPath,
  () => {
    mobileMenuOpen.value = false
    scheduleMeasure()
  },
)

let ro: ResizeObserver | undefined
onMounted(() => {
  void ensurePublicHomeConfig()
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('resize', scheduleMeasure, { passive: true })
  if ('ResizeObserver' in window && navRef.value) {
    ro = new ResizeObserver(() => scheduleMeasure())
    ro.observe(navRef.value)
  }
  scheduleMeasure()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(rafId)
  ro?.disconnect()
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('resize', scheduleMeasure)
})
</script>

<template>
  <header
    class="dm-header"
    :class="{
      'dm-header--transparent': publicHeaderTransparent,
      'dm-header--no-blur': !publicHomeConfig.theme.header_blur,
      'is-scrolled': publicHeaderScrolled,
      'is-open': mobileMenuOpen,
    }"
  >
    <div v-if="publicHomeConfig.theme.header_blur" class="dm-header__blur" aria-hidden="true">
      <div class="dm-header__blur-layer dm-header__blur-layer--1" />
      <div class="dm-header__blur-layer dm-header__blur-layer--2" />
      <div class="dm-header__blur-layer dm-header__blur-layer--3" />
      <div class="dm-header__blur-layer dm-header__blur-layer--4" />
      <div class="dm-header__blur-layer dm-header__blur-layer--5" />
    </div>

    <div class="dm-header__inner">
      <div class="dm-header__left">
        <button
          type="button"
          class="dm-menu-btn"
          :aria-expanded="mobileMenuOpen"
          aria-label="切换导航菜单"
          @click="mobileMenuOpen = !mobileMenuOpen"
        >
          <Icon :name="mobileMenuOpen ? 'x' : 'menu'" :size="18" />
        </button>

        <RouterLink
          :to="homeTo"
          class="dm-brand"
          @click="handleBrandClick"
          @pointerenter="prefetchPath(homeTo)"
          @focus="prefetchPath(homeTo)"
        >
          <img src="/logo.png" :alt="`${publicBrandName}标志`" width="26" height="26" />
          <strong>{{ publicBrandName }}</strong>
        </RouterLink>

        <nav ref="navRef" class="dm-nav" aria-label="主导航">
          <span class="dm-nav__indicator" :style="indicatorStyle" aria-hidden="true" />
          <template v-for="(item, idx) in publicHomeConfig.header.nav_links" :key="`nav-${idx}-${item.label}`">
            <button
              v-if="resolvePublicLink(item.url).kind === 'hash'"
              :ref="(el) => setNavItemEl(idx, el)"
              type="button"
              class="dm-nav__item"
              @click="handleHashNavigation((resolvePublicLink(item.url) as { kind: 'hash'; hashId: string }).hashId)"
            >
              {{ item.label }}
            </button>
            <RouterLink
              v-else-if="resolvePublicLink(item.url).kind === 'route'"
              :ref="(el) => setNavItemEl(idx, el)"
              :to="resolvePublicLink(item.url).href"
              class="dm-nav__item"
              :class="{ 'is-active': activeNavIndex === idx }"
              @pointerenter="prefetchPath(item.url)"
              @focus="prefetchPath(item.url)"
            >
              {{ item.label }}
            </RouterLink>
            <a
              v-else-if="resolvePublicLink(item.url).kind === 'external' || resolvePublicLink(item.url).kind === 'native'"
              :ref="(el) => setNavItemEl(idx, el)"
              :href="resolvePublicLink(item.url).href"
              target="_blank"
              rel="noopener noreferrer"
              class="dm-nav__item"
            >
              {{ item.label }}
            </a>
          </template>
        </nav>
      </div>

      <div class="dm-actions">
        <template v-if="headerSecondaryCta">
          <button
            v-if="headerSecondaryCta.target.kind === 'hash'"
            type="button"
            class="dm-pill dm-pill--glass dm-pill--sm"
            @click="handleHashNavigation(headerSecondaryCta.target.hashId)"
          >
            {{ headerSecondaryCta.label }}
          </button>
          <RouterLink
            v-else-if="headerSecondaryCta.target.kind === 'route'"
            :to="headerSecondaryCta.target.href"
            class="dm-pill dm-pill--glass dm-pill--sm"
            @pointerenter="prefetchTarget(headerSecondaryCta.target)"
            @focus="prefetchTarget(headerSecondaryCta.target)"
          >
            {{ headerSecondaryCta.label }}
          </RouterLink>
          <a
            v-else-if="headerSecondaryCta.target.kind === 'external' || headerSecondaryCta.target.kind === 'native'"
            :href="headerSecondaryCta.target.href"
            target="_blank"
            rel="noopener noreferrer"
            class="dm-pill dm-pill--glass dm-pill--sm"
          >
            {{ headerSecondaryCta.label }}
          </a>
        </template>

        <template v-if="headerPrimaryCta">
          <button
            v-if="headerPrimaryCta.target.kind === 'hash'"
            type="button"
            class="dm-pill dm-pill--ink dm-pill--sm"
            @click="handleHashNavigation(headerPrimaryCta.target.hashId)"
          >
            {{ headerPrimaryCta.label }}
          </button>
          <RouterLink
            v-else-if="headerPrimaryCta.target.kind === 'route'"
            :to="headerPrimaryCta.target.href"
            class="dm-pill dm-pill--ink dm-pill--sm"
            @pointerenter="prefetchTarget(headerPrimaryCta.target)"
            @focus="prefetchTarget(headerPrimaryCta.target)"
          >
            {{ headerPrimaryCta.label }}
          </RouterLink>
          <a
            v-else-if="headerPrimaryCta.target.kind === 'external' || headerPrimaryCta.target.kind === 'native'"
            :href="headerPrimaryCta.target.href"
            target="_blank"
            rel="noopener noreferrer"
            class="dm-pill dm-pill--ink dm-pill--sm"
          >
            {{ headerPrimaryCta.label }}
          </a>
        </template>
      </div>
    </div>

    <!-- 移动端毛玻璃折叠抽屉 -->
    <Transition name="dm-drawer">
      <div v-if="mobileMenuOpen" class="dm-drawer" role="dialog" aria-label="移动端导航">
        <nav class="dm-drawer__nav">
          <template v-for="(item, idx) in publicHomeConfig.header.nav_links" :key="`mnav-${idx}-${item.label}`">
            <button
              v-if="resolvePublicLink(item.url).kind === 'hash'"
              type="button"
              class="dm-drawer__link"
              @click="handleHashNavigation((resolvePublicLink(item.url) as { kind: 'hash'; hashId: string }).hashId)"
            >
              <span>{{ item.label }}</span>
              <Icon name="chevron" :size="16" />
            </button>
            <RouterLink
              v-else-if="resolvePublicLink(item.url).kind === 'route'"
              :to="resolvePublicLink(item.url).href"
              class="dm-drawer__link"
              :class="{ 'is-active': activeNavIndex === idx }"
              @click="mobileMenuOpen = false"
              @pointerenter="prefetchPath(item.url)"
              @focus="prefetchPath(item.url)"
            >
              <span>{{ item.label }}</span>
              <Icon name="chevron" :size="16" />
            </RouterLink>
            <a
              v-else-if="resolvePublicLink(item.url).kind === 'external' || resolvePublicLink(item.url).kind === 'native'"
              :href="resolvePublicLink(item.url).href"
              target="_blank"
              rel="noopener noreferrer"
              class="dm-drawer__link"
              @click="mobileMenuOpen = false"
            >
              <span>{{ item.label }}</span>
              <Icon name="chevron" :size="16" />
            </a>
          </template>
        </nav>

        <div class="dm-drawer__actions">
          <template v-if="headerPrimaryCta">
            <RouterLink
              v-if="headerPrimaryCta.target.kind === 'route'"
              :to="headerPrimaryCta.target.href"
              class="dm-pill dm-pill--ink"
              @click="mobileMenuOpen = false"
              @pointerenter="prefetchTarget(headerPrimaryCta.target)"
              @focus="prefetchTarget(headerPrimaryCta.target)"
            >
              {{ headerPrimaryCta.label }}
            </RouterLink>
            <a
              v-else-if="headerPrimaryCta.target.kind === 'external' || headerPrimaryCta.target.kind === 'native'"
              :href="headerPrimaryCta.target.href"
              target="_blank"
              rel="noopener noreferrer"
              class="dm-pill dm-pill--ink"
              @click="mobileMenuOpen = false"
            >
              {{ headerPrimaryCta.label }}
            </a>
          </template>

          <template v-if="headerSecondaryCta">
            <RouterLink
              v-if="headerSecondaryCta.target.kind === 'route'"
              :to="headerSecondaryCta.target.href"
              class="dm-pill dm-pill--glass"
              @click="mobileMenuOpen = false"
              @pointerenter="prefetchTarget(headerSecondaryCta.target)"
              @focus="prefetchTarget(headerSecondaryCta.target)"
            >
              {{ headerSecondaryCta.label }}
            </RouterLink>
            <a
              v-else-if="headerSecondaryCta.target.kind === 'external' || headerSecondaryCta.target.kind === 'native'"
              :href="headerSecondaryCta.target.href"
              target="_blank"
              rel="noopener noreferrer"
              class="dm-pill dm-pill--glass"
              @click="mobileMenuOpen = false"
            >
              {{ headerSecondaryCta.label }}
            </a>
          </template>
        </div>
      </div>
    </Transition>
  </header>
</template>

<style scoped>
/* ===== 持久化公开顶栏：5 层渐进渐变模糊 + 无硬底边线 ===== */
.dm-header {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  z-index: 40;
  height: 64px;
  border-bottom: 0;
}

.dm-header__blur {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 84px;
  z-index: 0;
  pointer-events: none;
  isolation: isolate;
}

.dm-header__blur::after {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  pointer-events: none;
  background: linear-gradient(
    to bottom,
    rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.94) 0%,
    rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.78) 26%,
    rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.44) 54%,
    rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.14) 78%,
    rgba(var(--dm-canvas-rgb, 255, 255, 255), 0) 100%
  );
  transition: opacity 0.34s var(--ease-kokonut, var(--md-ease));
}

.dm-header__blur-layer {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background: transparent;
  -webkit-backdrop-filter: blur(var(--hb-blur));
  backdrop-filter: blur(var(--hb-blur));
  -webkit-mask-repeat: no-repeat;
  -webkit-mask-size: 100% 100%;
  mask-repeat: no-repeat;
  mask-size: 100% 100%;
  transition: opacity 0.34s var(--md-ease);
}

.dm-header__blur-layer--1 {
  --hb-blur: 3px;
  -webkit-mask-image: linear-gradient(to bottom, transparent 0%, transparent 45%, #000 72%, #000 84%, transparent 100%);
  mask-image: linear-gradient(to bottom, transparent 0%, transparent 45%, #000 72%, #000 84%, transparent 100%);
}
.dm-header__blur-layer--2 {
  --hb-blur: 6px;
  -webkit-mask-image: linear-gradient(to bottom, transparent 0%, transparent 30%, #000 54%, #000 72%, transparent 92%, transparent 100%);
  mask-image: linear-gradient(to bottom, transparent 0%, transparent 30%, #000 54%, #000 72%, transparent 92%, transparent 100%);
}
.dm-header__blur-layer--3 {
  --hb-blur: 12px;
  -webkit-mask-image: linear-gradient(to bottom, transparent 0%, transparent 16%, #000 38%, #000 56%, transparent 78%, transparent 100%);
  mask-image: linear-gradient(to bottom, transparent 0%, transparent 16%, #000 38%, #000 56%, transparent 78%, transparent 100%);
}
.dm-header__blur-layer--4 {
  --hb-blur: 22px;
  -webkit-mask-image: linear-gradient(to bottom, #000 0%, #000 32%, transparent 60%, transparent 100%);
  mask-image: linear-gradient(to bottom, #000 0%, #000 32%, transparent 60%, transparent 100%);
}
.dm-header__blur-layer--5 {
  --hb-blur: 32px;
  -webkit-mask-image: linear-gradient(to bottom, #000 0%, #000 18%, transparent 42%, transparent 100%);
  mask-image: linear-gradient(to bottom, #000 0%, #000 18%, transparent 42%, transparent 100%);
}

.dm-header--transparent:not(.is-scrolled):not(.is-open) .dm-header__blur::after,
.dm-header--transparent:not(.is-scrolled):not(.is-open) .dm-header__blur-layer {
  opacity: 0;
}

.dm-header--no-blur {
  transition: background-color 0.28s ease, border-color 0.28s ease;
}

.dm-header--no-blur.is-scrolled,
.dm-header--no-blur.is-open,
.dm-header--no-blur:not(.dm-header--transparent) {
  background: rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.94);
  border-bottom: 1px solid rgba(0, 0, 0, 0.08);
}

.dm-header__inner {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  max-width: 1440px;
  height: 64px;
  margin: 0 auto;
  padding: 0 72px;
}

.dm-header__left {
  display: flex;
  align-items: center;
  gap: 36px;
  min-width: 0;
}

.dm-menu-btn {
  display: none;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 9999px;
  background: rgba(255, 255, 255, 0.42);
  border: 1px solid rgba(20, 20, 19, 0.1);
  -webkit-backdrop-filter: blur(12px);
  backdrop-filter: blur(12px);
  color: var(--color-ink);
  transition:
    background-color 0.2s ease,
    border-color 0.2s ease,
    transform 0.18s cubic-bezier(0.22, 1, 0.36, 1);
}

.dm-menu-btn:hover {
  background: rgba(255, 255, 255, 0.78);
  border-color: rgba(20, 20, 19, 0.2);
}

.dm-menu-btn:active {
  transform: scale(0.95);
}

.dm-brand {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  flex-shrink: 0;
  color: var(--color-ink);
  text-decoration: none;
  transition:
    opacity 0.18s ease,
    transform 0.18s cubic-bezier(0.22, 1, 0.36, 1);
}

.dm-brand:active {
  transform: scale(0.975);
  opacity: 0.86;
}

.dm-brand strong {
  font-family: var(--dm-heading-font, var(--font-sans));
  font-size: 18px;
  font-weight: 500;
  letter-spacing: -0.02em;
}

.dm-nav {
  position: relative;
  display: flex;
  align-items: center;
  gap: 4px;
}

.dm-nav__indicator {
  position: absolute;
  top: 0;
  left: 0;
  height: 34px;
  border-radius: 9999px;
  background: rgba(0, 0, 0, 0.055);
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.04);
  pointer-events: none;
  z-index: 0;
}

.dm-nav__item {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  height: 34px;
  padding: 0 14px;
  border-radius: 9999px;
  color: var(--color-ink);
  font-size: 14px;
  font-weight: 400;
  text-decoration: none;
  white-space: nowrap;
  transition:
    background-color 0.18s ease,
    color 0.18s ease,
    box-shadow 0.18s ease,
    transform 0.18s cubic-bezier(0.22, 1, 0.36, 1);
}

.dm-nav__item:hover:not(.is-active) {
  background: rgba(0, 0, 0, 0.035);
  box-shadow: none;
}

.dm-nav__item:active {
  transform: scale(0.97);
}

.dm-nav__item.is-active {
  font-weight: 500;
}

.dm-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.dm-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 42px;
  padding: 0 20px;
  border-radius: 9999px;
  font-size: 14px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  text-decoration: none;
  transition:
    background-color 0.2s cubic-bezier(0.22, 1, 0.36, 1),
    box-shadow 0.2s cubic-bezier(0.22, 1, 0.36, 1),
    color 0.2s ease,
    transform 0.2s cubic-bezier(0.22, 1, 0.36, 1);
}

.dm-pill:active {
  transform: scale(0.978);
}

.dm-pill--sm {
  height: 36px;
  padding: 0 16px;
  font-size: 13.5px;
}

.dm-pill--ink {
  background: var(--color-ink);
  color: var(--color-on-dark);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.14), 0 1px 2px rgba(0, 0, 0, 0.16);
}

.dm-pill--ink:hover {
  background: var(--color-ink-hover);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.16), 0 2px 6px rgba(0, 0, 0, 0.18);
  color: #fff;
}

.dm-pill--glass {
  background: #ffffff;
  color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04), 0 0 0 1px rgba(0, 0, 0, 0.09);
}

.dm-pill--glass:hover {
  background: #fafafa;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.06), 0 0 0 1px rgba(0, 0, 0, 0.16);
}

/* 移动端抽屉 */
.dm-drawer {
  position: absolute;
  top: 64px;
  left: 0;
  right: 0;
  z-index: 2;
  padding: 16px 20px 24px;
  background: rgba(var(--dm-canvas-rgb, 255, 255, 255), 0.96);
  -webkit-backdrop-filter: blur(22px);
  backdrop-filter: blur(22px);
  border-bottom: 1px solid rgba(0, 0, 0, 0.08);
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.08);
}

.dm-drawer__nav {
  display: grid;
  gap: 4px;
  margin-bottom: 16px;
}

.dm-drawer__link {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  padding: 12px 14px;
  border-radius: 14px;
  color: var(--color-ink);
  font-size: 15.5px;
  font-weight: 500;
  text-align: left;
  transition:
    background-color 0.18s ease,
    transform 0.18s cubic-bezier(0.22, 1, 0.36, 1);
}

.dm-drawer__link:hover,
.dm-drawer__link.is-active {
  background: rgba(20, 20, 19, 0.06);
}

.dm-drawer__link:active {
  transform: scale(0.986);
}

.dm-drawer__actions {
  display: grid;
  gap: 10px;
}

.dm-drawer-enter-active,
.dm-drawer-leave-active {
  transition: opacity 0.22s ease, transform 0.22s cubic-bezier(0.16, 1, 0.3, 1);
}

.dm-drawer-enter-from,
.dm-drawer-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}

@media (max-width: 1080px) {
  .dm-header__inner {
    padding: 0 40px;
  }
}

@media (max-width: 900px) {
  .dm-header__blur {
    height: 76px;
  }
  .dm-header__inner {
    padding: 0 20px;
  }
  .dm-header__left {
    gap: 10px;
  }
  .dm-menu-btn {
    display: inline-flex;
  }
  .dm-nav {
    display: none;
  }
}

@media (max-width: 640px) {
  .dm-actions .dm-pill--glass {
    display: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dm-header__blur::after,
  .dm-header__blur-layer,
  .dm-nav__indicator,
  .dm-nav__item,
  .dm-brand,
  .dm-menu-btn,
  .dm-drawer__link,
  .dm-pill {
    transition: none !important;
  }
  .dm-nav__item:active,
  .dm-brand:active,
  .dm-menu-btn:active,
  .dm-drawer__link:active,
  .dm-pill:active {
    transform: none !important;
  }
}
</style>
