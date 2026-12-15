<script setup lang="ts">
// 管理后台：用配置文件中的管理员密码登录，查看与修改全部系统设置。
// 保存后写入数据目录中的 settings.yaml，管理员需要自己重启服务才会生效。
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { api, ApiError } from '../api'
import { getConsoleToken, setConsoleToken } from '../consoleToken'
import ConsoleChannels from '../components/ConsoleChannels.vue'
import ConsoleDatabase from '../components/ConsoleDatabase.vue'
import ConsoleOpenCode from '../components/ConsoleOpenCode.vue'
import ConsoleCards from '../components/ConsoleCards.vue'
import ConsoleDiagnostics from '../components/ConsoleDiagnostics.vue'
import ConsoleExtensions from '../components/ConsoleExtensions.vue'
import ConsolePlans from '../components/ConsolePlans.vue'
import ConsoleNotices from '../components/ConsoleNotices.vue'
import ConsoleCmsHome from '../components/ConsoleCmsHome.vue'
import ConsoleCmsMedia from '../components/ConsoleCmsMedia.vue'
import ConsoleCmsPosts from '../components/ConsoleCmsPosts.vue'
import ConsoleObserved from '../components/ConsoleObserved.vue'
import ConsoleApi from '../components/ConsoleApi.vue'
import ConsolePricing from '../components/ConsolePricing.vue'
import ConsoleUsers from '../components/ConsoleUsers.vue'
import Modal from '../components/Modal.vue'
import SettingField, { type Field } from '../components/SettingField.vue'
import TopBlur from '../components/TopBlur.vue'
import { session } from '../session'
import { toast } from '../toast'

interface SettingsResp {
  fields: Field[]
  groups: { key: string; label: string; help?: string }[]
  pending: number
  settings_path: string
  config_path: string
  default_password: boolean
  restart_hint: string
}

const token = ref(read())
const password = ref('')
const loggingIn = ref(false)
const data = ref<SettingsResp | null>(null)
const error = ref('')
const draft = reactive<Record<string, unknown>>({})
const saving = ref(false)
const justSaved = ref<string[]>([])
const query = ref('')
// tab 是左侧目录中选中的一项：设置分类的 key，或者 persona（人格档案）、extensions（技能与插件）、channels（聊天软件连接）。
const tab = ref(location.hash.slice(1) || 'models')
const showAdvanced = reactive<Record<string, boolean>>({})

interface PersonaResp {
  yaml: string
  source: 'web' | 'file' | 'builtin'
  path: string
  name: string
  default: string
}
const persona = ref<PersonaResp | null>(null)
const personaText = ref('')
const personaError = ref('')
const personaSaving = ref(false)
const confirmReset = ref(false)
const personaDirty = computed(() => !!persona.value && personaText.value !== persona.value.yaml)
const sourceLabel = computed(() => {
  switch (persona.value?.source) {
    case 'web':
      return '管理后台保存的人格'
    case 'file':
      return '配置文件 persona.file 指定的文件'
    default:
      return '内置的默认人格'
  }
})

function applyPersona(r: PersonaResp) {
  persona.value = r
  personaText.value = r.yaml
  if (session.meta) session.meta.name = r.name
}

async function loadPersona() {
  try {
    applyPersona(await call<PersonaResp>('GET', '/persona'))
  } catch (e) {
    personaError.value = e instanceof ApiError ? e.message : '加载失败'
  }
}

async function savePersona() {
  personaSaving.value = true
  personaError.value = ''
  try {
    applyPersona(await call<PersonaResp>('PUT', '/persona', { yaml: personaText.value }))
    toast(`人格已更新，${persona.value?.name}从下一句话开始就是新的样子`)
  } catch (e) {
    personaError.value = e instanceof ApiError ? e.message : '保存失败'
  } finally {
    personaSaving.value = false
  }
}

async function resetPersona() {
  confirmReset.value = false
  personaError.value = ''
  try {
    applyPersona(await call<PersonaResp>('DELETE', '/persona'))
    toast('已恢复默认人格')
  } catch (e) {
    personaError.value = e instanceof ApiError ? e.message : '操作失败'
  }
}

