<script setup lang="ts">
// 设置 → API：用 OpenAI 或 Anthropic 格式的接口调用自己能用的模型。套餐包含 API 接入时才能用。
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, ApiError, type APIKeyInfo, type APIModel } from '../api'
import { session } from '../session'
import { toast } from '../toast'
import Icon from '../Icon.vue'
import Collapse from './Collapse.vue'
import CopyPill from './CopyPill.vue'
import HoldButton from './HoldButton.vue'
import Modal from './Modal.vue'
import StackedEmptyState from './StackedEmptyState.vue'

const name = computed(() => session.meta?.name ?? '布谷')
const loaded = ref(false)
const allowed = ref(false)
const keys = ref<APIKeyInfo[]>([])
const models = ref<APIModel[]>([])
const error = ref('')
const origin = location.origin
const tab = ref<'openai' | 'anthropic'>('openai')

const charged = computed(() => models.value.filter((m) => !m.personal))
// 最低的倍率（用来提醒「比网页贵」）。
const minScale = computed(() => (charged.value.length ? Math.min(...charged.value.map((m) => m.scale)) : 1))
const sample = computed(() => models.value.find((m) => m.is_default)?.name ?? models.value[0]?.name ?? 'deepseek-flash')

onMounted(load)

async function load() {
  try {
    const r = await api.apiAccess()
    allowed.value = r.allowed
    keys.value = r.keys ?? []
    models.value = r.models ?? []
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : '加载失败'
  } finally {
    loaded.value = true
  }
}

const copiedKey = ref('')
let copyResetTimer: ReturnType<typeof setTimeout> | undefined

// 新创建 API Key 逐字乱码解密揭示（1:1 kokonutui-pro/card/api-keys-card ScrambleReveal）
const CHARSET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789'
const scrambledText = ref('')
let scrambleRaf = 0

onBeforeUnmount(() => {
  clearTimeout(copyResetTimer)
  cancelAnimationFrame(scrambleRaf)
})

function startScramble(secret: string) {
  cancelAnimationFrame(scrambleRaf)
  if (typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    scrambledText.value = secret
    return
  }
  const start = performance.now()
  const prefix = secret.slice(0, 6)
  const rest = secret.slice(6)
  const tick = (now: number) => {
    const t = now - start
    const settled = Math.floor(Math.max(0, t - 110) / 14)
    if (settled >= rest.length) {
      scrambledText.value = secret
      return
    }
    const horizon = Math.min(rest.length, Math.ceil(t / 7))
    let body = rest.slice(0, settled)
    for (let i = settled; i < horizon; i++) {
      body += CHARSET.charAt(Math.floor(Math.random() * CHARSET.length))
    }
    scrambledText.value = prefix + body
    scrambleRaf = requestAnimationFrame(tick)
  }
  scrambledText.value = prefix
  scrambleRaf = requestAnimationFrame(tick)
}

async function copy(text: string, what = '已复制', markKey = '') {
  try {
    await navigator.clipboard.writeText(text)
    if (markKey) {
      copiedKey.value = markKey
      clearTimeout(copyResetTimer)
      copyResetTimer = setTimeout(() => {
        if (copiedKey.value === markKey) copiedKey.value = ''
      }, 1800)
    }
    toast(what)
  } catch {
    toast('复制失败，请手动选中复制', { tone: 'danger' })
  }
}

// ---- Key ----
const creating = ref(false)
const newName = ref('')
const busy = ref(false)
const createdKey = ref<{ id: number; key: string } | null>(null)

const displayKeys = computed(() => {
  const rk = createdKey.value
  if (!rk) return keys.value
  const head = keys.value.find((k) => k.id === rk.id)
  if (!head) return keys.value
  return [head, ...keys.value.filter((k) => k.id !== rk.id)]
})

async function create() {
  if (busy.value) return
  busy.value = true
  try {
    const r = await api.createAPIKey(newName.value)
    createdKey.value = { id: r.info.id, key: r.key }
    startScramble(r.key)
    creating.value = false
    newName.value = ''
    await load()
  } catch (e) {
    toast(e instanceof ApiError ? e.message : '创建失败', { tone: 'danger' })
  } finally {
    busy.value = false
  }
}

async function revokeKey(k: APIKeyInfo) {
  try {
    await api.deleteAPIKey(k.id)
    if (createdKey.value?.id === k.id) createdKey.value = null
    toast('已撤销，用它的请求会立即失效')
    await load()
  } catch (e) {
    toast(e instanceof ApiError ? e.message : '撤销失败')
  }
}

function when(s?: string) {
  return s ? new Date(s).toLocaleString() : '还没用过'
}

