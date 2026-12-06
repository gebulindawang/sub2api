<script setup lang="ts">
import { onMounted, onUnmounted, ref, useId } from 'vue'

const art = ref<SVGSVGElement | null>(null)
const id = useId()
const part = (name: string) => id + '-' + name
const paint = (name: string) => 'url(#' + part(name) + ')'

// The filled ribbons establish the silhouette. Their filaments also guide the particles.
const ribbons = [
  {
    shape: 'M 454 -44 C 659 36 698 168 807 250 C 895 317 1018 314 1117 443 C 1016 339 904 355 778 279 C 650 202 638 67 454 -44 Z',
    edge: 'M 454 -44 C 638 67 650 202 778 279 C 904 355 1016 339 1117 443',
    filament: 'M 551 -30 C 682 49 704 192 811 264 C 906 328 1029 336 1117 443',
    opacity: .64
  },
  {
    shape: 'M 263 665 C 489 610 578 399 782 389 C 941 380 972 437 1120 456 C 984 468 917 410 793 416 C 584 427 516 634 263 665 Z',
    edge: 'M 263 665 C 516 634 584 427 793 416 C 917 410 984 468 1120 456',
    filament: 'M 329 649 C 543 583 604 399 786 402 C 927 405 978 451 1120 456',
    opacity: .85
  },
  {
    shape: 'M 399 666 C 607 554 701 554 839 559 C 965 564 1052 526 1120 462 C 1054 543 952 591 831 586 C 680 580 584 601 399 666 Z',
    edge: 'M 399 666 C 584 601 680 580 831 586 C 952 591 1054 543 1120 462',
    filament: 'M 452 641 C 631 566 729 567 838 571 C 960 574 1055 532 1120 462',
    opacity: .9
  },
  {
    shape: 'M 1498 -34 C 1324 -12 1238 84 1203 223 C 1180 312 1162 391 1116 451 C 1179 403 1201 331 1228 228 C 1264 92 1356 36 1498 -34 Z',
    edge: 'M 1498 -34 C 1356 36 1264 92 1228 228 C 1201 331 1179 403 1116 451',
    filament: 'M 1460 -11 C 1340 37 1250 102 1216 226 C 1192 322 1176 395 1116 451',
    opacity: .78
  },
  {
    shape: 'M 1476 204 C 1358 208 1291 234 1239 295 C 1196 345 1181 410 1120 453 C 1189 427 1226 371 1268 327 C 1326 267 1374 258 1476 243 Z',
    edge: 'M 1476 243 C 1374 258 1326 267 1268 327 C 1226 371 1189 427 1120 453',
    filament: 'M 1470 225 C 1356 232 1306 258 1252 311 C 1208 358 1191 412 1120 453',
    opacity: .75
  },
  {
    shape: 'M 1120 466 C 1228 476 1272 520 1331 558 C 1373 585 1437 595 1494 612 L 1494 634 C 1419 616 1363 619 1310 591 C 1234 550 1208 497 1120 466 Z',
    edge: 'M 1120 466 C 1208 497 1234 550 1310 591 C 1363 619 1419 616 1494 634',
    filament: 'M 1494 625 C 1421 606 1369 608 1320 574 C 1266 536 1225 486 1120 466',
    opacity: .58
  }
]

const aperture = 'M 1042 642 V 396 C 1042 341 1074 300 1114 300 C 1151 300 1170 335 1170 381 V 642 Z'
const portal = 'M 916 648 C 970 631 998 595 998 528 V 397 C 998 303 1051 239 1115 236 C 1177 232 1213 284 1217 361 L 1225 500 C 1230 568 1258 617 1332 648 L 1219 648 C 1179 615 1170 567 1170 508 V 381 C 1170 335 1151 300 1114 300 C 1074 300 1042 341 1042 396 V 536 C 1041 592 1020 626 983 648 Z'

const particles = ribbons.flatMap((ribbon, index) =>
  Array.from({ length: 5 }, (_, i) => ({
    path: ribbon.filament,
    radius: [1.05, .62, 1.55, .82, 1.2][i],
    duration: 20 + (index * 3 + i * 4) % 15,
    phase: (index * 2 + i * 6) % 20,
    tint: i % 3 === 0 ? '#daffff' : '#73d8ff'
  }))
)

// Fixed coordinates keep the constellation stable across mounts and viewport changes.
const specks = Array.from({ length: 55 }, (_, i) => ({
  x: 530 + (i * 151.527 + i * i * .37) % 908,
  y: 35 + (i * 97.341 + i * i * .11) % 568,
  r: .35 + (i % 6) * .17,
  opacity: .13 + (i % 7) * .072
}))

let stopObserving: (() => void) | undefined

