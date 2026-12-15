<script setup lang="ts">
// AI 推理思考展示组件（1:1 复刻 kokonutui/ai-reasoning）：
// 四角星渐亮旋舞（Glyph）+ 思考文字渐变扫光（Shimmer）+ 思考秒数计时 + 结束 900ms 自动收叠 + 节点连线与圆锥彗星环。
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import Collapse from './Collapse.vue'

const props = defineProps<{
  text: string
  streaming?: boolean
  defaultOpen?: boolean
}>()

const gradId = useId()
const bodyId = useId()

// 挂载时即处于已完成态（历史消息）则初始收起；从流式开始则自动展开并在结束后延时 900ms 收叠。
const doneAtMount = !props.streaming
const open = ref(props.defaultOpen ?? !doneAtMount)
const seconds = ref<number | undefined>(undefined)

let startedAt: number | null = props.streaming ? performance.now() : null
let tickTimer: ReturnType<typeof setInterval> | undefined
let foldTimer: ReturnType<typeof setTimeout> | undefined

function stopTick() {
  clearInterval(tickTimer)
  tickTimer = undefined
}

watch(
  () => Boolean(props.streaming),
  (live) => {
    clearTimeout(foldTimer)
    if (live) {
      open.value = true
      startedAt ??= performance.now()
      seconds.value = 0
      stopTick()
      tickTimer = setInterval(() => {
        if (startedAt !== null) {
          seconds.value = Math.max(0, (performance.now() - startedAt) / 1000)
        }
      }, 200)
      return
    }
    stopTick()
    if (startedAt !== null) {
      seconds.value = (performance.now() - startedAt) / 1000
      startedAt = null
      foldTimer = setTimeout(() => {
        open.value = false
      }, 900)
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  stopTick()
  clearTimeout(foldTimer)
})

const blocks = computed(() => {
  const raw = props.text.trim()
  if (!raw) return []
  return raw
    .split(/\n{2,}/)
    .map((p) => p.trim())
    .filter(Boolean)
})

const secs = computed(() => (seconds.value === undefined ? undefined : Math.max(1, Math.round(seconds.value))))
const summaryLabel = computed(() => (secs.value === undefined ? '思考过程' : `已思考 ${secs.value}s`))
</script>

<template>
  <div class="reason" :data-state="streaming ? 'streaming' : 'done'">
    <button
      type="button"
      class="reason__toggle"
      :aria-controls="bodyId"
      :aria-expanded="open"
      @click="open = !open"
    >
      <!-- 四角星 Glyph：思考中呈青蓝渐变旋转呼吸 + 右上微星闪烁，完成后停驻浅灰 -->
      <span class="glyph" aria-hidden="true">
        <svg class="glyph__star" :class="{ 'is-live': streaming }" viewBox="0 0 16 16" width="15" height="15">
          <defs>
            <linearGradient :id="gradId" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stop-color="#5eead4" />
              <stop offset="55%" stop-color="#14b8a6" />
              <stop offset="100%" stop-color="#0ea5e9" />
            </linearGradient>
          </defs>
          <path
            class="glyph__base"
            d="M8 0C8.5 4.4 11.6 7.5 16 8C11.6 8.5 8.5 11.6 8 16C7.5 11.6 4.4 8.5 0 8C4.4 7.5 7.5 4.4 8 0Z"
          />
          <path
            class="glyph__tint"
            :fill="`url(#${gradId})`"
            :style="{ opacity: streaming ? 1 : 0 }"
            d="M8 0C8.5 4.4 11.6 7.5 16 8C11.6 8.5 8.5 11.6 8 16C7.5 11.6 4.4 8.5 0 8C4.4 7.5 7.5 4.4 8 0Z"
          />
        </svg>
        <svg v-if="streaming" class="glyph__twinkle" viewBox="0 0 16 16" width="6" height="6">
          <path
            fill="currentColor"
            d="M8 0C8.5 4.4 11.6 7.5 16 8C11.6 8.5 8.5 11.6 8 16C7.5 11.6 4.4 8.5 0 8C4.4 7.5 7.5 4.4 8 0Z"
          />
        </svg>
      </span>

      <Transition name="ku-swap" mode="out-in">
        <span v-if="streaming" key="live" class="reason__label is-live">
          <span class="shimmer-text">正在思考</span>
        </span>
        <span v-else key="done" class="reason__label">{{ summaryLabel }}</span>
      </Transition>

      <span v-if="streaming && seconds !== undefined" class="reason__sec">{{ Math.floor(seconds) }}s</span>

      <svg v-if="!streaming" class="reason__chev" :class="{ 'is-open': open }" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
        <path d="M6 3.5L10.5 8L6 12.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
    </button>

    <Collapse :open="open">
      <ol :id="bodyId" class="reason__steps">
        <li
          v-for="(block, i) in blocks"
          :key="i"
          class="reason__step"
          :class="{ 'is-live': streaming && i === blocks.length - 1 }"
        >
          <span v-if="i < blocks.length - 1" class="reason__line" aria-hidden="true" />
          <span class="reason__node" aria-hidden="true">
            <span v-if="streaming && i === blocks.length - 1" class="reason__orbit" />
            <span class="reason__dot" />
          </span>
          <p class="reason__text">{{ block }}</p>
        </li>
      </ol>
    </Collapse>
  </div>
</template>

<style scoped>
.reason { max-width: min(680px, 100%); margin-bottom: 10px; }
.reason__toggle {
  display: inline-flex; align-items: center; gap: 7px; max-width: 100%; height: 28px; padding: 0 8px 0 2px;
  border-radius: 8px; font-size: 13px; text-align: left; white-space: nowrap;
  transition: background-color 150ms ease, color 150ms ease;
}
.reason__toggle:hover { background: rgba(0, 0, 0, .035); }
.glyph { position: relative; display: inline-flex; align-items: center; justify-content: center; width: 20px; height: 20px; flex-shrink: 0; }
.glyph__star.is-live { animation: glyph-turn 1.15s cubic-bezier(.65, 0, .35, 1) infinite; }
@keyframes glyph-turn {
  0% { transform: rotate(0deg) scale(1); }
  35% { transform: rotate(45deg) scale(.8); }
  70%, 100% { transform: rotate(90deg) scale(1); }
}
.glyph__base { fill: #a1a1aa; }
.glyph__tint { transition: opacity 300ms ease; }
.glyph__twinkle {
  position: absolute; top: 0; right: 0; color: #38bdf8;
  animation: glyph-wink 1.15s ease-in-out 350ms infinite;
}
@keyframes glyph-wink {
  0%, 100% { opacity: 0; transform: scale(.4); }
  50% { opacity: 1; transform: scale(1); }
}

.reason__label { font-weight: 500; color: #52525b; transition: color 150ms ease; }
.reason__toggle:hover .reason__label { color: #18181b; }
.reason__label.is-live { color: #18181b; }
.shimmer-text {
  background: linear-gradient(90deg, #18181b 38%, #14b8a6 50%, #18181b 62%);
  background-size: 250% 100%; background-clip: text; -webkit-background-clip: text;
  color: transparent; animation: reason-shimmer 1.6s linear infinite;
}
@keyframes reason-shimmer {
  0% { background-position: 100% 0; }
  100% { background-position: 0% 0; }
}
.reason__sec { font-family: var(--font-mono); font-size: 11.5px; color: #a1a1aa; font-variant-numeric: tabular-nums; }
.reason__chev { color: #a1a1aa; transition: transform 200ms var(--ease-kokonut); }
.reason__chev.is-open { transform: rotate(90deg); }

.reason__steps { margin: 6px 0 2px; padding: 0; list-style: none; }
.reason__step { position: relative; display: flex; gap: 12px; padding-bottom: 12px; }
.reason__step:last-child { padding-bottom: 2px; }
.reason__line {
  position: absolute; top: 22px; bottom: 0; left: 9.5px; width: 1px; transform-origin: top center;
  background: linear-gradient(to bottom, #e4e4e7, rgba(228, 228, 231, .35));
}
.reason__node {
  position: relative; display: flex; align-items: center; justify-content: center;
  width: 20px; height: 22px; flex-shrink: 0;
}
.reason__orbit {
  position: absolute; top: 50%; left: 50%; width: 18px; height: 18px; margin: -9px 0 0 -9px;
  border-radius: 50%;
  background: conic-gradient(from 0deg, transparent 0deg, rgba(45, 212, 191, .16) 120deg, #14b8a6 330deg, transparent 331deg);
  -webkit-mask: radial-gradient(circle, transparent 7px, #000 7.5px);
  mask: radial-gradient(circle, transparent 7px, #000 7.5px);
  animation: reason-orbit .9s linear infinite;
}
@keyframes reason-orbit { to { transform: rotate(360deg); } }
.reason__dot {
  position: relative; width: 7px; height: 7px; border-radius: 50%; background: #d4d4d8;
  transition: background-color 300ms ease;
}
.reason__step.is-live .reason__dot { background: #14b8a6; }
.reason__text {
  margin: 0; flex: 1; min-width: 0; font-size: 13.5px; line-height: 22px; color: #71717a;
  white-space: pre-wrap; word-break: break-word; transition: color 400ms ease;
}
.reason__step.is-live .reason__text { color: #3f3f46; }

@media (prefers-reduced-motion: reduce) {
  .glyph__star.is-live, .glyph__twinkle, .reason__orbit, .shimmer-text { animation: none; }
  .shimmer-text { background: none; color: #18181b; }
  .reason__chev { transition: none; }
}
</style>
