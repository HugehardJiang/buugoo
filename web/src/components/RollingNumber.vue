<script setup lang="ts">
// 零手工维护的丝滑按位滚动数字组件：基于 @number-flow/vue，自动处理进退位宽度补间与方向感知滚动。
import NumberFlow, { type Format } from '@number-flow/vue'
import { computed } from 'vue'

const props = defineProps<{
  value: number | string
  format?: Format
  prefix?: string
  suffix?: string
}>()

const transformTiming: EffectTiming = { duration: 400, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' }
const spinTiming: EffectTiming = { duration: 420, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' }
const opacityTiming: EffectTiming = { duration: 200, easing: 'ease-out' }

const numericValue = computed(() => {
  if (typeof props.value === 'number') {
    return Number.isFinite(props.value) ? props.value : null
  }
  const trimmed = String(props.value ?? '').trim()
  if (!trimmed || !/^-?\d+(\.\d+)?$/.test(trimmed)) return null
  const parsed = Number(trimmed)
  return Number.isFinite(parsed) ? parsed : null
})
</script>

<template>
  <NumberFlow
    v-if="numericValue !== null"
    class="rn-flow"
    :value="numericValue"
    :format="format"
    :prefix="prefix"
    :suffix="suffix"
    :transform-timing="transformTiming"
    :spin-timing="spinTiming"
    :opacity-timing="opacityTiming"
    :respect-motion-preference="true"
  />
  <span v-else class="rn-fallback">{{ prefix }}{{ value }}{{ suffix }}</span>
</template>

<style scoped>
.rn-flow,
.rn-fallback {
  display: inline-block;
  font-variant-numeric: tabular-nums;
  vertical-align: baseline;
}
</style>
