<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Icon from '../Icon.vue'
import { api, ApiError } from '../api'
import { applySession, session } from '../session'
import Collapse from '../components/Collapse.vue'
import GlassActionButton, { type GlassActionSweep } from '../components/GlassActionButton.vue'

const router = useRouter()
const route = useRoute()

const meta = computed(() => session.meta)
const siteName = computed(() => meta.value?.name?.trim() || '布谷')
const isMulti = computed(() => meta.value?.mode === 'multi')
const canRegister = computed(() => isMulti.value && meta.value?.registration !== 'closed')
const needInvite = computed(() => meta.value?.registration === 'invite')

const tab = ref<'login' | 'register'>('login')
const username = ref('')
const password = ref('')
const displayName = ref('')
const inviteCode = ref(typeof route.query.invite === 'string' ? route.query.invite : '')
const error = ref('')
const errorSeq = ref(0)
const submitBtnRef = ref<InstanceType<typeof GlassActionButton> | null>(null)
let pendingSession: Awaited<ReturnType<typeof api.login>> | null = null

if ((inviteCode.value || route.query.tab === 'register') && canRegister.value) tab.value = 'register'

watch(tab, () => {
  error.value = ''
})

async function performAuth() {
  error.value = ''
  pendingSession =
    tab.value === 'login'
      ? await api.login(username.value, password.value)
      : await api.register({
          username: username.value,
          password: password.value,
          display_name: displayName.value,
          invite_code: inviteCode.value,
        })
}

function onAuthError(e: unknown) {
  pendingSession = null
  error.value = e instanceof ApiError ? e.message : '登录没有成功，请再试一次。'
  errorSeq.value += 1
}

const authSweep: GlassActionSweep = {
  from: 'center',
  colors: ['#324926', '#5b7a4a', '#8cb276', '#e9f0e2'],
  tune: { gather: 480, snap: 420 },
  change: async () => {
    if (pendingSession) {
      applySession(pendingSession)
      pendingSession = null
    }
    const next = typeof route.query.next === 'string' && route.query.next.startsWith('/') ? route.query.next : '/'
    await router.replace(next)
    await nextTick()
  },
}

function submit() {
  void submitBtnRef.value?.trigger()
}
</script>

<template>
  <main class="auth">
    <div class="auth-bg" aria-hidden="true" />

    <div v-if="isMulti" class="auth-top">
      <RouterLink to="/welcome" class="back">
        <Icon name="chevron" :size="14" class="back__ico" />
        <span>了解{{ siteName }}</span>
      </RouterLink>
    </div>

    <div class="auth-stage">
      <div class="brand">
        <img src="/logo.png" :alt="`${siteName}标志`" width="30" height="30" />
        <strong>{{ siteName }}</strong>
      </div>

      <Transition name="morph" mode="out-in">
        <h1 :key="tab" class="auth-title">{{ tab === 'login' ? '欢迎回来' : '认识一下' }}</h1>
      </Transition>
      <p class="muted lede">记得你说过的事，也会在合适的时候问候你。</p>

      <div class="ku-tray auth-tray">
        <form class="ku-tray__card auth-card" @submit.prevent="submit">
        <div v-if="canRegister" class="type-switch tabs" role="tablist">
          <button type="button" role="tab" :aria-selected="tab === 'login'" :class="{ 'is-active': tab === 'login' }" @click="tab = 'login'">登录</button>
          <button type="button" role="tab" :aria-selected="tab === 'register'" :class="{ 'is-active': tab === 'register' }" @click="tab = 'register'">注册</button>
        </div>

        <div v-if="isMulti" class="field">
          <label class="field__label" for="username">用户名</label>
          <input id="username" v-model="username" class="text-input" autocomplete="username" required />
        </div>
        <Collapse :open="tab === 'register'">
          <div class="field">
            <label class="field__label" for="display">怎么称呼你</label>
            <input id="display" v-model="displayName" class="text-input" maxlength="32" />
            <p class="field__hint">可以不填，{{ siteName }}会用这个名字称呼你。</p>
          </div>
        </Collapse>
        <div class="field">
          <label class="field__label" for="password">{{ isMulti ? '密码' : '访问密码' }}</label>
          <input
            id="password"
            v-model="password"
            class="text-input"
            type="password"
            :autocomplete="tab === 'register' ? 'new-password' : 'current-password'"
            required
          />
          <p v-if="tab === 'register'" class="field__hint">至少 8 位。</p>
        </div>
        <Collapse :open="tab === 'register' && needInvite">
          <div class="field">
            <label class="field__label" for="invite">邀请码</label>
            <input id="invite" v-model="inviteCode" class="text-input" :required="tab === 'register' && needInvite" autocapitalize="characters" />
          </div>
        </Collapse>

        <p v-if="error" :key="errorSeq" class="form-flash form-flash--error" role="alert">{{ error }}</p>
        <div class="submit-wrap">
          <GlassActionButton
            ref="submitBtnRef"
            class="auth-action-btn"
            type="submit"
            material="tinted"
            size="lg"
            :label="tab === 'login' ? '登录进入' : '注册并进入'"
            :pending-label="tab === 'login' ? '正在登录' : '正在注册'"
            :success-label="tab === 'login' ? '欢迎回来' : '注册成功'"
            :reset-key="tab"
            :on-action="performAuth"
            :on-action-error="onAuthError"
            :sweep="authSweep"
          />
        </div>
        </form>
      </div>
    </div>
  </main>