const pageEl = ref<HTMLElement | null>(null)

function openTab(t: string) {
  tab.value = t
  query.value = ''
  if (t === 'persona' && !persona.value) loadPersona()
  try {
    history.replaceState(null, '', `#${t}`)
  } catch {
    // 忽略
  }
  pageEl.value?.scrollTo({ top: 0 })
}
watch(
  () => data.value,
  (d) => {
    if (!d) return
    if (tab.value === 'persona' && !persona.value) loadPersona()
    if (!['persona', 'channels', 'extensions', 'users', 'plans', 'pricing', 'cards', 'notices', 'cms-home', 'cms-posts', 'cms-media', 'api', 'observed', 'diagnostics', 'database', 'opencode'].includes(tab.value) && !d.groups.some((g) => g.key === tab.value)) tab.value = 'models'
  },
)

function read() {
  return getConsoleToken()
}
function store(t: string) {
  token.value = t
  setConsoleToken(t)
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const resp = await fetch(`/api/v1/console${path}`, {
    method,
    headers: { 'Content-Type': 'application/json', 'X-Console-Token': token.value },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (!resp.ok) {
    let msg = `请求失败（HTTP ${resp.status}）`
    let code = 'http_error'
    try {
      const j = await resp.json()
      msg = j?.error?.message ?? msg
      code = j?.error?.code ?? code
    } catch {
      // 非 JSON 响应
    }
    if (resp.status === 401 && path !== '/login') store('')
    throw new ApiError(resp.status, code, msg)
  }
  if (resp.status === 204) return undefined as T
  return (await resp.json()) as T
}

async function login() {
  loggingIn.value = true
  error.value = ''
  try {
    const r = await call<{ token?: string; opencode_unlocked?: boolean }>('POST', '/login', { password: password.value })
    // 输入的是 OpenCode 启用口令：打开 OpenCode 接入，不登录管理后台。
    if (r.opencode_unlocked) {
      password.value = ''
      session.meta = await api.meta()
      toast('已开放 OpenCode 接入')
      return
    }
    store(r.token ?? '')
    password.value = ''
    await load()
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : '登录失败'
  } finally {
    loggingIn.value = false
  }
}

async function load() {
  try {
    data.value = await call<SettingsResp>('GET', '/settings')
    for (const k of Object.keys(draft)) delete draft[k]
  } catch (e) {
    if (!token.value) return
    error.value = e instanceof ApiError ? e.message : '加载失败'
  }
}

async function logout() {
  await call('POST', '/logout').catch(() => {})
  store('')
  data.value = null
}

// 输入框里显示的值：有未保存的修改用修改值，否则用已保存（待生效）的值，再否则用运行中的值。
function shown(f: Field): unknown {
  if (f.key in draft) return draft[f.key]
  if (f.type === 'secret') return ''
  if (f.saved !== undefined && f.saved !== null) return f.type === 'list' && Array.isArray(f.saved) ? f.saved.join(', ') : f.saved
  if (f.type === 'list' && Array.isArray(f.value)) return (f.value as string[]).join(', ')
  return f.value
}

function edit(f: Field, v: unknown) {
  draft[f.key] = v
}

const dirty = computed(() => Object.keys(draft).length)

function matches(f: Field, q: string) {
  return f.key.toLowerCase().includes(q) || f.label.toLowerCase().includes(q) || (f.help ?? '').toLowerCase().includes(q) || f.section.includes(q)
}

interface SectionView {
  key: string
  label: string
  common: Field[]
  advanced: Field[]
}
interface GroupView {
  key: string
  label: string
  help?: string
  sections: SectionView[]
  count: number
}

function sectionsOf(fields: Field[], groupKey: string): SectionView[] {
  const out: SectionView[] = []
  for (const f of fields) {
    let s = out.find((x) => x.label === f.section)
    if (!s) out.push((s = { key: `${groupKey}/${f.section}`, label: f.section, common: [], advanced: [] }))
    ;(f.advanced ? s.advanced : s.common).push(f)
  }
  return out
}

// 目录：每个分类和其中待重启、未保存的数量。
const nav = computed(() =>
  (data.value?.groups ?? [])
    .map((g) => {
      const fs = data.value!.fields.filter((f) => f.group === g.key)
      return { ...g, total: fs.length, pending: fs.filter((f) => f.pending).length, dirty: fs.filter((f) => f.key in draft).length }
    })
    .filter((g) => g.total > 0),
)

// 正在看的内容：有搜索词时显示所有分类里匹配的设置（高级设置也一起），否则只显示选中的分类。
const visible = computed<GroupView[]>(() => {
  if (!data.value) return []
  const q = query.value.trim().toLowerCase()
  return data.value.groups
    .filter((g) => (q ? true : g.key === tab.value))
    .map((g) => {
      const fs = data.value!.fields.filter((f) => f.group === g.key && (!q || matches(f, q)))
      return { key: g.key, label: g.label, help: g.help, sections: sectionsOf(fs, g.key), count: fs.length }
    })
    .filter((g) => g.count > 0)
})
const searching = computed(() => query.value.trim() !== '')

async function save() {
  saving.value = true
  error.value = ''
  try {
    const changes: Record<string, unknown> = {}
    for (const [k, v] of Object.entries(draft)) {
      const f = data.value!.fields.find((x) => x.key === k)!
      changes[k] = f.type === 'int' || f.type === 'float' || f.type === 'context' ? Number(v) : v
    }
    const r = await call<{ changed: string[] }>('PUT', '/settings', { changes })
    justSaved.value = r.changed
    toast(`已保存 ${r.changed.length} 项，重启服务后生效`)
    await load()
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : '保存失败'
  } finally {
    saving.value = false
  }
}

async function discard(f: Field) {
  try {
    await call('POST', '/settings/discard', { keys: [f.key] })
    toast(`「${f.label}」已恢复为配置文件中的设置，重启后生效`)
    await load()
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : '操作失败'
  }
}

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast('已复制')
  } catch {
    // 复制失败时用户可以手动选择
  }
}