onMounted(() => {
  const svg = art.value
  if (!svg || typeof svg.pauseAnimations !== 'function') return

  const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
  let visible = true
  const syncMotion = () => {
    if (motion.matches || document.hidden || !visible) svg.pauseAnimations()
    else svg.unpauseAnimations()
  }
  const observer = typeof IntersectionObserver === 'undefined' ? undefined : new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting
    syncMotion()
  })

  syncMotion()
  observer?.observe(svg)
  motion.addEventListener('change', syncMotion)
  document.addEventListener('visibilitychange', syncMotion)
  stopObserving = () => {
    observer?.disconnect()
    motion.removeEventListener('change', syncMotion)
    document.removeEventListener('visibilitychange', syncMotion)
  }
})

onUnmounted(() => stopObserving?.())
</script>

<template>
  <div class="gateway-art" aria-hidden="true">
    <svg
      ref="art"
      class="gateway-art__scene"
      data-testid="home-gateway-scene"
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 1440 850"
      preserveAspectRatio="xMaxYMid slice"
      focusable="false"
    >
      <defs>
        <radialGradient :id="part('sky')" cx="79%" cy="55%" r="72%" gradientTransform="matrix(1 0 0 .87 0 .06)">
          <stop stop-color="#143d57" />
          <stop offset=".28" stop-color="#0b2437" />
          <stop offset=".62" stop-color="#091521" />
          <stop offset="1" stop-color="#080e18" />
        </radialGradient>
        <radialGradient :id="part('halo')">
          <stop stop-color="#65d9ff" stop-opacity=".7" />
          <stop offset=".25" stop-color="#209ff1" stop-opacity=".34" />
          <stop offset=".66" stop-color="#10588f" stop-opacity=".14" />
          <stop offset="1" stop-color="#0c46a6" stop-opacity="0" />
        </radialGradient>
        <radialGradient :id="part('contact')">
          <stop stop-color="#d2ffff" stop-opacity=".95" />
          <stop offset=".15" stop-color="#66e9ff" stop-opacity=".74" />
          <stop offset=".49" stop-color="#249fe6" stop-opacity=".27" />
          <stop offset="1" stop-color="#169cfc" stop-opacity="0" />
        </radialGradient>
        <linearGradient :id="part('floor')" x2="0" y2="1">
          <stop stop-color="#0e283d" />
          <stop offset=".26" stop-color="#0a1a2a" />
          <stop offset="1" stop-color="#080e18" />
        </linearGradient>
        <linearGradient :id="part('glass')" gradientUnits="userSpaceOnUse" x1="1022" y1="454" x2="1178" y2="464">
          <stop stop-color="#081c35" />
          <stop offset=".18" stop-color="#154a70" />
          <stop offset=".44" stop-color="#42b9e7" />
          <stop offset=".66" stop-color="#c8ffff" />
          <stop offset=".79" stop-color="#72e4f9" />
          <stop offset="1" stop-color="#377ca1" />
        </linearGradient>
        <linearGradient :id="part('glass-light')" x1="0" y1="0" x2="0" y2="1">
          <stop stop-color="#071626" stop-opacity=".62" />
          <stop offset=".55" stop-color="#65e2ff" stop-opacity=".08" />
          <stop offset="1" stop-color="#c6ffff" stop-opacity=".75" />
        </linearGradient>
        <linearGradient :id="part('metal')" gradientUnits="userSpaceOnUse" x1="949" y1="323" x2="1291" y2="469">
          <stop stop-color="#0d1f32" />
          <stop offset=".22" stop-color="#21455f" />
          <stop offset=".44" stop-color="#102639" />
          <stop offset=".55" stop-color="#477287" />
          <stop offset=".615" stop-color="#8ab4c4" />
          <stop offset=".657" stop-color="#234357" />
          <stop offset=".76" stop-color="#0a111e" />
          <stop offset=".93" stop-color="#19374d" />
          <stop offset="1" stop-color="#325d75" />
        </linearGradient>
        <linearGradient :id="part('metal-edge')" gradientUnits="userSpaceOnUse" x1="1044" y1="240" x2="1256" y2="653">
          <stop stop-color="#255471" stop-opacity=".1" />
          <stop offset=".27" stop-color="#9ed9f2" stop-opacity=".8" />
          <stop offset=".45" stop-color="#91bdca" stop-opacity=".13" />
          <stop offset=".63" stop-color="#497d96" stop-opacity=".24" />
          <stop offset="1" stop-color="#91e2fa" stop-opacity=".72" />
        </linearGradient>
        <linearGradient :id="part('ribbon')" gradientUnits="userSpaceOnUse" x1="520" y1="211" x2="1370" y2="592">
          <stop stop-color="#178bc0" stop-opacity=".05" />
          <stop offset=".32" stop-color="#1e7aa9" stop-opacity=".18" />
          <stop offset=".56" stop-color="#26acd4" stop-opacity=".24" />
          <stop offset=".7" stop-color="#3bbeef" stop-opacity=".5" />
          <stop offset=".88" stop-color="#247da5" stop-opacity=".2" />
          <stop offset="1" stop-color="#5bcaf8" stop-opacity=".27" />
        </linearGradient>
        <linearGradient :id="part('filament')" gradientUnits="userSpaceOnUse" x1="467" y1="454" x2="1464" y2="454">
          <stop stop-color="#3986bc" stop-opacity="0" />
          <stop offset=".27" stop-color="#429bcc" stop-opacity=".28" />
          <stop offset=".53" stop-color="#42c6f8" stop-opacity=".72" />
          <stop offset=".66" stop-color="#c3ffff" />
          <stop offset=".78" stop-color="#41bdea" stop-opacity=".45" />
          <stop offset=".96" stop-color="#7cd4ff" stop-opacity=".76" />
          <stop offset="1" stop-color="#3c9bd3" stop-opacity=".2" />
        </linearGradient>
        <linearGradient :id="part('reflection-fade')" gradientUnits="userSpaceOnUse" x1="0" y1="642" x2="0" y2="850">
          <stop stop-color="white" stop-opacity=".76" />
          <stop offset=".26" stop-color="white" stop-opacity=".34" />
          <stop offset="1" stop-color="white" stop-opacity="0" />
        </linearGradient>
        <mask :id="part('reflection-mask')" maskUnits="userSpaceOnUse" x="0" y="642" width="1440" height="208">
          <rect y="642" width="1440" height="208" :fill="paint('reflection-fade')" />
        </mask>
        <filter :id="part('glow')" x="-.18" y="-.2" width="1.36" height="1.4">
          <feGaussianBlur stdDeviation="5" />
        </filter>
        <filter :id="part('reflection-blur')" x="-.1" y="-.12" width="1.2" height="1.24">
          <feGaussianBlur stdDeviation="5 2" />
        </filter>
      </defs>

      <rect width="1440" height="850" :fill="paint('sky')" />
      <ellipse cx="1140" cy="407" rx="329" ry="354" :fill="paint('halo')" opacity=".55" />
      <ellipse cx="1290" cy="214" rx="247" ry="274" :fill="paint('halo')" opacity=".18" />
      <circle v-for="(dot, index) in specks" :key="index" :cx="dot.x" :cy="dot.y" :r="dot.r" :opacity="dot.opacity" fill="#8cddff" />

      <path d="M 0 650 Q 720 633 1440 643 V 850 H 0 Z" :fill="paint('floor')" />
      <ellipse cx="1119" cy="650" rx="389" ry="54" :fill="paint('contact')" opacity=".63" />
      <ellipse cx="1120" cy="711" rx="250" ry="151" :fill="paint('halo')" opacity=".58" />
      <g :mask="paint('reflection-mask')">
        <g transform="translate(0 1288) scale(1 -1)" :filter="paint('reflection-blur')">
          <use :href="'#' + part('gateway')" />
          <path v-for="ribbon in ribbons" :key="ribbon.edge" :d="ribbon.edge" :stroke="paint('filament')" stroke-width="1.8" fill="none" />
        </g>
        <g fill="none" :stroke="paint('filament')">
          <path d="M 724 660 Q 1015 655 1380 664 M 922 686 Q 1077 682 1340 690 M 721 720 Q 1072 714 1440 723 M 882 768 Q 1076 780 1340 770" opacity=".42" />
          <path d="M 957 696 L 1095 695 M 1111 703 L 1223 703 M 1045 744 L 1309 745 M 1007 798 L 1187 796" opacity=".23" />
        </g>
      </g>

      <!-- Glass ribbons behind the structure. -->
      <g v-for="ribbon in ribbons" :key="ribbon.shape" :opacity="ribbon.opacity">
        <path :d="ribbon.shape" :fill="paint('ribbon')" />
        <path :d="ribbon.edge" :stroke="paint('filament')" stroke-width="4" :filter="paint('glow')" fill="none" />
        <path :d="ribbon.edge" :stroke="paint('filament')" stroke-width="1.35" fill="none" />
        <path :d="ribbon.filament" :stroke="paint('filament')" stroke-width=".65" opacity=".62" fill="none" />
      </g>

      <!-- The portal is shared with the reflected copy above. -->
      <g :id="part('gateway')">
        <path :d="aperture" fill="#3bcaff" opacity=".62" :filter="paint('glow')" />
        <path :d="aperture" :fill="paint('glass')" />
        <path :d="aperture" :fill="paint('glass-light')" />
        <path d="M 1058 643 V 409 C 1058 355 1083 316 1114 316 C 1146 316 1158 350 1158 392 V 642 M 1073 643 V 416 C 1073 376 1091 344 1115 342 C 1134 342 1143 367 1143 402 V 642" fill="none" stroke="#c6f4ff" stroke-width="1.1" opacity=".37" />
        <path d="M 946 647 C 1000 619 1016 582 1016 518 V 397 C 1016 321 1061 241 1123 226 C 1185 210 1234 279 1237 359 L 1247 501 Q 1253 597 1366 650 H 1293 Q 1216 622 1203 530 L 1190 394 Q 1187 282 1116 266 Q 1033 287 1030 401 V 528 Q 1025 610 971 647 Z" fill="#0a1828" :stroke="paint('metal-edge')" stroke-width="1.2" />
        <path :d="portal" :fill="paint('metal')" :stroke="paint('metal-edge')" stroke-width="1.6" />
        <path d="M 956 646 C 1001 623 1025 587 1025 531 V 399 C 1025 327 1063 275 1114 271 C 1164 267 1194 312 1196 381 L 1202 502 C 1204 576 1233 620 1290 647" fill="none" :stroke="paint('metal-edge')" stroke-width="1.85" opacity=".8" />
        <path d="M 937 647 Q 1007 615 1007 531 V 397 C 1007 309 1058 248 1117 246 C 1171 244 1206 292 1209 362 L 1217 496 Q 1222 601 1320 647" fill="none" stroke="#75a3ba" stroke-opacity=".32" stroke-width=".8" />
        <path d="M 981 647 C 1021 624 1040 589 1040 535 V 397 C 1040 342 1072 300 1114 299 C 1152 298 1172 334 1172 382 L 1175 511 C 1175 573 1186 621 1224 648" fill="none" stroke="#a3e8fc" stroke-width="1.3" stroke-opacity=".7" />
      </g>

      <!-- A few front filaments converge on the opening. -->
      <g fill="none" :stroke="paint('filament')">
        <path d="M 723 426 C 888 373 982 480 1119 455 M 747 603 C 914 592 1043 536 1119 460 M 1267 299 C 1217 359 1192 418 1119 456" stroke-width="1.3" opacity=".62" />
        <path d="M 595 621 C 750 547 943 613 1119 458 M 826 284 C 932 342 1055 344 1119 454" stroke-width=".7" opacity=".57" />
      </g>
      <ellipse cx="1119" cy="455" rx="171" ry="97" :fill="paint('contact')" opacity=".73" />
      <ellipse cx="1111" cy="643" rx="168" ry="20" :fill="paint('contact')" opacity=".82" />
      <ellipse cx="1112" cy="645" rx="66" ry="4" :fill="paint('contact')" />

      <g class="gateway-art__particles">
        <g v-for="(particle, index) in particles" :key="index" :fill="particle.tint">
          <circle :r="particle.radius * 3.4" opacity=".11" />
          <circle :r="particle.radius" opacity=".9" />
          <animateMotion :path="particle.path" :dur="particle.duration + 's'" :begin="'-' + particle.phase + 's'" repeatCount="indefinite" />
          <animate attributeName="opacity" values="0;.25;.92;.75;0" keyTimes="0;.15;.5;.82;1" :dur="particle.duration + 's'" :begin="'-' + particle.phase + 's'" repeatCount="indefinite" />
        </g>
      </g>
    </svg>
  </div>
</template>

<style scoped>
.gateway-art {
  position: absolute;
  z-index: -1;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}

.gateway-art__scene {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

.gateway-art::after {
  position: absolute;
  inset: 0;
  background:
    linear-gradient(90deg, #080e18 0%, rgb(8 14 24 / 94%) 22%, rgb(8 14 24 / 63%) 48%, transparent 76%),
    linear-gradient(0deg, #080e18 0%, transparent 24%);
  content: '';
}

@media (max-width: 899px) {
  .gateway-art::after {
    background:
      linear-gradient(90deg, #080e18 0%, rgb(8 14 24 / 81%) 27%, rgb(8 14 24 / 25%) 70%, transparent),
      linear-gradient(0deg, #080e18 0%, transparent 24%);
  }
}

@media (max-width: 640px) {
  .gateway-art__scene {
    inset: auto -8% 0 0;
    width: 108%;
    height: 62%;
  }

  .gateway-art::after {
    background: linear-gradient(180deg, #080e18 36%, rgb(8 14 24 / 91%) 48%, rgb(8 14 24 / 48%) 63%, transparent 81%, #080e18 100%);
  }
}

@media (prefers-reduced-motion: reduce) {
  .gateway-art__particles { display: none; }
}
</style>