const examples = computed(() => ({
  openai: `curl ${origin}/v1/chat/completions \\
  -H "Authorization: Bearer 你的 API Key" \\
  -H "Content-Type: application/json" \\
  -d '{"model": "${sample.value}", "messages": [{"role": "user", "content": "你好"}]}'

# Python（openai 库）
from openai import OpenAI
client = OpenAI(base_url="${origin}/v1", api_key="你的 API Key")
r = client.chat.completions.create(model="${sample.value}", messages=[{"role": "user", "content": "你好"}])
print(r.choices[0].message.content)`,
  anthropic: `curl ${origin}/v1/messages \\
  -H "x-api-key: 你的 API Key" \\
  -H "anthropic-version: 2023-06-01" \\
  -H "Content-Type: application/json" \\
  -d '{"model": "${sample.value}", "max_tokens": 1024, "messages": [{"role": "user", "content": "你好"}]}'

# Python（anthropic 库）
import anthropic
client = anthropic.Anthropic(base_url="${origin}", api_key="你的 API Key")
m = client.messages.create(model="${sample.value}", max_tokens=1024, messages=[{"role": "user", "content": "你好"}])
print(m.content[0].text)

# Claude Code 等用 Anthropic 接口的工具
export ANTHROPIC_BASE_URL=${origin}
export ANTHROPIC_API_KEY=你的 API Key`,
}))
</script>

<template>
  <section id="api" class="ku-tray api-tray">
    <header class="ku-tray__head api-tray__head">
      <h2>API 接口与密钥</h2>
      <button v-if="loaded && allowed" class="btn btn-sm btn-primary" :disabled="session.impersonated" @click="creating = true"><Icon name="plus" :size="14" /> 新建 Key</button>
    </header>
    <div class="ku-tray__card api-card">
      <p class="muted intro">
        用 OpenAI 或 Anthropic 格式的接口，在自己的程序、脚本或别的聊天工具里调用你在{{ name }}这里能用的所有模型。
        API 只是直接调模型，没有{{ name }}的性格、记忆和工具。
      </p>
      <p v-if="error" class="form-flash form-flash--error">{{ error }}</p>
      <div v-else-if="!loaded" class="skeleton skel" aria-hidden="true" />
      <div v-else-if="!allowed" class="locked">
        <span class="locked__icon"><Icon name="code" :size="22" /></span>
        <p>你现在的套餐不包含 API 接入。开通包含 API 接入的会员套餐后就能在这里生成 API Key。</p>
        <RouterLink to="/profile" class="btn btn-sm">看看会员套餐</RouterLink>
      </div>
      <template v-else>
        <div v-if="charged.length" class="note">
          API 调用按网页价格的 <strong>{{ minScale }} 倍</strong>起计费（计入额度的 token 也按倍数算），在网页上和{{ name }}聊天更划算。
          自己添加的模型用的是你自己的 Key，不计费。
        </div>

        <h3>接口地址</h3>
        <div class="kv-group">
          <div class="kv">
            <span class="kv__k">OpenAI 格式</span>
            <div class="kv__pill"><CopyPill :value="`${origin}/v1`" label="OpenAI 接口地址" compact /></div>
          </div>
          <div class="kv">
            <span class="kv__k">Anthropic 格式</span>
            <div class="kv__pill"><CopyPill :value="origin" label="Anthropic 接口地址" compact /></div>
          </div>
        </div>

        <div class="sub-head">
          <h3>API Key</h3>
        </div>
        <StackedEmptyState
          v-if="!displayKeys.length"
          compact
          icon="code"
          tint="sky"
          title="还没有 API Key"
          description="点击右上角「新建 Key」创建一把密钥，支持一键复制与长按防误删"
        />
        <TransitionGroup v-else tag="div" name="list" class="keys">
          <div
            v-for="k in displayKeys"
            :key="k.id"
            class="key"
            :class="{ 'is-revealed': createdKey?.id === k.id }"
          >
            <div class="key__row">
              <div class="key__text">
                <p class="key__name">
                  <span>{{ k.name || '未命名' }}</span>
                  <Transition name="morph" mode="out-in">
                    <span v-if="createdKey?.id === k.id" key="new" class="reveal__badge">新密钥只显示这一次</span>
                    <code v-else key="hint">{{ k.hint }}</code>
                  </Transition>
                </p>
                <p class="caption">创建于 {{ new Date(k.created_at).toLocaleDateString() }} · 最近使用：{{ when(k.last_used_at) }}</p>
              </div>
              <button
                v-if="createdKey?.id === k.id"
                type="button"
                class="btn btn-sm btn-ghost"
                @click="createdKey = null"
              >
                完成
              </button>
              <div v-else class="key__del">
                <HoldButton
                  label="长按撤销"
                  holding-label="松手即取消"
                  :disabled="session.impersonated"
                  @confirm="revokeKey(k)"
                />
              </div>
            </div>
            <Collapse :open="createdKey?.id === k.id">
              <div class="reveal" role="status">
                <div class="created">
                  <code class="created__code">{{ scrambledText || createdKey?.key }}</code>
                  <CopyPill v-if="createdKey" :value="createdKey.key" label="完整 API Key" compact @copy="(ok) => ok && toast('API Key 已复制')" />
                </div>
                <p class="caption warn">请妥善保存，点「完成」收起后将不再显示完整密钥；若泄露可长按撤销重开。</p>
              </div>
            </Collapse>
          </div>
        </TransitionGroup>

        <h3>能用的模型</h3>
        <p class="caption">请求里的 <code>model</code> 填左边的名字；也可以用 <code>GET /v1/models</code> 查。</p>
        <div class="models">
          <div v-for="m in models" :key="m.id" class="model">
            <code class="model__name" :title="`点击复制 ${m.name}`" @click="copy(m.name, `已复制 ${m.name}`)">{{ m.name }}</code>
            <span class="model__label">{{ m.display_name }}<span v-if="m.is_default" class="tag">默认</span></span>
            <span class="model__price">{{ m.personal ? '自己的 Key，不计费' : `网页价 ×${m.scale}` }}</span>
          </div>
        </div>

        <h3>怎么调用</h3>
        <div class="type-switch tabs" role="tablist">
          <button type="button" role="tab" :aria-selected="tab === 'openai'" :class="{ 'is-active': tab === 'openai' }" @click="tab = 'openai'">OpenAI 格式</button>
          <button type="button" role="tab" :aria-selected="tab === 'anthropic'" :class="{ 'is-active': tab === 'anthropic' }" @click="tab = 'anthropic'">Anthropic 格式</button>
        </div>
        <div class="code" :class="{ 'is-flash': copiedKey === `code-${tab}` }">
          <button class="icon-btn code__copy" :class="{ 'is-copied': copiedKey === `code-${tab}` }" title="复制" aria-label="复制示例" @click="copy(examples[tab], '已复制示例代码', `code-${tab}`)">
            <Transition name="morph" mode="out-in">
              <Icon v-if="copiedKey === `code-${tab}`" key="ok" name="check" :size="15" />
              <Icon v-else key="cp" name="clip" :size="15" />
            </Transition>
          </button>
          <pre>{{ examples[tab] }}</pre>
        </div>
        <p class="caption">
          支持流式输出（<code>stream: true</code>）、图片（能看图的模型）、工具调用和思考（OpenAI 的 <code>reasoning_effort</code>、Anthropic 的 <code>thinking</code>）。
          每分钟最多 60 次请求，同时最多 4 个。
        </p>
      </template>
    </div>

    <Modal :open="creating" title="新建 API Key" @close="creating = false">
      <div class="field">
        <label class="field__label" for="k-name">名字（可以不填）</label>
        <input id="k-name" v-model="newName" class="text-input" maxlength="30" placeholder="例如：我的脚本、Cherry Studio" @keydown.enter="create" />
      </div>
      <div class="modal-actions">
        <button class="btn" @click="creating = false">取消</button>
        <button class="btn btn-primary" :disabled="busy" @click="create">{{ busy ? '正在创建' : '创建' }}</button>
      </div>
    </Modal>
  </section>
