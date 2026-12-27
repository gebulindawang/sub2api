<template>
  <section id="home-routing" class="wrap section-block routing" data-home-chapter tabindex="-1" aria-labelledby="routing-title">
    <h2 id="routing-title">{{ t('home.landing.routing') }}</h2>
    <p aria-live="polite">{{ t('home.landing.' + active + 'Hint') }}</p>
    <div class="network" :class="active" aria-hidden="true">
      <div class="origin">
        <div class="terminal"><Icon name="terminal" size="lg" /></div>
        <span>{{ t('home.landing.yourApp') }}</span>
      </div>
      <div :key="active" class="inbound"></div>
      <div class="gateway">
        <Icon v-if="subsite" name="globe" size="xl" />
        <img v-else src="@/assets/home/router.webp" alt="" loading="lazy" width="640" height="640" draggable="false" />
      </div>
      <div class="routes">
        <svg viewBox="0 0 300 180" preserveAspectRatio="none">
          <path v-for="(path, index) in paths" :key="path" :class="{ lit: selected === index, failed: active === 'failover' && index === 1 }" :d="path" />
          <path :key="active" class="pulse" :d="paths[selected]" pathLength="100" @animationiteration="handleRouteCycle" />
        </svg>
      </div>
      <div class="groups">
        <span
          v-for="(id, index) in ['A', 'B', 'C']"
          :key="id"
          :class="{ lit: selected === index, failed: active === 'failover' && index === 1 }"
        >{{ t('home.landing.group', { id }) }}</span>
      </div>
    </div>
    <div class="modes">
      <button v-for="mode in modes" :key="mode" :aria-pressed="active === mode" @click="selectMode(mode)">
        {{ t('home.landing.' + mode) }}
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ subsite: boolean }>()
const { t } = useI18n()
const modes = ['smart', 'session', 'failover'] as const
const active = ref<typeof modes[number]>('smart')
const smartTarget = ref(0)
const selected = computed(() => {
  if (active.value === 'failover') return 2
  if (active.value === 'session') return 1
  return smartTarget.value
})
const paths = [
  'M0 90 C152 90 142 5 300 5',
  'M0 90 H300',
  'M0 90 C152 90 142 175 300 175'
]

function selectMode(mode: typeof modes[number]) {
  active.value = mode
  if (mode === 'smart') {
    smartTarget.value = 0
  }
}

function handleRouteCycle() {
  if (active.value !== 'smart') return
  smartTarget.value = (smartTarget.value + 1) % paths.length
}
</script>

<style scoped>
.routing { text-align: center; }
.routing p { margin: 18px auto 0; color: var(--home-muted); line-height: 1.7; }
.network {
  width: min(100%, 1000px);
  margin: 52px auto 38px;
  display: grid;
  align-items: center;
  grid-template-columns: 10% 26% 28% 26% 10%;
  font-size: .93rem;
}
.origin { position: relative; }
.origin span { position: absolute; top: calc(100% + 22px); left: 50%; transform: translateX(-50%); white-space: nowrap; }
.terminal {
  display: grid;
  place-items: center;
  width: 76%;
  margin-inline: auto;
  aspect-ratio: 1;
  border-radius: 20%;
  border: 1px solid #9cfff0;
  color: white;
  background: linear-gradient(125deg, #4998a4, #061724 39%, #091b2c 78%, #3bc6b1);
  transform: perspective(160px) rotateX(22deg) rotateZ(12deg);
  box-shadow: inset 2px -5px 10px #5cdec44a, 0 5px #15535d, 0 6px #8effea, 0 16px 32px #00f0c229;
}
.terminal :deep(svg) { width: 47%; height: auto; }
.inbound { position: relative; height: 1px; background: linear-gradient(90deg, transparent, var(--home-accent)); }
.inbound::after {
  content: '';
  position: absolute;
  top: -2px;
  width: 12%;
  height: 4px;
  background: linear-gradient(90deg, transparent, var(--home-accent), transparent);
  filter: drop-shadow(0 0 5px var(--home-accent));
  animation: transmit 2.7s linear infinite;
}
.gateway { display: grid; place-items: center; aspect-ratio: 1; }
.gateway img {
  width: 145%;
  max-width: none;
  margin: -22.5%;
  mix-blend-mode: screen;
  pointer-events: none;
  user-select: none;
  -webkit-user-drag: none;
}
:global(.home-page--light .gateway img) { mix-blend-mode: multiply; filter: invert(1) hue-rotate(180deg) saturate(1.4); }
.routes, .groups { height: 65%; }
.routes svg { width: 100%; height: 100%; overflow: visible; }
.routes path { vector-effect: non-scaling-stroke; stroke: var(--home-line); stroke-width: 1.4px; fill: none; transition: stroke .35s ease; }
.routes .lit, .routes .pulse { stroke: var(--home-accent); }
.routes .failed { stroke: #e39876; stroke-dasharray: 4 7; }
.routes .pulse {
  stroke-width: 3px;
  stroke-dasharray: 6 94;
  stroke-linecap: round;
  filter: drop-shadow(0 0 5px var(--home-accent));
  animation: route 2.7s linear infinite;
}
.routing:not([data-in-view]) .inbound::after, .routing:not([data-in-view]) .pulse { animation-play-state: paused; }
.smart .pulse, .smart .inbound::after { animation-duration: 2.2s; }
.session .pulse, .session .inbound::after { animation-duration: 1.6s; }
.session .lit { filter: drop-shadow(0 0 7px var(--home-accent)); }
.groups { display: flex; flex-direction: column; justify-content: space-between; color: var(--home-muted); }
.groups span { display: flex; align-items: center; gap: 16px; line-height: 10px; white-space: nowrap; transition: color .35s ease; }
.groups span::before { content: ''; height: 10px; width: 10px; border-radius: 50%; background: var(--home-surface); border: 1px solid currentColor; transition: background-color .35s ease, box-shadow .35s ease, border-color .35s ease; }
.groups .lit { color: var(--home-accent); }
.groups .lit::before { background: currentColor; box-shadow: 0 0 14px currentColor; }
.groups .failed { color: #e39876; }
.modes { display: flex; justify-content: center; gap: clamp(18px, 5vw, 76px); }
.modes button { padding-block: 14px; border-bottom: 2px solid transparent; color: var(--home-muted); }
.modes button[aria-pressed=true] { color: var(--home-accent); border-color: currentColor; }
@keyframes transmit {
  0% { transform: translateX(0); opacity: 0; }
  10%, 44% { opacity: 1; }
  50%, 100% { transform: translateX(730%); opacity: 0; }
}
@keyframes route {
  0%, 48% { stroke-dashoffset: 6; opacity: 0; }
  51%, 96% { opacity: 1; }
  100% { stroke-dashoffset: -94; opacity: 0; }
}
@media (max-width: 700px) {
  .network { grid-template-columns: 15% 16% 33% 17% 19%; font-size: .74rem; margin: 34px 0 26px; }
  .groups, .routes { height: 82%; }
  .groups span { gap: 5px; }
  .origin span { top: calc(100% + 13px); }
  .modes { font-size: .85rem; }
}
@media (prefers-reduced-motion: reduce) {
  .inbound::after, .routes .pulse { animation: none; }
}
</style>