onMounted(() => {
  if (token.value) load()
})
</script>

<template>
  <main class="main">
    <header class="topbar">
      <TopBlur />
      <div class="topbar__titles">
        <h1>管理后台</h1>
      </div>
      <button v-if="data" class="btn btn-ghost" @click="logout">退出管理后台</button>
    </header>

    <div ref="pageEl" class="page console-page">
      <div class="page__inner page__inner--wide console-wrap">
        <section v-if="!data" class="panel panel--inset login">
          <h2>输入管理员密码</h2>
          <p class="muted">管理员密码在服务器的配置文件 <code>admin.password</code> 中设置，默认是 1228。</p>
          <form @submit.prevent="login">
            <div class="field">
              <label class="field__label" for="admin-pw">管理员密码</label>
              <input id="admin-pw" v-model="password" class="text-input" type="password" autocomplete="current-password" required />
            </div>
            <p v-if="error" class="form-flash form-flash--error">{{ error }}</p>
            <button class="btn btn-primary btn-lg login__submit" :disabled="loggingIn">{{ loggingIn ? '正在验证' : '进入管理后台' }}</button>
          </form>
        </section>

        <template v-else>
          <p v-if="data.default_password" class="form-flash form-flash--error console-alert">
            管理员密码还是默认的 1228，任何能打开这个网站的人都能修改系统设置。请在服务器上编辑
            <code>{{ data.config_path || '配置文件' }}</code> 中的 <code>admin.password</code>，然后重启服务。
          </p>
          <div v-if="data.pending" class="form-flash restart console-alert">
            <p><strong>{{ data.pending }} 项修改尚未生效。</strong>请在服务器上执行下面的命令重启服务：</p>
            <div class="cmd">
              <code>{{ data.restart_hint }}</code>
              <button class="btn btn-sm btn-outline" @click="copy(data.restart_hint)">复制</button>
            </div>
          </div>
          <div class="console">
            <nav class="toc" aria-label="设置目录">
              <input v-model="query" class="text-input toc__search" type="search" placeholder="搜索设置" aria-label="搜索设置" />
              <p class="toc__title">系统设置</p>
              <button
                v-for="g in nav"
                :key="g.key"
                type="button"
                class="toc__item"
                :class="{ 'is-active': !searching && tab === g.key }"
                @click="openTab(g.key)"
              >
                <span>{{ g.label }}</span>
                <span v-if="g.dirty" class="toc__badge toc__badge--dirty" :title="`${g.dirty} 项未保存`">{{ g.dirty }}</span>
                <span v-else-if="g.pending" class="toc__badge" :title="`${g.pending} 项待重启生效`">{{ g.pending }}</span>
              </button>
              <template v-if="session.meta?.billing">
                <p class="toc__title">运营</p>
                <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'users' }" @click="openTab('users')">用户管理</button>
                <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'plans' }" @click="openTab('plans')">会员套餐</button>
                <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'pricing' }" @click="openTab('pricing')">计费</button>
                <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'cards' }" @click="openTab('cards')">卡密</button>
                <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'api' }" @click="openTab('api')">API 接入</button>
              </template>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'notices' }" @click="openTab('notices')">通知</button>
              <p class="toc__title">内容管理</p>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'cms-home' }" @click="openTab('cms-home')">官网首页</button>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'cms-posts' }" @click="openTab('cms-posts')">文章管理</button>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'cms-media' }" @click="openTab('cms-media')">图床</button>
              <p class="toc__title">其他</p>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'persona' }" @click="openTab('persona')">人格档案</button>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'extensions' }" @click="openTab('extensions')">技能与插件</button>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'channels' }" @click="openTab('channels')">聊天软件连接</button>
              <button v-if="session.meta?.opencode" type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'opencode' }" @click="openTab('opencode')">OpenCode Go</button>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'database' }" @click="openTab('database')">数据库迁移</button>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'diagnostics' }" @click="openTab('diagnostics')">诊断</button>
              <button type="button" class="toc__item" :class="{ 'is-active': !searching && tab === 'observed' }" @click="openTab('observed')">主动关心记录</button>
            </nav>

            <div class="console__body">
          <template v-if="!searching && tab === 'persona'">
            <section class="panel panel--inset persona-panel">
              <h2>人格档案</h2>
              <p class="muted intro">
                决定{{ persona?.name ?? '布谷' }}是谁、怎么说话、在乎什么。保存后<strong>立即生效</strong>，不需要重启；
                对话中没有任何办法修改它。当前使用的是{{ sourceLabel }}<template v-if="persona?.path">（<code>{{ persona.path }}</code>）</template>。
              </p>
              <ul class="caption guide">
                <li><code>name</code> 名字、<code>identity</code> 一句话自我认知（写在同一行）、<code>personality</code> 性格、<code>speaking_style</code> 说话风格、<code>catchphrases</code> 口头禅、<code>interests</code> 兴趣、<code>values</code> 价值观、<code>principles</code> 必须遵守的原则</li>
                <li>name、identity、personality、principles 必填；列表每行以「- 」开头</li>
              </ul>
              <textarea v-model="personaText" class="textarea persona-editor" spellcheck="false" aria-label="人格档案 YAML" />
              <p v-if="personaError" class="form-flash form-flash--error">{{ personaError }}</p>
              <div class="persona-actions">
                <button class="btn btn-danger-lite" :disabled="persona?.source === 'builtin' && !personaDirty" @click="confirmReset = true">恢复默认</button>
                <span class="spacer" />
                <button class="btn btn-ghost" :disabled="!personaDirty" @click="personaText = persona?.yaml ?? ''">撤销修改</button>
                <button class="btn btn-primary" :disabled="!personaDirty || personaSaving" @click="savePersona">{{ personaSaving ? '正在保存' : '保存并生效' }}</button>
              </div>
            </section>
          </template>

          <ConsoleChannels v-else-if="!searching && tab === 'channels'" :call="call" />

          <ConsoleExtensions v-else-if="!searching && tab === 'extensions'" :call="call" :token="token" />

          <template v-else-if="!searching && ['users', 'plans', 'pricing', 'cards', 'notices', 'cms-home', 'cms-posts', 'cms-media', 'api'].includes(tab)">
            <p v-if="data.default_password" class="form-flash form-flash--error console-alert">
              管理员密码还是默认的 1228，为了安全，用户管理、会员、卡密、通知、官网首页、文章管理、图床和 API 接入暂时不能用。请先在服务器上改掉配置文件里的 <code>admin.password</code> 并重启服务。
            </p>
            <ConsoleUsers v-else-if="tab === 'users'" :call="call" />
            <ConsolePlans v-else-if="tab === 'plans'" :call="call" />
            <ConsolePricing v-else-if="tab === 'pricing'" :call="call" />
            <ConsoleNotices v-else-if="tab === 'notices'" :call="call" />
            <ConsoleCmsHome v-else-if="tab === 'cms-home'" :call="call" :token="token" />
            <ConsoleCmsPosts v-else-if="tab === 'cms-posts'" :call="call" :token="token" />
            <ConsoleCmsMedia v-else-if="tab === 'cms-media'" :call="call" :token="token" />
            <ConsoleApi v-else-if="tab === 'api'" :call="call" />
            <ConsoleCards v-else :call="call" :token="token" />
          </template>

          <ConsoleDiagnostics v-else-if="!searching && tab === 'diagnostics'" :call="call" />

          <ConsoleObserved v-else-if="!searching && tab === 'observed'" :call="call" />

          <ConsoleDatabase v-else-if="!searching && tab === 'database'" :call="call" />

          <ConsoleOpenCode v-else-if="!searching && tab === 'opencode' && session.meta?.opencode" :call="call" />

          <template v-else>
            <p v-if="error" class="form-flash form-flash--error">{{ error }}</p>
            <p v-if="searching && !visible.length" class="form-flash">没有找到「{{ query }}」相关的设置</p>
            <section v-for="g in visible" :key="g.key" class="group">
              <header class="group__head">
                <h2>{{ g.label }}</h2>
                <p v-if="g.help && !searching" class="muted">{{ g.help }}</p>
              </header>
              <section v-for="sec in g.sections" :key="sec.key" class="panel panel--inset section">
                <h3 class="section__title">{{ sec.label }}</h3>
                <div class="section__fields">
                  <SettingField
                    v-for="f in sec.common"
                    :key="f.key"
                    :field="f"
                    :value="shown(f)"
                    :dirty="f.key in draft"
                    @edit="(v) => edit(f, v)"
                    @discard="discard(f)"
                  />
                  <template v-if="sec.advanced.length">
                    <template v-if="searching || showAdvanced[sec.key] || !sec.common.length">
                      <SettingField
                        v-for="f in sec.advanced"
                        :key="f.key"
                        :field="f"
                        :value="shown(f)"
                        :dirty="f.key in draft"
                        @edit="(v) => edit(f, v)"
                        @discard="discard(f)"
                      />
                    </template>
                  </template>
                </div>
                <button
                  v-if="sec.advanced.length && !searching && sec.common.length"
                  type="button"
                  class="adv-toggle"
                  :aria-expanded="!!showAdvanced[sec.key]"
                  @click="showAdvanced[sec.key] = !showAdvanced[sec.key]"
                >
                  {{ showAdvanced[sec.key] ? '收起高级设置' : `展开高级设置（${sec.advanced.length} 项）` }}
                </button>
              </section>
            </section>
            <p class="muted foot">
              这里的修改保存在 <code>{{ data.settings_path }}</code>，覆盖配置文件中的同名设置，<strong>重启服务后生效</strong>；
              环境变量中的设置优先级最高。管理员密码和加密密钥只能在配置文件中修改。
            </p>
          </template>
            </div>
          </div>

          <Modal :open="confirmReset" title="恢复默认人格？" subtitle="管理后台保存的人格会被删除，恢复为配置文件指定的或内置的人格，立即生效。" @close="confirmReset = false">
            <div class="modal-actions">
              <button class="btn" @click="confirmReset = false">取消</button>
              <button class="btn btn-danger" @click="resetPersona">恢复默认</button>
            </div>
          </Modal>

          <div v-if="dirty" class="savebar" role="status" aria-live="polite">
            <span class="savebar__dot" aria-hidden="true" />
            <span class="savebar__text">{{ dirty }} 项修改未保存</span>
            <div class="savebar__actions">
              <button class="btn btn-sm btn-ghost" @click="load">放弃</button>
              <button class="btn btn-sm btn-primary" :disabled="saving" @click="save">{{ saving ? '正在保存' : '保存修改' }}</button>
            </div>
          </div>
        </template>
      </div>
    </div>
  </main>