</template>

<style scoped>
.api-tray__head { min-height: 40px; padding: 4px 12px 6px; }
.api-tray__head h2 { margin: 0; font-size: 14px; font-weight: 600; color: var(--color-ink); white-space: nowrap; }
.api-card { padding: 18px 20px; }
.intro { margin: 0 0 16px; }
.kv { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; padding: 10px 14px; }
.kv + .kv { border-top: 1px solid var(--color-hairline-subtle, rgba(20, 20, 19, .08)); }
.kv__k { flex-shrink: 0; width: 108px; color: var(--color-muted); font-size: 13px; white-space: nowrap; }
.kv__pill { flex: 1; min-width: 0; display: flex; justify-content: flex-end; }
.created__code { flex: 1; min-width: 0; overflow-wrap: anywhere; font-family: var(--font-mono); font-size: 12.5px; color: var(--color-ink); }
.skel { height: 120px; border-radius: 18px; }
h3 { margin: 24px 0 10px; font-size: 15px; font-weight: 500; letter-spacing: -.01em; color: var(--color-ink); }
.locked {
  display: grid; justify-items: start; gap: 12px; padding: 22px 24px;
  border: 0; border-radius: 22px; background: var(--md-surface-container-low);
}
.locked p { margin: 0; color: var(--color-text-secondary); line-height: 1.65; }
.locked__icon { display: grid; place-items: center; width: 42px; height: 42px; border-radius: 14px; background: var(--md-primary-container); color: var(--md-on-primary-container); }
.note {
  padding: 12px 16px; border: 0; border-radius: 18px;
  background: var(--md-primary-container); color: var(--md-on-primary-container); font-size: 13.5px; line-height: 1.65;
}
.note strong { color: var(--md-on-primary-container); font-weight: 600; }
.kv-group {
  border: 0; border-radius: 20px;
  background: var(--md-surface-container-low); overflow: hidden;
}
.sub-head { display: flex; align-items: center; justify-content: space-between; margin-top: 26px; margin-bottom: 6px; }
.sub-head h3 { margin: 0; }
.keys { display: grid; gap: 2px; }
.key {
  display: grid; gap: 0; padding: 12px 12px; margin: 0 -12px; border-radius: 16px;
  border-top: 1px solid var(--color-hairline-subtle, rgba(20, 20, 19, .08));
  transition: background-color 240ms var(--ease-spring), border-color 200ms ease, box-shadow 240ms var(--ease-spring), padding 260ms var(--ease-spring);
}
.key__row { display: flex; align-items: center; gap: 10px; }
.key:hover:not(.is-revealed) { background: var(--md-state-hover); }
.key:first-child { border-top: 0; }
.key.is-revealed {
  margin: 4px -12px 10px; padding: 14px 16px; border-top-color: transparent;
  background: var(--md-primary-container); box-shadow: var(--md-elev-1);
}
.key.is-revealed + .key { border-top-color: transparent; }
@media (hover: hover) {
  .key__del { opacity: 0; transition: opacity 160ms ease; }
  .key:hover .key__del, .key:focus-within .key__del { opacity: 1; }
}
.reveal { padding-top: 12px; }
.reveal__badge {
  display: inline-flex; align-items: center; margin-left: 8px; padding: 1px 8px; border-radius: 9999px;
  background: rgba(255, 255, 255, .62); font-size: 11.5px; font-weight: 600; color: var(--md-on-primary-container);
}
.icon-btn.is-copied { background: var(--md-primary-container); color: var(--md-on-primary-container); }
.code.is-flash pre { animation: api-code-flash 500ms var(--ease-spring); }
@keyframes api-code-flash { 0% { background: var(--md-primary-container); } 100% { background: var(--md-surface-container-low); } }
.key__text { flex: 1; min-width: 0; }
.key__text p { margin: 0; }
.key__name { color: var(--color-ink); font-size: 14px; font-weight: 500; overflow-wrap: anywhere; }
.key__name code { margin-left: 6px; color: var(--color-muted); font-size: 12px; font-weight: 400; }
.models {
  display: grid; border: 0;
  border-radius: 20px; background: var(--md-surface-container-low); overflow: hidden; margin-top: 8px;
}
.model {
  display: grid; grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) auto; align-items: center; gap: 12px;
  padding: 11px 16px; border-top: 1px solid var(--color-hairline-subtle, rgba(20, 20, 19, .07)); font-size: 13px;
  transition: background-color var(--motion-fast) ease;
}
.model:hover { background: var(--md-state-hover); }
.model:first-child { border-top: 0; }
.model__name { cursor: pointer; overflow-wrap: anywhere; }
.model__name:hover { color: var(--color-accent-active); }
.model__label { color: var(--color-text-secondary); overflow-wrap: anywhere; }
.model__price { color: var(--color-muted); white-space: nowrap; }
.tag { margin-left: 6px; padding: 1px 8px; border-radius: var(--radius-pill); background: var(--md-primary-container); color: var(--md-on-primary-container); font-size: 11px; font-weight: 500; white-space: nowrap; }
.tabs { max-width: 280px; margin-bottom: 10px; }
.code { position: relative; }
.code pre {
  margin: 0 0 10px; padding: 16px 48px 16px 18px; overflow-x: auto;
  border: 0; border-radius: 20px;
  background: var(--md-surface-container-low); font-family: var(--font-mono); font-size: 12.5px; line-height: 1.65;
}
.code__copy { position: absolute; top: 8px; right: 8px; background: var(--md-surface-container-lowest); border: 0; box-shadow: var(--md-elev-1); }
.created { display: flex; align-items: center; gap: 10px; padding: 10px 12px; border-radius: 14px; background: var(--md-surface-container-lowest); border: 0; }
.created code { flex: 1; min-width: 0; overflow-wrap: anywhere; font-size: 13px; }
.warn { margin: 10px 0 0; }
@media (max-width: 600px) {
  .model { grid-template-columns: minmax(0, 1fr) auto; padding: 10px 12px; }
  .model__label { display: none; }
  .kv__k { width: 88px; }
  .tabs { max-width: none; }
}
</style>
