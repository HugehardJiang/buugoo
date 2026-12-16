<script setup lang="ts">
// 高质感金额数字键盘（1:1 复刻 kokonutui/amount-pad）：
// 千分位逗号排布、角分占位、ResizeObserver 自动缩放字号不换行、超限横向轻抖反馈。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    modelValue: number // 单位：分
    presets?: number[] // 快捷金额（元）
    maxYuan?: number
    currency?: string
  }>(),
  {
    presets: () => [20, 50, 100, 200],
    maxYuan: 9999999,
    currency: '¥',
  },
)

const emit = defineEmits<{
  'update:modelValue': [cents: number]
  submit: []
}>()

interface CharNode {
  id: number
  char: string
}

const KEYS = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '.', '0', 'back'] as const
const MAX_WHOLE = 7

let seq = 1
const chars = ref<CharNode[]>([])
const scale = ref(1)
const shaking = ref(false)
const frameRef = ref<HTMLElement | null>(null)
const amountRef = ref<HTMLElement | null>(null)
let resizeObs: ResizeObserver | null = null
let shakeTimer: ReturnType<typeof setTimeout> | undefined

function makeChar(ch: string): CharNode {
  return { id: seq++, char: ch }
}

function centsToChars(cents: number): CharNode[] {
  if (!cents || cents <= 0) return []
  const str = cents % 100 === 0 ? String(cents / 100) : (cents / 100).toFixed(2).replace(/0$/, '')
  return [...str].map(makeChar)
}

function currentCents(): number {
  const s = chars.value.map((c) => c.char).join('')
  if (!s || s === '.') return 0
  const n = Number.parseFloat(s)
  return Number.isFinite(n) ? Math.round(n * 100) : 0
}

watch(
  () => props.modelValue,
  (v) => {
    if (v !== currentCents()) {
      chars.value = centsToChars(v)
    }
  },
  { immediate: true },
)

const glyphs = computed(() => {
  const list = chars.value
  const dotIdx = list.findIndex((c) => c.char === '.')
  const whole = dotIdx === -1 ? list : list.slice(0, dotIdx)
  const out: { key: string; char: string; kind: 'digit' | 'sep' | 'ghost' }[] = []
  whole.forEach((c, idx) => {
    const fromRight = whole.length - idx
    if (idx > 0 && fromRight % 3 === 0) {
      out.push({ key: `comma-${c.id}`, char: ',', kind: 'sep' })
    }
    out.push({ key: `d-${c.id}`, char: c.char, kind: 'digit' })
  })
  if (dotIdx !== -1) {
    const cents = list.slice(dotIdx + 1)
    out.push({ key: `d-${list[dotIdx]!.id}`, char: '.', kind: 'sep' })
    for (const c of cents) out.push({ key: `d-${c.id}`, char: c.char, kind: 'digit' })
    for (let i = cents.length; i < 2; i++) out.push({ key: `g-${i}`, char: '0', kind: 'ghost' })
  }
  return out
})

function triggerShake() {
  shaking.value = false
  clearTimeout(shakeTimer)
  requestAnimationFrame(() => {
    shaking.value = true
    shakeTimer = setTimeout(() => (shaking.value = false), 380)
  })
}

function syncUp() {
  emit('update:modelValue', currentCents())
  void nextTick(measureScale)
}

function press(key: string) {
  if (key === 'back') {
    if (!chars.value.length) return
    chars.value = chars.value.slice(0, -1)
    syncUp()
    return
  }
  const cur = chars.value
  const dotIdx = cur.findIndex((c) => c.char === '.')
  let next: CharNode[]
  if (key === '.') {
    if (dotIdx !== -1) {
      triggerShake()
      return
    }
    next = cur.length === 0 ? [makeChar('0'), makeChar('.')] : [...cur, makeChar('.')]
  } else {
    const centsFull = dotIdx !== -1 && cur.length - dotIdx > 2
    const wholeFull = dotIdx === -1 && cur.length >= MAX_WHOLE
    if (centsFull || wholeFull) {
      triggerShake()
      return
    }
    next = cur.length === 1 && cur[0]!.char === '0' ? [makeChar(key)] : [...cur, makeChar(key)]
  }
  const yuan = Number.parseFloat(next.map((c) => c.char).join('') || '0')
  if (yuan > props.maxYuan) {
    triggerShake()
    return
  }
  chars.value = next
  syncUp()
}

function applyPreset(yuan: number) {
  chars.value = centsToChars(Math.round(yuan * 100))
  syncUp()
}

function onKeyDown(e: KeyboardEvent) {
  if (e.metaKey || e.ctrlKey || e.altKey) return
  const target = e.target as HTMLElement | null
  if (target && ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)) return
  if (/^\d$/.test(e.key) || e.key === '.') {
    e.preventDefault()
    press(e.key)
  } else if (e.key === ',') {
    e.preventDefault()
    press('.')
  } else if (e.key === 'Backspace') {
    e.preventDefault()
    press('back')
  }
}

