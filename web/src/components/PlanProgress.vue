<script setup lang="ts">
// 分段流光进度条（1:1 复刻 kokonutui/ai-plan Segments + Sweep）：
// 多段药丸按总进度逐段 clip-path 填充；进行中叠加倾斜高光扫掠，完成后转为全绿稳定态。
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    percent: number
    active?: boolean
    done?: boolean
    segments?: number
  }>(),
  {
    active: false,
    done: false,
    segments: 5,
  },
)

const segmentFills = computed(() => {
  const n = Math.max(2, props.segments)
  const clamped = props.done ? 100 : Math.min(100, Math.max(0, props.percent))
  const perSeg = 100 / n
  return Array.from({ length: n }, (_, i) => {
    const start = i * perSeg
    const ratio = Math.min(1, Math.max(0, (clamped - start) / perSeg))
    // 队列或刚启动 0% 时，首段给一个最小可见锚点便于感知流光
    const effective = props.active && !props.done && i === 0 && ratio < 0.14 ? 0.14 : ratio
    return { idx: i, ratio: effective }
  })
})
</script>

<template>
  <div class="pp" :class="{ 'is-active': active, 'is-done': done }" role="progressbar" :aria-valuenow="Math.round(done ? 100 : percent)" aria-valuemin="0" aria-valuemax="100">
    <div v-for="seg in segmentFills" :key="seg.idx" class="pp__seg">
      <div
        class="pp__fill"
        :style="{ clipPath: `inset(0 ${(1 - seg.ratio) * 100}% 0 0 round 9999px)` }"
      >
        <span v-if="active && !done && seg.ratio > 0" class="pp__sweep" aria-hidden="true" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.pp {
  display: grid;
  grid-template-columns: repeat(v-bind(segments), minmax(0, 1fr));
  gap: 4px;
  height: 6px;
}
.pp__seg {
  position: relative;
  overflow: hidden;
  border-radius: 9999px;
  background: rgba(24, 24, 27, .07);
}
.pp__fill {
  position: absolute;
  inset: 0;
  border-radius: 9999px;
  background: linear-gradient(90deg, #fb923c, #f43f5e);
  transition: clip-path 480ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)), background 320ms ease;
}
.pp.is-done .pp__fill {
  background: linear-gradient(90deg, #6e915b, #5b7a4a);
}
.pp__sweep {
  position: absolute;
  inset: 0;
  background: linear-gradient(90deg, transparent 0%, rgba(255, 255, 255, .58) 50%, transparent 100%);
  animation: pp-sweep 1.35s ease-in-out infinite;
}
@keyframes pp-sweep {
  0% { transform: translateX(-120%); }
  100% { transform: translateX(120%); }
}
@media (prefers-reduced-motion: reduce) {
  .pp__fill { transition: none; }
  .pp__sweep { animation: none; opacity: 0; }
}
</style>
