import { ref } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import { setUnauthorizedHandler } from './api'
import { resetPrivateSeo } from './seo'
import { bootstrap, logout, needsLogin, session } from './session'

const routeLoaders = {
  chat: () => import('./views/ChatView.vue'),
  memories: () => import('./views/MemoriesView.vue'),
  memos: () => import('./views/MemosView.vue'),
  files: () => import('./views/FilesView.vue'),
  tasks: () => import('./views/TasksView.vue'),
  ledger: () => import('./views/LedgerView.vue'),
  bgtasks: () => import('./views/BgTasksView.vue'),
  channels: () => import('./views/ChannelsView.vue'),
  profile: () => import('./views/ProfileView.vue'),
  settings: () => import('./views/SettingsView.vue'),
  console: () => import('./views/ConsoleView.vue'),
  welcome: () => import('./views/WelcomeView.vue'),
  projects: () => import('./views/ProjectsView.vue'),
  posts: () => import('./views/PostsView.vue'),
  'post-detail': () => import('./views/PostDetailView.vue'),
  login: () => import('./views/LoginView.vue'),
} as const

type RouteLoaderName = keyof typeof routeLoaders
const prefetchedRoutes = new Set<string>()

/** 按路由名称预取页面分包，避免重复请求；加载失败时允许后续重试。 */
export function prefetchRouteByName(name: string): void {
  if (!(name in routeLoaders) || prefetchedRoutes.has(name)) return
  prefetchedRoutes.add(name)
  void routeLoaders[name as RouteLoaderName]().catch(() => {
    prefetchedRoutes.delete(name)
  })
}

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'chat', component: routeLoaders.chat },
    { path: '/memories', name: 'memories', component: routeLoaders.memories },
    { path: '/memos', name: 'memos', component: routeLoaders.memos },
    { path: '/files', name: 'files', component: routeLoaders.files },
    { path: '/tasks', name: 'tasks', component: routeLoaders.tasks },
    { path: '/ledger', name: 'ledger', component: routeLoaders.ledger },
    { path: '/bgtasks', name: 'bgtasks', component: routeLoaders.bgtasks },
    { path: '/channels', name: 'channels', component: routeLoaders.channels },
    { path: '/profile', name: 'profile', component: routeLoaders.profile },
    { path: '/settings', name: 'settings', component: routeLoaders.settings },
    { path: '/console', name: 'console', component: routeLoaders.console },
    { path: '/welcome', name: 'welcome', component: routeLoaders.welcome },
    { path: '/projects', name: 'projects', component: routeLoaders.projects },
    { path: '/posts', name: 'posts', component: routeLoaders.posts },
    { path: '/posts/:slug', name: 'post-detail', component: routeLoaders['post-detail'] },
    { path: '/login', name: 'login', component: routeLoaders.login },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

// routeLoading 为 true 时页面顶部显示一根细进度线：切换页面要下载新页面的代码、超过 150 毫秒才显示，快的时候不闪。
export const routeLoading = ref(false)
let loadingTimer: ReturnType<typeof setTimeout> | undefined
router.beforeEach(() => {
  clearTimeout(loadingTimer)
  loadingTimer = setTimeout(() => (routeLoading.value = true), 150)
})
const stopLoading = () => {
  clearTimeout(loadingTimer)
  routeLoading.value = false
}
const PUBLIC_SEO_ROUTES = new Set(['welcome', 'projects', 'posts', 'post-detail'])
router.afterEach((to) => {
  stopLoading()
  if (!PUBLIC_SEO_ROUTES.has(String(to.name ?? ''))) {
    resetPrivateSeo(session.meta?.name || '布谷')
  }
})
router.onError(stopLoading)

router.beforeEach(async (to) => {
  if (!session.loaded) {
    try {
      await bootstrap()
    } catch {
      // 服务不可达时仍渲染页面，由 App 显示错误。
      return true
    }
  }
  // 管理后台用管理员密码单独验证，不需要先登录用户账号。
  const multi = session.meta?.mode === 'multi'
  if (to.name === 'projects' || to.name === 'posts' || to.name === 'post-detail') return true
  if (to.name === 'welcome') return multi && needsLogin() ? true : { name: 'chat' }
  if (to.name !== 'login' && to.name !== 'console' && needsLogin()) {
    // 多用户版直接打开首页时先看介绍主页，其他页面直接去登录（登录后回到原来的页面）。
    if (multi && to.name === 'chat') return { name: 'welcome' }
    return { name: 'login', query: { next: to.fullPath } }
  }
  if (to.name === 'login' && !needsLogin()) return { name: 'chat' }
  // 多用户版里已经登录的普通用户看不到管理后台（没登录时仍可以用管理员密码进入，方便第一次配置）。
  if (to.name === 'console' && multi && session.user && !session.user.is_admin) return { name: 'chat' }
  return true
})

setUnauthorizedHandler(() => {
  if (!session.meta?.password_required) return
  logout()
  if (router.currentRoute.value.name !== 'login') router.push({ name: 'login' })
})
