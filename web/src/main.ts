import { createApp } from 'vue'
import App from './App.vue'
import { router } from './router'
import './style.css'
import { startImpersonation } from './api'
import { initSegmentedSwitches } from './segmentedMotion'

// 管理后台「临时登录」打开的新标签页：地址里 #imp= 后面是临时令牌（放在 # 后面不会发给服务器、不进日志），
// 存进这个标签页后马上从地址里去掉。
if (location.hash.startsWith('#imp=')) {
  startImpersonation(decodeURIComponent(location.hash.slice(5)))
  history.replaceState(null, '', location.pathname + location.search)
}

/** 页面就绪后平滑淡出并移除开屏画面；若尚在 0.35s 延迟内未显现则直接移除避免闪烁。 */
function dismissBoot() {
  const el = document.getElementById('app-boot')
  if (!el) return
  const opacity = Number.parseFloat(getComputedStyle(el).opacity || '0')
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  if (reduced || !Number.isFinite(opacity) || opacity < 0.05) {
    el.remove()
    return
  }
  el.style.opacity = String(opacity)
  el.style.animation = 'none'
  void el.offsetWidth
  el.classList.add('is-leaving')
  el.style.opacity = '0'
  let done = false
  const finish = () => {
    if (done) return
    done = true
    el.remove()
  }
  el.addEventListener('transitionend', finish, { once: true })
  window.setTimeout(finish, 320)
}

// 等第一次路由跳转完成再挂载：否则未登录时会先闪一下聊天页的侧边栏，再跳到介绍主页或登录页。
const app = createApp(App).use(router)
router.isReady().finally(() => {
  app.mount('#app')
  dismissBoot()
  initSegmentedSwitches()
})
