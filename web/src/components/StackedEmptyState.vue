<script setup lang="ts">
// 三卡扇形叠放空状态插画（1:1 复刻 kokonutui/stacked-empty-state）：
// 悬停时左右背景卡向外扇形舒展，前置虚线白卡轻抬并点亮主题图标与状态点，尊重减弱动效设置。
import Icon, { type IconName } from '../Icon.vue'

withDefaults(
  defineProps<{
    title: string
    description?: string
    icon?: IconName
    tint?: 'accent' | 'sky' | 'orange' | 'violet' | 'neutral'
    compact?: boolean
  }>(),
  {
    description: '',
    icon: 'sparkle',
    tint: 'accent',
    compact: false,
  },
)
</script>

<template>
  <div class="ses" :class="{ 'is-compact': compact }">
    <div class="ses__stage" aria-hidden="true">
      <div class="ses__card ses__card--left">
        <span class="ses__bar ses__bar--w60" />
        <span class="ses__bar ses__bar--w40" />
      </div>
      <div class="ses__card ses__card--right">
        <span class="ses__bar ses__bar--w50" />
        <span class="ses__dots-row">
          <i /><i /><i />
        </span>
      </div>
      <div class="ses__card ses__card--front">
        <span class="ses__badge" :class="`is-${tint}`">
          <Icon :name="icon" :size="compact ? 15 : 17" />
        </span>
        <div class="ses__lines">
          <span class="ses__line ses__line--strong" />
          <span class="ses__line ses__line--sub" />
        </div>
        <span class="ses__avatars">
          <i class="a1" /><i class="a2" /><i class="a3" />
        </span>
      </div>
    </div>

    <h3 class="ses__title">{{ title }}</h3>
    <p v-if="description" class="ses__desc">{{ description }}</p>
    <div v-if="$slots.default" class="ses__actions">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.ses {
  display: grid;
  justify-items: center;
  text-align: center;
  padding: 36px 20px;
}
.ses.is-compact {
  padding: 20px 12px 14px;
}
.ses__stage {
  position: relative;
  width: 216px;
  height: 88px;
  margin-bottom: 14px;
}
.ses.is-compact .ses__stage {
  width: 184px;
  height: 76px;
  margin-bottom: 10px;
}
.ses__card {
  position: absolute;
  left: 50%;
  top: 50%;
  border-radius: 14px;
  transition: transform 280ms var(--ease-kokonut, cubic-bezier(.23, 1, .32, 1)), box-shadow 280ms ease;
}
.ses__card--left,
.ses__card--right {
  width: 112px;
  height: 58px;
  padding: 10px;
  display: grid;
  align-content: center;
  gap: 6px;
  background: #fafafa;
  border: 1px solid rgba(0, 0, 0, .07);
  box-shadow: 0 2px 6px rgba(0, 0, 0, .03);
}
.ses.is-compact .ses__card--left,
.ses.is-compact .ses__card--right {
  width: 96px;
  height: 50px;
  padding: 8px;
}
.ses__card--left {
  transform: translate(-84%, -46%) rotate(-7deg);
}
.ses__card--right {
  transform: translate(-16%, -46%) rotate(7deg);
}
.ses:hover .ses__card--left {
  transform: translate(-94%, -50%) rotate(-11deg);
}
.ses:hover .ses__card--right {
  transform: translate(-6%, -50%) rotate(11deg);
}
.ses__card--front {
  z-index: 2;
  width: 136px;
  height: 68px;
  padding: 10px 12px;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: 8px 9px;
  background: #ffffff;
  border: 1px dashed rgba(0, 0, 0, .16);
  box-shadow: 0 6px 18px rgba(0, 0, 0, .06), 0 0 0 1px rgba(0, 0, 0, .03);
  transform: translate(-50%, -50%);
}
.ses.is-compact .ses__card--front {
  width: 118px;
  height: 58px;
  padding: 8px 10px;
}
.ses:hover .ses__card--front {
  transform: translate(-50%, -54%);
  box-shadow: 0 10px 24px rgba(0, 0, 0, .08), 0 0 0 1px rgba(0, 0, 0, .05);
}
.ses__badge {
  display: inline-grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 10px;
}
.ses.is-compact .ses__badge {
  width: 28px;
  height: 28px;
  border-radius: 8px;
}
.ses__badge.is-accent { background: var(--md-primary-container); color: var(--md-on-primary-container); }
.ses__badge.is-sky { background: #e0f2fe; color: #0369a1; }
.ses__badge.is-orange { background: #ffedd5; color: #c2410c; }
.ses__badge.is-violet { background: #ede9fe; color: #6d28d9; }
.ses__badge.is-neutral { background: #f4f4f5; color: #52525b; }
.ses__lines {
  display: grid;
  gap: 5px;
  min-width: 0;
}
.ses__line {
  display: block;
  height: 5px;
  border-radius: 9999px;
  background: rgba(24, 24, 27, .12);
}
.ses__line--strong { width: 82%; }
.ses__line--sub { width: 54%; background: rgba(24, 24, 27, .07); }
.ses__avatars {
  grid-column: 1 / -1;
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.ses__avatars i {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 9999px;
  border: 1.5px solid #ffffff;
}
.ses__avatars .a1 { background: #5b7a4a; }
.ses__avatars .a2 { background: #38bdf8; margin-left: -4px; }
.ses__avatars .a3 { background: #fb923c; margin-left: -4px; }
.ses__bar {
  display: block;
  height: 5px;
  border-radius: 9999px;
  background: rgba(24, 24, 27, .08);
}
.ses__bar--w60 { width: 72%; }
.ses__bar--w50 { width: 62%; }
.ses__bar--w40 { width: 46%; }
.ses__dots-row {
  display: inline-flex;
  gap: 4px;
}
.ses__dots-row i {
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 9999px;
  background: rgba(24, 24, 27, .09);
}
.ses__title {
  margin: 0 0 5px;
  font-size: 16px;
  font-weight: 600;
  letter-spacing: -.015em;
  color: var(--color-ink);
}
.ses.is-compact .ses__title {
  font-size: 14px;
}
.ses__desc {
  margin: 0;
  max-width: 360px;
  font-size: 13px;
  line-height: 1.62;
  color: var(--color-muted);
}
.ses__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 14px;
}
@media (prefers-reduced-motion: reduce) {
  .ses__card { transition: none; }
}
</style>
