<script setup lang="ts">
// 零依赖滚动数字展示组件：等宽数字配合纵向弹性滑轨，让计数与字数切换像精密机械滚轮般顺滑。
import { computed } from 'vue'

const props = defineProps<{
  value: number | string
}>()

const DIGITS = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9]

const parts = computed(() => {
  const str = String(props.value ?? '')
  return Array.from(str).map((ch, idx, arr) => {
    const code = ch.charCodeAt(0)
    const isDigit = code >= 48 && code <= 57
    // 以右对齐位权生成 key，保证位数增加/减少时已有个位/十位平滑滚动而非整体重置。
    const revIdx = arr.length - 1 - idx
    return {
      key: isDigit ? `d-${revIdx}` : `s-${revIdx}-${ch}`,
      ch,
      digit: isDigit ? code - 48 : -1,
    }
  })
})
</script>

<template>
  <span class="rn" :aria-label="String(value)">
    <template v-for="p in parts" :key="p.key">
      <span v-if="p.digit >= 0" class="rn__col" aria-hidden="true">
        <span class="rn__track" :style="{ transform: `translate3d(0, -${p.digit * 10}%, 0)` }">
          <span v-for="d in DIGITS" :key="d" class="rn__digit">{{ d }}</span>
        </span>
      </span>
      <span v-else class="rn__char" aria-hidden="true">{{ p.ch }}</span>
    </template>
  </span>
</template>

<style scoped>
.rn {
  display: inline-flex;
  align-items: center;
  font-variant-numeric: tabular-nums;
  line-height: 1.15em;
  vertical-align: -0.15em;
}
.rn__col {
  display: inline-block;
  height: 1.15em;
  overflow: hidden;
  -webkit-mask-image: linear-gradient(to bottom, transparent 0%, #000 8%, #000 92%, transparent 100%);
  mask-image: linear-gradient(to bottom, transparent 0%, #000 8%, #000 92%, transparent 100%);
}
.rn__track {
  display: flex;
  flex-direction: column;
  transition: transform 380ms var(--ease-spring, cubic-bezier(.22, 1, .36, 1));
  will-change: transform;
}
.rn__digit,
.rn__char {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 1.15em;
  line-height: 1.15em;
}
@media (prefers-reduced-motion: reduce) {
  .rn__track {
    transition: none;
  }
}
</style>
