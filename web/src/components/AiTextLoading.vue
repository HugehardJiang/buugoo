<script setup lang="ts">
// AI 文字波浪加载态（1:1 复刻 kokonutui/ai-text-loading）：
// 逐字错峰入场与退场（blur + translateY）+ 0.07s 错峰亮度波浪 + 实时耗时显示。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    texts?: string[]
    interval?: number
    showElapsed?: boolean
    label?: string
    compact?: boolean
  }>(),
  {
    texts: () => ['正在组织语言…', '检索记忆与上下文…', '推敲回复措辞…', '马上就好…'],
    interval: 1600,
    showElapsed: true,
    label: '正在处理',
    compact: false,
  },
)

const textIndex = ref(0)
const seconds = ref(0)

const activeText = computed(() => {
  if (!props.texts.length) return ''
  return props.texts[textIndex.value % props.texts.length] ?? ''
})
const chars = computed(() => Array.from(activeText.value))

let cycleTimer: ReturnType<typeof setInterval> | undefined
let elapsedTimer: ReturnType<typeof setInterval> | undefined

function setupTimers() {
  clearInterval(cycleTimer)
  clearInterval(elapsedTimer)
  if (props.texts.length > 1) {
    cycleTimer = setInterval(() => {
      textIndex.value = (textIndex.value + 1) % props.texts.length
    }, props.interval)
  }
  if (props.showElapsed) {
    seconds.value = 0
    const started = Date.now()
    elapsedTimer = setInterval(() => {
      seconds.value = Math.floor((Date.now() - started) / 1000)
    }, 450)
  }
}

watch(() => [props.texts.join('|'), props.interval, props.showElapsed], setupTimers)
onMounted(setupTimers)
onBeforeUnmount(() => {
  clearInterval(cycleTimer)
  clearInterval(elapsedTimer)
})
</script>

<template>
  <output aria-live="polite" class="aitl" :class="{ 'is-compact': compact }">
    <span class="sr-only">{{ label }}</span>
    <span aria-hidden="true" class="aitl__stage">
      <Transition name="aitl-word" mode="out-in">
        <span :key="`${textIndex}-${activeText}`" class="aitl__word">
          <span
            v-for="(ch, i) in chars"
            :key="i"
            class="aitl__char"
            :style="{ '--char-i': i }"
          >
            <span class="aitl__wave" :style="{ animationDelay: `${i * 0.07}s` }">{{ ch }}</span>
          </span>
        </span>
      </Transition>
    </span>
    <span v-if="showElapsed" aria-hidden="true" class="aitl__sec">{{ seconds }}s</span>
  </output>
</template>

<style scoped>
.sr-only {
  position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px;
  overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; border: 0;
}
.aitl {
  display: inline-flex; align-items: baseline; gap: 10px;
  font-size: 16px; font-weight: 600; color: var(--color-ink, #18181b); letter-spacing: -.015em;
}
.aitl.is-compact { font-size: 14px; gap: 8px; }
.aitl__stage { position: relative; display: inline-flex; align-items: center; }
.aitl__word { display: inline-flex; white-space: pre; }
.aitl__char {
  display: inline-block;
  animation: aitl-letter-in 280ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)) both;
  animation-delay: calc(var(--char-i, 0) * 18ms);
}
@keyframes aitl-letter-in {
  from { opacity: 0; transform: translate3d(0, 8px, 0); filter: blur(4px); }
  to { opacity: 1; transform: translate3d(0, 0, 0); filter: blur(0); }
}
.aitl__wave {
  display: inline-block;
  animation: aitl-wave 1.6s ease-in-out infinite both;
}
@keyframes aitl-wave {
  0%, 100% { opacity: 1; }
  50% { opacity: .32; }
}
.aitl__sec {
  font-size: 12px; font-weight: 500; color: var(--color-muted, #a1a1aa);
  font-variant-numeric: tabular-nums;
}

.aitl-word-enter-active { transition: opacity 220ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)); }
.aitl-word-leave-active {
  transition: opacity 150ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)),
    transform 150ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)),
    filter 150ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1));
}
.aitl-word-enter-from { opacity: 0; }
.aitl-word-leave-to { opacity: 0; transform: translate3d(0, -6px, 0); filter: blur(3px); }

@media (prefers-reduced-motion: reduce) {
  .aitl__char, .aitl__wave { animation: none; }
  .aitl-word-enter-active, .aitl-word-leave-active { transition: opacity 120ms ease; }
  .aitl-word-leave-to { transform: none; filter: none; }
}
</style>
