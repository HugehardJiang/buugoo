<script setup lang="ts">
// 思考等级磁吸滑轨（1:1 复刻 kokonutui/ai-model-selector EffortTrack）：
// 纯白胶囊滑块通过 GPU translate 平滑滑行，拖拽时实时吸附到对应档位，支持方向键 / Home / End，下方柔焦切换说明。
import { computed, ref, watch } from 'vue'
import EffortGlyph from './EffortGlyph.vue'

export interface ThinkingStop {
  v: string
  l: string
  d?: string
}

const props = defineProps<{ stops: ThinkingStop[]; modelValue: string; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [v: string] }>()

const track = ref<HTMLElement | null>(null)
const dragging = ref(false)
const hoverIndex = ref<number | null>(null)

// picked 暂存刚选中的档位，避免异步保存到后端返回前滑块回弹再跳动。
const picked = ref<string | null>(null)
let pickTimer: ReturnType<typeof setTimeout> | undefined
watch(
  () => props.modelValue,
  () => {
    picked.value = null
    clearTimeout(pickTimer)
  },
)
const value = computed(() => picked.value ?? props.modelValue)
const index = computed(() => Math.max(0, props.stops.findIndex((s) => s.v === value.value)))
const shown = computed(() => (dragging.value && hoverIndex.value !== null ? hoverIndex.value : index.value))
const current = computed(() => props.stops[shown.value])
const count = computed(() => Math.max(1, props.stops.length))

function indexAt(clientX: number) {
  const el = track.value
  if (!el) return index.value
  const rect = el.getBoundingClientRect()
  if (rect.width <= 0) return index.value
  const share = (clientX - rect.left) / rect.width
  return Math.min(count.value - 1, Math.max(0, Math.floor(share * count.value)))
}

function choose(i: number) {
  const s = props.stops[Math.min(count.value - 1, Math.max(0, i))]
  if (!s || s.v === value.value) return
  picked.value = s.v
  clearTimeout(pickTimer)
  pickTimer = setTimeout(() => (picked.value = null), 4000)
  emit('update:modelValue', s.v)
}

function onDown(e: PointerEvent) {
  if (props.disabled || e.button !== 0) return
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  ;(e.currentTarget as HTMLElement).focus({ preventScroll: true })
  dragging.value = true
  const next = indexAt(e.clientX)
  hoverIndex.value = next
  choose(next)
}
function onMove(e: PointerEvent) {
  if (!dragging.value) return
  const next = indexAt(e.clientX)
  if (next !== shown.value) {
    hoverIndex.value = next
    choose(next)
  }
}
function onUp() {
  dragging.value = false
  hoverIndex.value = null
}

function onKey(e: KeyboardEvent) {
  if (props.disabled) return
  const map: Record<string, number> = {
    ArrowLeft: index.value - 1,
    ArrowDown: index.value - 1,
    ArrowRight: index.value + 1,
    ArrowUp: index.value + 1,
    Home: 0,
    End: count.value - 1,
  }
  if (!(e.key in map)) return
  e.preventDefault()
  choose(map[e.key])
}
</script>

<template>
  <div class="et" :class="{ 'is-dragging': dragging, 'is-disabled': disabled }">
    <div class="et__head">
      <span class="et__label">
        <EffortGlyph :count="count" :level="shown" />
        <strong>{{ current?.l }}</strong>
      </span>
      <span class="et__hint">← → 方向键调节</span>
    </div>

    <div
      class="et__outer"
      role="slider"
      tabindex="0"
      aria-label="思考等级"
      :aria-valuemin="0"
      :aria-valuemax="count - 1"
      :aria-valuenow="shown"
      :aria-valuetext="current?.l"
      :aria-disabled="disabled || undefined"
      @pointerdown="onDown"
      @pointermove="onMove"
      @pointerup="onUp"
      @pointercancel="onUp"
      @lostpointercapture="onUp"
      @keydown="onKey"
    >
      <div ref="track" class="et__inner">
        <span
          aria-hidden="true"
          class="et__thumb"
          :style="{
            width: `${100 / count}%`,
            transform: `translate3d(${shown * 100}%, 0, 0)`,
          }"
        />
        <span
          v-for="(s, i) in stops"
          :key="s.v"
          aria-hidden="true"
          class="et__stop"
          :class="{ 'is-active': i === shown }"
        >
          {{ s.l }}
        </span>
      </div>
    </div>

    <div v-if="stops.some((s) => s.d)" class="et__desc-wrap">
      <Transition name="ku-swap" mode="out-in">
        <p v-if="current?.d" :key="current.v" class="et__desc">{{ current.d }}</p>
      </Transition>
    </div>
  </div>
</template>

<style scoped>
.et { user-select: none; -webkit-user-select: none; }
.et.is-disabled { opacity: .48; pointer-events: none; }
.et__head {
  display: flex; align-items: baseline; justify-content: space-between; gap: 8px;
  margin-bottom: 8px;
}
.et__label { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: #18181b; }
.et__label strong { font-weight: 600; }
.et__hint { font-size: 11px; color: #a1a1aa; }
@media (hover: none) { .et__hint { display: none; } }

.et__outer {
  height: 32px; padding: 2px; border-radius: 9999px; background: #f4f4f5;
  cursor: pointer; touch-action: none; outline: none;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, .05);
}
.et__outer:focus-visible { box-shadow: 0 0 0 2px rgba(91, 122, 74, .36), inset 0 0 0 1px rgba(0, 0, 0, .06); }
.et__inner { position: relative; display: flex; height: 100%; }
.et__thumb {
  position: absolute; top: 0; bottom: 0; left: 0; border-radius: 9999px; background: #ffffff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .08), 0 0 0 1px rgba(0, 0, 0, .06);
  transition: transform 250ms var(--ease-kokonut), width 250ms var(--ease-kokonut);
  pointer-events: none;
}
.is-dragging .et__thumb { transition-duration: 150ms; }
.et__stop {
  position: relative; z-index: 1; flex: 1; display: flex; align-items: center; justify-content: center;
  font-size: 12px; font-weight: 450; color: #71717a; white-space: nowrap;
  transition: color 150ms ease, font-weight 150ms ease;
}
.et__stop.is-active { color: #18181b; font-weight: 600; }

.et__desc-wrap { position: relative; min-height: 20px; margin-top: 8px; }
.et__desc { margin: 0; font-size: 12px; line-height: 1.48; color: #71717a; }
@media (prefers-reduced-motion: reduce) {
  .et__thumb, .et__stop { transition: none; }
}
</style>