</template>

<style scoped>
.console-page {
  padding: 0 28px 48px;
}
.console-wrap {
  width: 100%;
  max-width: 1520px;
  margin: 0 auto;
  padding-top: 68px;
}
.login {
  max-width: 440px;
  margin: 8vh auto 0;
  padding: 36px 32px 32px;
  border: 0;
  border-radius: 28px;
  background: var(--md-surface-container-lowest);
  box-shadow: var(--md-elev-3);
}
.login h2 {
  margin: 0 0 8px;
  font-size: 22px;
  font-weight: 500;
  letter-spacing: -.02em;
}
.login p {
  margin: 0 0 20px;
  font-size: 14px;
  line-height: 1.65;
}
.login__submit {
  width: 100%;
  margin-top: 4px;
  border-radius: 9999px;
}
.console-alert {
  border-radius: 16px;
  border: 0;
}
.console {
  display: grid;
  grid-template-columns: 224px minmax(0, 1fr);
  gap: 32px;
  align-items: start;
}
.console__body {
  min-width: 0;
}
.toc {
  position: sticky;
  top: 68px;
  display: grid;
  gap: 1px;
  padding-bottom: 24px;
}
.toc__search {
  min-height: 36px;
  margin-bottom: 8px;
  padding: 0 14px;
  border-radius: 9999px;
  border: 0;
  background: var(--md-surface-container-high);
  font-size: 13px;
  transition: background-color var(--motion-fast) var(--md-ease), box-shadow var(--motion-fast) var(--md-ease);
}
.toc__search:hover {
  border: 0;
  background: var(--md-surface-container-highest);
}
.toc__search:focus {
  border: 0;
  background: var(--md-surface-container-lowest);
  box-shadow: var(--md-elev-1), 0 0 0 2px rgba(91, 122, 74, .22);
}
.toc__title {
  margin: 10px 12px 3px;
  color: var(--color-muted);
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: .06em;
}
.toc__title:first-of-type {
  margin-top: 2px;
}
.toc__item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  padding: 0 12px;
  border: 0;
  border-radius: 10px;
  color: var(--color-text-secondary);
  font-size: 13.5px;
  text-align: left;
  box-shadow: none;
  transition: background-color var(--motion-fast) var(--ease-kokonut), color var(--motion-fast) var(--ease-kokonut);
}
.toc__item span:first-child {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.toc__item:hover {
  background: var(--md-state-hover);
  color: var(--color-ink);
}
.toc__item.is-active {
  background: rgba(0, 0, 0, .055);
  color: var(--color-ink);
  font-weight: 600;
  box-shadow: none;
}
.toc__item.is-active::before {
  content: '';
  position: absolute;
  left: 4px;
  top: 8px;
  bottom: 8px;
  width: 2.5px;
  border-radius: 9999px;
  background: var(--color-accent-active);
}
.toc__badge {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  min-width: 20px;
  height: 20px;
  padding: 0 6px;
  border-radius: 9999px;
  background: var(--color-warning);
  color: #fff;
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
}
.toc__badge--dirty {
  background: var(--color-accent);
}
.group + .group {
  margin-top: 28px;
}
.group__head {
  margin-bottom: 14px;
}
.group__head h2 {
  margin: 0;
  font-size: 22px;
  font-weight: 500;
  letter-spacing: -.02em;
  line-height: 1.3;
  word-break: normal;
  overflow-wrap: anywhere;
}
.group__head p {
  margin: 6px 0 0;
  font-size: 14px;
  line-height: 1.65;
}
.section {
  margin-bottom: 16px;
  border-radius: 24px;
  border: 0;
  background: var(--md-surface-container-low);
}
.section__title {
  margin: 0 0 6px;
  padding-bottom: 12px;
  border-bottom: 1px solid rgba(20, 20, 19, .08);
  color: var(--color-ink);
  font-size: 15px;
  font-weight: 600;
  letter-spacing: -.01em;
}
.section__fields {
  display: grid;
}
.adv-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
  padding: 6px 14px;
  border-radius: 9999px;
  background: var(--md-primary-container);
  color: var(--md-on-primary-container);
  font-size: 13px;
  font-weight: 500;
  transition: background-color var(--motion-fast) var(--md-ease);
}
.adv-toggle:hover {
  background: #cfe0c1;
}
.foot {
  margin: 12px 0 0;
  font-size: 13px;
  line-height: 1.7;
}
.persona-panel {
  border-radius: 24px;
  border: 0;
  background: var(--md-surface-container-low);
}
.persona-panel h2 {
  font-size: 20px;
  font-weight: 500;
  letter-spacing: -.02em;
}
.guide {
  margin: 0 0 14px;
  padding-left: 18px;
  line-height: 1.75;
}
.persona-editor {
  min-height: 540px;
  border-radius: 16px;
  font-family: var(--font-mono);
  font-size: 13px;
  line-height: 1.68;
  tab-size: 2;
  white-space: pre;
  overflow-x: auto;
}
.persona-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 16px;
  flex-wrap: wrap;
}
.spacer {
  flex: 1;
}
.intro {
  margin: 0 0 16px;
  font-size: 14px;
  line-height: 1.7;
}
.restart p {
  margin: 0 0 8px;
}
.cmd {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.cmd code {
  padding: 7px 12px;
  border-radius: 10px;
  background: var(--md-surface-container-lowest);
  border: 0;
  font-size: 13px;
}
.savebar {
  position: sticky;
  bottom: 20px;
  z-index: 20;
  width: fit-content;
  max-width: 100%;
  margin: 24px auto 0;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px 8px 18px;
  border: 0;
  border-radius: 9999px;
  background: rgba(255, 255, 255, .94);
  -webkit-backdrop-filter: blur(14px);
  backdrop-filter: blur(14px);
  box-shadow: 0 8px 28px rgba(0, 0, 0, .09), 0 0 0 1px rgba(0, 0, 0, .08);
}
.savebar__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-accent);
  flex: 0 0 8px;
}
.savebar__text {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--color-ink);
  white-space: nowrap;
}
.savebar__actions {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: 8px;
}
@media (max-width: 900px) {
  .console-page {
    padding: 0 20px 36px;
  }
  .console {
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
  }
  .toc {
    position: static;
    display: flex;
    align-items: center;
    gap: 6px;
    overflow-x: auto;
    padding: 2px 2px 6px;
    scrollbar-width: none;
    -webkit-overflow-scrolling: touch;
  }
  .toc::-webkit-scrollbar {
    display: none;
  }
  .toc__search {
    flex: 0 0 156px;
    min-height: 36px;
    margin: 0;
  }
  .toc__title {
    display: none;
  }
  .toc__item {
    flex: 0 0 auto;
    min-height: 36px;
    padding: 0 14px;
    border: 0;
    border-radius: 9999px;
    background: var(--md-surface-container-low);
    white-space: nowrap;
  }
  .toc__item:hover {
    background: var(--md-surface-container);
    color: var(--color-ink);
  }
  .toc__item.is-active {
    background: var(--color-ink);
    color: #ffffff;
    font-weight: 600;
    box-shadow: none;
  }
  .toc__item.is-active::before {
    display: none;
  }
}
@media (max-width: 767px) {
  .console-page {
    padding: 0 var(--mobile-gutter) 32px;
  }
  .console-wrap {
    padding-top: 66px;
  }
  .login {
    margin-top: 4vh;
    padding: 26px 20px 24px;
    border-radius: 24px;
  }
  .section,
  .persona-panel {
    border-radius: 20px;
  }
  .savebar {
    width: 100%;
    justify-content: space-between;
    border-radius: 24px;
    padding: 10px 14px;
    flex-wrap: wrap;
  }
  .savebar__actions {
    margin-left: auto;
  }
}
@media (prefers-reduced-motion: reduce) {
  .toc__search,
  .toc__item,
  .adv-toggle {
    transition: none;
  }
}
</style>