</template>

<style scoped>
.auth {
  position: relative;
  min-height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  overflow-x: hidden;
  padding: 76px var(--mobile-gutter) 48px;
  background: #ffffff;
}

/* Kokonut UI 极简微网格与纯净高对比画布 */
.auth-bg {
  position: fixed;
  inset: 0;
  pointer-events: none;
  z-index: 0;
  background-image: radial-gradient(rgba(0, 0, 0, .06) 1px, transparent 1px);
  background-size: 24px 24px;
  -webkit-mask-image: radial-gradient(ellipse 75% 65% at 50% 42%, #000 0%, transparent 80%);
  mask-image: radial-gradient(ellipse 75% 65% at 50% 42%, #000 0%, transparent 80%);
}

.auth-top {
  position: fixed;
  top: 20px;
  left: 24px;
  z-index: 2;
}

.back {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 5px;
  height: 34px;
  padding: 0 14px 0 10px;
  border-radius: 9999px;
  border: 0;
  background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 0 0 1px rgba(0, 0, 0, .09);
  color: var(--color-ink);
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
  transition: background-color .15s var(--ease-kokonut), box-shadow .15s var(--ease-kokonut);
}

.back:hover {
  background: #f4f4f5;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .15);
}

.back__ico {
  transform: rotate(180deg);
  color: var(--color-text-secondary);
}

.auth-stage {
  position: relative;
  z-index: 1;
  width: 100%;
  max-width: 420px;
  display: flex;
  flex-direction: column;
  align-items: center;
}

.brand {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  margin-bottom: 20px;
}

.brand img {
  width: 28px;
  height: 28px;
  object-fit: contain;
}

.brand strong {
  font-family: var(--font-sans);
  font-size: 17.5px;
  font-weight: 600;
  letter-spacing: -0.02em;
  line-height: 1;
  color: var(--color-ink);
}

.auth-title {
  margin: 0;
  font-family: var(--font-sans);
  font-size: clamp(30px, 4.4vw, 40px);
  font-weight: 600;
  line-height: 1.14;
  letter-spacing: -0.03em;
  text-align: center;
  color: var(--color-ink);
  word-break: normal;
  overflow-wrap: anywhere;
}

.lede {
  margin: 10px 0 26px;
  max-width: 360px;
  font-size: 15px;
  line-height: 1.6;
  text-align: center;
}

.auth-tray {
  width: 100%;
}

.auth-card {
  width: 100%;
  padding: 26px 24px 24px;
}

.tabs {
  margin-bottom: 20px;
}

.submit-wrap {
  display: flex;
  justify-content: center;
  margin-top: 8px;
}

.auth-action-btn {
  width: 100%;
}

@media (max-width: 640px) {
  .auth {
    padding: 72px 16px 36px;
  }
  .auth-top {
    top: 14px;
    left: 16px;
  }
  .auth-card {
    padding: 22px 18px 20px;
  }
}
</style>