function measureScale() {
  const frame = frameRef.value
  const amt = amountRef.value
  if (!frame || !amt || !amt.scrollWidth) return
  scale.value = Math.min(1, frame.clientWidth / amt.scrollWidth)
}

onMounted(() => {
  resizeObs = new ResizeObserver(measureScale)
  if (frameRef.value) resizeObs.observe(frameRef.value)
  if (amountRef.value) resizeObs.observe(amountRef.value)
  measureScale()
})
onBeforeUnmount(() => {
  resizeObs?.disconnect()
  clearTimeout(shakeTimer)
})
</script>

<template>
  <div class="apad" @keydown="onKeyDown">
    <div ref="frameRef" class="apad__display">
      <div
        ref="amountRef"
        class="apad__amount"
        :class="{ 'is-shake': shaking }"
        :style="{ transform: `scale(${scale})` }"
      >
        <span class="apad__cur" :class="{ 'is-empty': !chars.length }">{{ currency }}</span>
        <TransitionGroup name="pad-glyph">
          <span v-if="!chars.length" key="zero" class="apad__ghost">0</span>
          <span
            v-for="g in glyphs"
            :key="g.key"
            class="apad__glyph"
            :class="`is-${g.kind}`"
          >
            {{ g.char }}
          </span>
        </TransitionGroup>
      </div>
    </div>

    <div class="apad__presets">
      <button v-for="p in presets" :key="p" type="button" class="apad__preset" @click="applyPreset(p)">
        {{ currency }}{{ p }}
      </button>
    </div>

    <div class="apad__grid">
      <button
        v-for="k in KEYS"
        :key="k"
        type="button"
        class="apad__key"
        :aria-label="k === 'back' ? '退格删除' : k === '.' ? '小数点' : k"
        @click="press(k)"
      >
        <svg v-if="k === 'back'" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M21 6H9l-6 6 6 6h12a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2z" />
          <path d="M12 9.5l5 5M17 9.5l-5 5" />
        </svg>
        <span v-else>{{ k }}</span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.apad { display: grid; gap: 10px; }
.apad__display {
  display: flex; align-items: center; justify-content: center; height: 66px; overflow: hidden;
  border-radius: 14px; background: var(--ku-tray); box-shadow: inset 0 0 0 1px var(--ku-tray-border); padding: 0 14px;
}
.apad__amount {
  display: inline-flex; align-items: baseline; white-space: nowrap; transform-origin: center;
  font-size: 40px; font-weight: 600; line-height: 1; letter-spacing: -.03em; font-variant-numeric: tabular-nums;
  transition: transform .18s var(--ease-kokonut);
}
.apad__amount.is-shake { animation: ui-error-shake .36s ease-out; }
.apad__cur { margin-right: 4px; color: var(--color-muted); transition: color .16s ease; }
.apad__cur.is-empty { color: var(--color-tertiary); }
.apad__ghost, .apad__glyph.is-ghost { color: var(--color-tertiary); }
.apad__glyph { display: inline-block; color: var(--color-ink); }
.apad__glyph.is-sep { color: var(--color-muted); }

.pad-glyph-enter-active { transition: opacity .16s var(--ease-kokonut), transform .16s var(--ease-kokonut), filter .16s ease; }
.pad-glyph-leave-active { transition: opacity .12s ease, transform .12s ease; position: absolute; }
.pad-glyph-enter-from { opacity: 0; transform: translateY(-12px); filter: blur(2px); }
.pad-glyph-leave-to { opacity: 0; transform: translateY(10px); }

.apad__presets { display: flex; justify-content: center; gap: 6px; flex-wrap: wrap; }
.apad__preset {
  height: 28px; padding: 0 11px; border-radius: 9999px; font-size: 12px; font-weight: 500; font-variant-numeric: tabular-nums;
  background: #ffffff; color: var(--color-text-secondary); box-shadow: 0 1px 2px rgba(0, 0, 0, .03), 0 0 0 1px rgba(0, 0, 0, .09);
  transition: background-color .14s ease, color .14s ease, transform .12s ease; white-space: nowrap;
}
.apad__preset:hover { background: #f4f4f5; color: var(--color-ink); }
.apad__preset:active { transform: scale(.96); }

.apad__grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 5px; }
.apad__key {
  display: inline-flex; align-items: center; justify-content: center; height: 42px; border-radius: 12px;
  font-size: 18px; font-weight: 500; font-variant-numeric: tabular-nums; color: var(--color-ink);
  background: var(--ku-tray); transition: background-color .1s ease, transform .1s ease;
}
.apad__key:hover { background: var(--md-surface-container-high); }
.apad__key:active { transform: scale(.96); background: rgba(0, 0, 0, .11); }

@media (prefers-reduced-motion: reduce) {
  .apad__amount, .pad-glyph-enter-active, .pad-glyph-leave-active { transition: none; animation: none; }
}
</style>
