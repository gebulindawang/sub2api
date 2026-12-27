<template>
  <canvas
    ref="canvasElement"
    class="home-aurora-canvas"
    :class="{ 'is-ready': isReady }"
    aria-hidden="true"
  ></canvas>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import heroImageUrl from '@/assets/home/hero.webp'
import footerImageUrl from '@/assets/home/footer.webp'

const props = defineProps<{ variant: 'hero' | 'footer' }>()
const canvasElement = ref<HTMLCanvasElement | null>(null)
const isReady = ref(false)

const VERTEX_SHADER = `
attribute vec2 a_pos;
varying vec2 v_uv;
void main() {
  v_uv = vec2(a_pos.x * 0.5 + 0.5, 0.5 - a_pos.y * 0.5);
  gl_Position = vec4(a_pos, 0.0, 1.0);
}
`

const HERO_FRAGMENT_SHADER = `
precision highp float;
varying vec2 v_uv;
uniform sampler2D u_tex;
uniform float u_time;
uniform vec2 u_resolution;
uniform vec2 u_mouse;
uniform float u_mouseActive;
uniform vec2 u_mouseVel;

float hash21(vec2 p) {
  p = fract(p * vec2(234.34, 435.345));
  p += dot(p, p + 34.23);
  return fract(p.x * p.y);
}

float noise(vec2 p) {
  vec2 i = floor(p);
  vec2 f = fract(p);
  vec2 u = f * f * (3.0 - 2.0 * f);
  float a = hash21(i);
  float b = hash21(i + vec2(1.0, 0.0));
  float c = hash21(i + vec2(0.0, 1.0));
  float d = hash21(i + vec2(1.0, 1.0));
  return mix(mix(a, b, u.x), mix(c, d, u.x), u.y);
}

float fbm(vec2 p) {
  float value = 0.0;
  float amp = 0.5;
  for (int i = 0; i < 3; i++) {
    value += amp * noise(p);
    p = p * 2.03 + vec2(17.1, 31.7);
    amp *= 0.5;
  }
  return value;
}

float sdSegment(vec2 p, vec2 a, vec2 b, float rA, float rB) {
  vec2 pa = p - a;
  vec2 ba = b - a;
  float h = clamp(dot(pa, ba) / dot(ba, ba), 0.0, 1.0);
  return length(pa - ba * h) - mix(rA, rB, h);
}

float heroLogoSdf(vec2 uv) {
  float leftLeg = sdSegment(uv, vec2(0.334, 0.695), vec2(0.355, 0.330), 0.066, 0.032);
  float leftDiag = sdSegment(uv, vec2(0.365, 0.342), vec2(0.515, 0.588), 0.046, 0.048);
  float rightDiag = sdSegment(uv, vec2(0.515, 0.588), vec2(0.682, 0.332), 0.048, 0.050);
  float rightLeg = sdSegment(uv, vec2(0.672, 0.695), vec2(0.698, 0.325), 0.072, 0.048);
  return min(min(leftLeg, leftDiag), min(rightDiag, rightLeg));
}

float starLayer(vec2 uv, float scale, float density, float t) {
  vec2 gv = uv * scale;
  vec2 id = floor(gv);
  vec2 f = fract(gv) - 0.5;
  float rnd = hash21(id);
  if (rnd < density) return 0.0;
  vec2 offset = vec2(hash21(id + 11.7) - 0.5, hash21(id + 29.3) - 0.5) * 0.62;
  float d = length(f - offset);
  float radius = mix(0.042, 0.088, fract(rnd * 37.1));
  float core = exp(-(d * d) / (radius * radius * 0.18));
  float twinkle = 0.42 + 0.58 * sin(t * (1.2 + fract(rnd * 13.7) * 2.4) + rnd * 62.83);
  return core * twinkle;
}

void main() {
  vec2 uv = v_uv;
  float t = u_time;
  float aspect = u_resolution.x / max(u_resolution.y, 1.0);

  float mDist = heroLogoSdf(uv);
  float mInside = 1.0 - smoothstep(-0.004, 0.036, mDist);
  float mSolid = 1.0 - smoothstep(-0.012, 0.010, mDist);

  float waterMask = smoothstep(0.692, 0.720, uv.y);
  float skyMask = 1.0 - smoothstep(0.640, 0.704, uv.y);
  float auroraMask = skyMask * (1.0 - mInside);

  vec2 mDelta = (uv - u_mouse) * vec2(aspect, 1.0);
  float mDist2 = dot(mDelta, mDelta);
  float mouseField = exp(-mDist2 / 0.055) * u_mouseActive;

  vec2 sampleUv = uv;

  // Aurora sky flow directly warping the original hero.webp aurora ribbons
  vec2 flowCoord = vec2(uv.x * 3.1 - t * 0.16, uv.y * 2.8 + t * 0.09);
  float n1 = fbm(flowCoord);
  float n2 = fbm(flowCoord * 1.85 + vec2(4.2, -t * 0.14));
  float ribbonWave = sin(uv.x * 5.8 - uv.y * 3.2 - t * 0.65 + n1 * 2.4);
  vec2 auroraOffset = vec2(
    (n1 - 0.5) * 0.018 + ribbonWave * 0.0055,
    (n2 - 0.5) * 0.015 + cos(uv.x * 4.2 + t * 0.52 + n2 * 2.0) * 0.0045
  ) * auroraMask;
  auroraOffset += (-mDelta * 0.032 + u_mouseVel * 0.022) * mouseField * auroraMask;
  sampleUv += auroraOffset;

  // Water surface ripples directly displacing the reflection pixels
  float waterDepth = clamp((uv.y - 0.692) / 0.308, 0.0, 1.0);
  float rippleScale = 0.32 + 0.68 * waterDepth;
  float w1 = sin(uv.y * 145.0 - t * 2.5 + uv.x * 8.5 + sin(uv.x * 5.0 + t * 0.7) * 1.4);
  float w2 = sin(uv.y * 230.0 + t * 1.85 - uv.x * 13.0);
  float w3 = sin(uv.y * 74.0 - t * 1.35 + uv.x * 4.5);
  vec2 waterOffset = vec2(
    (w1 * 0.0048 + w2 * 0.0024 + w3 * 0.0034) * rippleScale,
    (w1 * 0.0014 - w2 * 0.0008) * rippleScale
  ) * waterMask;
  vec2 waterCursor = vec2(u_mouse.x, max(u_mouse.y, 0.70));
  vec2 wDelta = (uv - waterCursor) * vec2(aspect, 1.0);
  float wDist = length(wDelta);
  float waterHover = smoothstep(0.50, 0.72, u_mouse.y) * u_mouseActive;
  float rippleRing = sin(wDist * 56.0 - t * 6.5) * exp(-wDist * 5.2) * waterHover;
  waterOffset += (normalize(wDelta + vec2(0.0001)) * rippleRing * 0.0085 + vec2(u_mouseVel.x * 0.014, 0.0) * mouseField) * waterMask;
  sampleUv += waterOffset;

  sampleUv = clamp(sampleUv, vec2(0.001), vec2(0.999));
  vec3 color = texture2D(u_tex, sampleUv).rgb;

  float luma = dot(color, vec3(0.299, 0.587, 0.114));

  // Volumetric aurora curtain shimmer modulated by real aurora luminance
  float curtainWave = 0.5 + 0.5 * sin(uv.x * 18.0 - t * 0.95 + n1 * 5.2);
  float slowBreath = 0.5 + 0.5 * sin(uv.x * 5.0 - uv.y * 2.4 - t * 0.55 + n2 * 3.0);
  float auroraStrength = smoothstep(0.05, 0.42, luma) * auroraMask;
  float shimmerBoost = mix(0.86, 1.24, curtainWave * 0.58 + slowBreath * 0.42) * (1.0 + mouseField * 0.34);
  color *= mix(1.0, shimmerBoost, auroraStrength);

  // Subtle light breath on the glass M facets from the moving aurora behind it
  float glassSweep = 0.5 + 0.5 * sin((uv.x * 4.5 - uv.y * 2.5) - t * 0.7);
  float glassGlow = smoothstep(0.18, 0.85, luma) * mSolid;
  color *= 1.0 + (glassSweep - 0.5) * 0.12 * glassGlow;
  float glassCursorSpec = exp(-mDist2 / 0.028) * u_mouseActive * glassGlow;
  vec3 specTint = mix(vec3(0.42, 1.0, 0.88), vec3(0.52, 0.76, 1.0), uv.x);
  color += specTint * glassCursorSpec * 0.30;

  // Subtle water specular caustic glints on bright reflection ripples
  float caustic = pow(max(0.0, w1 * 0.55 + w2 * 0.45), 3.0);
  float reflectionMask = smoothstep(0.07, 0.42, luma) * waterMask;
  color += color * caustic * 0.36 * reflectionMask;
  color += color * max(0.0, rippleRing) * 0.48 * reflectionMask;

  // Delicate twinkling stars in the dark sky regions
  float darkSky = skyMask * (1.0 - mInside) * (1.0 - smoothstep(0.05, 0.24, luma));
  vec2 starUv = vec2(uv.x * aspect, uv.y);
  float s1 = starLayer(starUv, 17.0, 0.935, t);
  float s2 = starLayer(starUv + vec2(3.7, 1.9), 27.0, 0.955, t * 1.15);
  vec3 starTint = mix(vec3(0.74, 0.96, 1.0), vec3(0.82, 0.86, 1.0), uv.x);
  color += starTint * (s1 * 0.62 + s2 * 0.48) * (1.0 + mouseField * 0.65) * darkSky;

  // Organic orbiting micro-particle dust stream around the base of the M
  vec2 ringCenter = vec2(0.515, 0.662);
  float tilt = -0.145;
  float ct = cos(tilt);
  float st = sin(tilt);
  vec3 dustAccum = vec3(0.0);
  for (int i = 0; i < 36; i++) {
    float fi = float(i);
    float seed = hash21(vec2(fi * 1.37, 7.13));
    float speed = 0.24 + seed * 0.14;
    float angle = fi * 0.1745329 + t * speed + seed * 1.9;
    float radialJitter = (hash21(vec2(fi, 19.3)) - 0.5) * 0.024;
    float verticalJitter = (hash21(vec2(fi, 41.7)) - 0.5) * 0.011;
    vec2 localPos = vec2(
      cos(angle) * (0.314 + radialJitter),
      sin(angle) * (0.060 + radialJitter * 0.22) + verticalJitter
    );
    vec2 rotated = vec2(
      localPos.x * ct - localPos.y * st,
      localPos.x * st + localPos.y * ct
    );
    vec2 pPos = ringCenter + rotated;
    vec2 pmDelta = (pPos - u_mouse) * vec2(aspect, 1.0);
    float pmDist2 = dot(pmDelta, pmDelta);
    float pmInfluence = exp(-pmDist2 / 0.032) * u_mouseActive;
    pPos += (normalize(pmDelta + vec2(0.0001)) * 0.018 + u_mouseVel * 0.015) * pmInfluence;
    vec2 delta = (uv - pPos) * vec2(aspect, 1.0);
    float d2 = dot(delta, delta);
    float size = mix(0.0018, 0.0042, hash21(vec2(fi, 83.1)));
    float glow = exp(-d2 / (size * size));
    float sparkle = 0.45 + 0.55 * sin(t * (2.0 + seed * 3.0) + fi * 2.1);
    float isFront = smoothstep(-0.18, 0.18, sin(angle));
    float occlusion = mix(1.0 - mSolid * 0.96, 1.0, isFront);
    float depthFade = mix(0.45, 1.0, isFront);
    vec3 pColor = mix(
      vec3(0.24, 1.0, 0.82),
      vec3(0.32, 0.62, 1.0),
      smoothstep(0.24, 0.80, pPos.x)
    );
    dustAccum += pColor * glow * sparkle * occlusion * depthFade * (0.60 + pmInfluence * 0.55);
  }
  color += dustAccum * (1.0 - smoothstep(0.75, 0.84, uv.y));

  gl_FragColor = vec4(color, 1.0);
}
`

const FOOTER_FRAGMENT_SHADER = `
precision highp float;
varying vec2 v_uv;
uniform sampler2D u_tex;
uniform float u_time;
uniform vec2 u_resolution;
uniform vec2 u_imageSize;
uniform vec2 u_mouse;
uniform float u_mouseActive;
uniform vec2 u_mouseVel;

float hash21(vec2 p) {
  p = fract(p * vec2(234.34, 435.345));
  p += dot(p, p + 34.23);
  return fract(p.x * p.y);
}

float noise(vec2 p) {
  vec2 i = floor(p);
  vec2 f = fract(p);
  vec2 u = f * f * (3.0 - 2.0 * f);
  float a = hash21(i);
  float b = hash21(i + vec2(1.0, 0.0));
  float c = hash21(i + vec2(0.0, 1.0));
  float d = hash21(i + vec2(1.0, 1.0));
  return mix(mix(a, b, u.x), mix(c, d, u.x), u.y);
}

float fbm(vec2 p) {
  float value = 0.0;
  float amp = 0.5;
  for (int i = 0; i < 3; i++) {
    value += amp * noise(p);
    p = p * 2.04 + vec2(13.3, 27.1);
    amp *= 0.5;
  }
  return value;
}

float starLayer(vec2 uv, float scale, float density, float t) {
  vec2 gv = uv * scale;
  vec2 id = floor(gv);
  vec2 f = fract(gv) - 0.5;
  float rnd = hash21(id);
  if (rnd < density) return 0.0;
  vec2 offset = vec2(hash21(id + 11.7) - 0.5, hash21(id + 29.3) - 0.5) * 0.62;
  float d = length(f - offset);
  float radius = mix(0.04, 0.085, fract(rnd * 29.7));
  float core = exp(-(d * d) / (radius * radius * 0.18));
  float twinkle = 0.4 + 0.6 * sin(t * (1.1 + fract(rnd * 17.3) * 2.2) + rnd * 62.83);
  return core * twinkle;
}

void main() {
  float t = u_time;
  float canvasAspect = u_resolution.x / max(u_resolution.y, 1.0);
  float imageAspect = u_imageSize.x / max(u_imageSize.y, 1.0);

  // Match CSS object-fit: cover; object-position: 50% 60%
  vec2 uv = v_uv;
  if (canvasAspect > imageAspect) {
    float scaleY = imageAspect / canvasAspect;
    uv.y = (uv.y - 0.6) * scaleY + 0.6;
  } else {
    float scaleX = canvasAspect / imageAspect;
    uv.x = (uv.x - 0.5) * scaleX + 0.5;
  }

  // Smooth silk undulation across the aurora ribbon
  float bandMask = smoothstep(0.10, 0.36, uv.y) * (1.0 - smoothstep(0.76, 0.94, uv.y));
  vec2 flowCoord = vec2(uv.x * 3.8 - t * 0.14, uv.y * 3.2 + t * 0.07);
  float n1 = fbm(flowCoord);
  float n2 = fbm(flowCoord * 1.9 + vec2(5.1, -t * 0.12));

  vec2 fDelta = (v_uv - u_mouse) * vec2(canvasAspect, 1.0);
  float fDist = length(fDelta);
  float mouseField = exp(-(fDist * fDist) / 0.11) * u_mouseActive;
  float mouseWave = sin(fDist * 22.0 - t * 4.2) * exp(-fDist * 3.0) * u_mouseActive;

  float waveY = sin(uv.x * 7.2 - t * 0.62 + n1 * 2.2) * 0.018
              + cos(uv.x * 11.5 + t * 0.42 + n2 * 1.8) * 0.008;
  float waveX = (n1 - 0.5) * 0.016 + sin(uv.y * 6.0 - t * 0.5) * 0.005;
  vec2 mouseShift = (
    vec2(u_mouseVel.x * 0.022 - fDelta.x * 0.018, 0.026 + u_mouseVel.y * 0.016) * mouseField
    + vec2(0.0, mouseWave * 0.014)
  ) * bandMask;

  vec2 sampleUv = clamp(uv + vec2(waveX, waveY) * bandMask + mouseShift, vec2(0.001), vec2(0.999));
  vec3 color = texture2D(u_tex, sampleUv).rgb;
  float luma = dot(color, vec3(0.299, 0.587, 0.114));

  // Volumetric curtain shimmer along the actual aurora filaments
  float curtain = 0.5 + 0.5 * sin(uv.x * 24.0 - t * 0.95 + n1 * 5.0);
  float sweep = 0.5 + 0.5 * sin(uv.x * 6.5 - t * 0.48 + n2 * 2.6);
  float auroraStrength = smoothstep(0.04, 0.38, luma);
  float boost = mix(0.82, 1.28, curtain * 0.55 + sweep * 0.45) * (1.0 + mouseField * 0.36);
  color *= mix(1.0, boost, auroraStrength);

  // Subtle stars in the dark sky above the aurora
  float darkSky = (1.0 - smoothstep(0.55, 0.72, uv.y)) * (1.0 - smoothstep(0.04, 0.20, luma));
  vec2 starUv = vec2(v_uv.x * canvasAspect, v_uv.y);
  float s1 = starLayer(starUv, 14.0, 0.94, t);
  float s2 = starLayer(starUv + vec2(2.3, 4.1), 22.0, 0.96, t * 1.2);
  vec3 starTint = mix(vec3(0.74, 0.96, 1.0), vec3(0.84, 0.84, 1.0), v_uv.x);
  color += starTint * (s1 * 0.55 + s2 * 0.42) * (1.0 + mouseField * 0.70) * darkSky;

  gl_FragColor = vec4(color, 1.0);
}
`

let canvas: HTMLCanvasElement | null = null
let gl: WebGLRenderingContext | null = null
let program: WebGLProgram | null = null
let texture: WebGLTexture | null = null
let buffer: WebGLBuffer | null = null
let timeUniform: WebGLUniformLocation | null = null
let resolutionUniform: WebGLUniformLocation | null = null
let imageSizeUniform: WebGLUniformLocation | null = null
let mouseUniform: WebGLUniformLocation | null = null
let mouseActiveUniform: WebGLUniformLocation | null = null
let mouseVelUniform: WebGLUniformLocation | null = null
let frame = 0
let visible = false
let disposed = false
let textureReady = false
let imageWidth = 1402
let imageHeight = 1122
let startTime = 0
let lastFrameTime = 0
let pointerX = 0.5
let pointerY = 0.5
let targetPointerX = 0.5
let targetPointerY = 0.5
let pointerActive = 0
let targetPointerActive = 0
let pointerVelX = 0
let pointerVelY = 0
let observer: IntersectionObserver | undefined
let resizeObserver: ResizeObserver | undefined
let motionQuery: MediaQueryList | undefined

function motionIsReduced() {
  return motionQuery?.matches ?? false
}

function compileShader(context: WebGLRenderingContext, type: number, source: string) {
  const shader = context.createShader(type)
  if (!shader) return null
  context.shaderSource(shader, source)
  context.compileShader(shader)
  if (!context.getShaderParameter(shader, context.COMPILE_STATUS)) {
    context.deleteShader(shader)
    return null
  }
  return shader
}

function createProgram(context: WebGLRenderingContext, vsSource: string, fsSource: string) {
  const vs = compileShader(context, context.VERTEX_SHADER, vsSource)
  const fs = compileShader(context, context.FRAGMENT_SHADER, fsSource)
  if (!vs || !fs) {
    if (vs) context.deleteShader(vs)
    if (fs) context.deleteShader(fs)
    return null
  }
  const nextProgram = context.createProgram()
  if (!nextProgram) {
    context.deleteShader(vs)
    context.deleteShader(fs)
    return null
  }
  context.attachShader(nextProgram, vs)
  context.attachShader(nextProgram, fs)
  context.linkProgram(nextProgram)
  context.deleteShader(vs)
  context.deleteShader(fs)
  if (!context.getProgramParameter(nextProgram, context.LINK_STATUS)) {
    context.deleteProgram(nextProgram)
    return null
  }
  return nextProgram
}

function renderFrame(timestamp: number) {
  frame = 0
  if (disposed || !gl || !program || !textureReady || !canvas) return
  if (!startTime) startTime = timestamp
  const reduced = motionIsReduced()
  const elapsed = reduced ? 0 : (timestamp - startTime) * 0.001
  const dt = lastFrameTime ? Math.min((timestamp - lastFrameTime) * 0.001, 0.05) : 0.016
  lastFrameTime = timestamp

  if (reduced) {
    pointerActive = 0
    pointerVelX = 0
    pointerVelY = 0
  } else {
    const posLerp = 1 - Math.exp(-dt * 9.5)
    const activeLerp = 1 - Math.exp(-dt * 6.0)
    const prevX = pointerX
    const prevY = pointerY
    pointerX += (targetPointerX - pointerX) * posLerp
    pointerY += (targetPointerY - pointerY) * posLerp
    pointerActive += (targetPointerActive - pointerActive) * activeLerp
    const rawVx = Math.max(-1.5, Math.min(1.5, (pointerX - prevX) / Math.max(dt, 0.008)))
    const rawVy = Math.max(-1.5, Math.min(1.5, (pointerY - prevY) / Math.max(dt, 0.008)))
    const velLerp = 1 - Math.exp(-dt * 8.0)
    pointerVelX += (rawVx - pointerVelX) * velLerp
    pointerVelY += (rawVy - pointerVelY) * velLerp
  }

  gl.viewport(0, 0, canvas.width, canvas.height)
  gl.useProgram(program)
  if (timeUniform) gl.uniform1f(timeUniform, elapsed)
  if (resolutionUniform) gl.uniform2f(resolutionUniform, canvas.width, canvas.height)
  if (imageSizeUniform) gl.uniform2f(imageSizeUniform, imageWidth, imageHeight)
  if (mouseUniform) gl.uniform2f(mouseUniform, pointerX, pointerY)
  if (mouseActiveUniform) gl.uniform1f(mouseActiveUniform, pointerActive)
  if (mouseVelUniform) gl.uniform2f(mouseVelUniform, pointerVelX, pointerVelY)
  gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4)

  if (!isReady.value) isReady.value = true
  if (visible && !document.hidden && !reduced) {
    frame = window.requestAnimationFrame(renderFrame)
  }
}

function scheduleFrame() {
  if (frame || disposed || !visible || document.hidden || !textureReady) return
  if (motionIsReduced()) {
    renderFrame(performance.now())
    return
  }
  frame = window.requestAnimationFrame(renderFrame)
}

function stopFrame() {
  if (frame) window.cancelAnimationFrame(frame)
  frame = 0
}

function resize() {
  if (!canvas || !gl) return
  const bounds = canvas.getBoundingClientRect()
  if (!bounds.width || !bounds.height) return
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  const nextWidth = Math.max(1, Math.round(bounds.width * dpr))
  const nextHeight = Math.max(1, Math.round(bounds.height * dpr))
  if (canvas.width !== nextWidth || canvas.height !== nextHeight) {
    canvas.width = nextWidth
    canvas.height = nextHeight
  }
  scheduleFrame()
}

function updateMotionPreference() {
  if (motionIsReduced()) {
    stopFrame()
    renderFrame(performance.now())
  } else {
    scheduleFrame()
  }
}

function updatePageVisibility() {
  if (document.hidden) stopFrame()
  else scheduleFrame()
}

function updateIntersection(entries: IntersectionObserverEntry[]) {
  visible = entries.some(entry => entry.isIntersecting)
  if (visible) scheduleFrame()
  else stopFrame()
}

function handlePointerMove(event: PointerEvent) {
  if (!canvas || !visible || document.hidden || motionIsReduced()) return
  const rect = canvas.getBoundingClientRect()
  if (!rect.width || !rect.height) return
  const nx = (event.clientX - rect.left) / rect.width
  const ny = (event.clientY - rect.top) / rect.height
  const marginX = props.variant === 'hero' ? 0.25 : 0.08
  const marginY = props.variant === 'hero' ? 0.16 : 0.24
  const overX = nx < 0 ? -nx : nx > 1 ? nx - 1 : 0
  const overY = ny < 0 ? -ny : ny > 1 ? ny - 1 : 0
  if (overX <= marginX && overY <= marginY) {
    const falloffX = overX === 0 ? 1 : 1 - overX / marginX
    const falloffY = overY === 0 ? 1 : 1 - overY / marginY
    targetPointerX = Math.max(0, Math.min(1, nx))
    targetPointerY = Math.max(0, Math.min(1, ny))
    targetPointerActive = falloffX * falloffY
  } else {
    targetPointerActive = 0
  }
}

function handlePointerReset() {
  targetPointerActive = 0
}

function handleContextLost(event: Event) {
  event.preventDefault()
  stopFrame()
  isReady.value = false
}

function initWebGL(target: HTMLCanvasElement) {
  let context: WebGLRenderingContext | null = null
  try {
    context = target.getContext('webgl', {
      alpha: false,
      antialias: false,
      depth: false,
      stencil: false,
      powerPreference: 'high-performance',
      preserveDrawingBuffer: false,
    })
  } catch {
    return false
  }
  if (!context) return false

  const fsSource = props.variant === 'hero' ? HERO_FRAGMENT_SHADER : FOOTER_FRAGMENT_SHADER
  const nextProgram = createProgram(context, VERTEX_SHADER, fsSource)
  if (!nextProgram) return false

  const nextBuffer = context.createBuffer()
  if (!nextBuffer) {
    context.deleteProgram(nextProgram)
    return false
  }

  context.bindBuffer(context.ARRAY_BUFFER, nextBuffer)
  context.bufferData(
    context.ARRAY_BUFFER,
    new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]),
    context.STATIC_DRAW,
  )

  const posLocation = context.getAttribLocation(nextProgram, 'a_pos')
  context.enableVertexAttribArray(posLocation)
  context.vertexAttribPointer(posLocation, 2, context.FLOAT, false, 0, 0)

  const nextTexture = context.createTexture()
  if (!nextTexture) {
    context.deleteBuffer(nextBuffer)
    context.deleteProgram(nextProgram)
    return false
  }

  gl = context
  program = nextProgram
  buffer = nextBuffer
  texture = nextTexture
  timeUniform = context.getUniformLocation(nextProgram, 'u_time')
  resolutionUniform = context.getUniformLocation(nextProgram, 'u_resolution')
  imageSizeUniform = context.getUniformLocation(nextProgram, 'u_imageSize')
  mouseUniform = context.getUniformLocation(nextProgram, 'u_mouse')
  mouseActiveUniform = context.getUniformLocation(nextProgram, 'u_mouseActive')
  mouseVelUniform = context.getUniformLocation(nextProgram, 'u_mouseVel')

  const img = new Image()
  img.decoding = 'async'
  img.onload = () => {
    if (disposed || !gl || !texture) return
    imageWidth = img.naturalWidth || imageWidth
    imageHeight = img.naturalHeight || imageHeight
    gl.activeTexture(gl.TEXTURE0)
    gl.bindTexture(gl.TEXTURE_2D, texture)
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, 0)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img)
    textureReady = true
    resize()
  }
  img.src = props.variant === 'hero' ? heroImageUrl : footerImageUrl
  return true
}

onMounted(() => {
  canvas = canvasElement.value
  if (!canvas) return
  if (typeof window === 'undefined' || !('WebGLRenderingContext' in window)) return

  canvas.addEventListener('webglcontextlost', handleContextLost)
  if (!initWebGL(canvas)) return

  if (typeof window.matchMedia === 'function') {
    motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    motionQuery.addEventListener('change', updateMotionPreference)
  }
  document.addEventListener('visibilitychange', updatePageVisibility)
  window.addEventListener('pointermove', handlePointerMove, { passive: true })
  document.addEventListener('pointerleave', handlePointerReset)
  window.addEventListener('blur', handlePointerReset)
  if (typeof IntersectionObserver !== 'undefined') {
    observer = new IntersectionObserver(updateIntersection, { rootMargin: '160px' })
    observer.observe(canvas)
  } else {
    visible = true
  }
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(resize)
    resizeObserver.observe(canvas)
  }
  resize()
})

onUnmounted(() => {
  disposed = true
  stopFrame()
  observer?.disconnect()
  resizeObserver?.disconnect()
  motionQuery?.removeEventListener('change', updateMotionPreference)
  document.removeEventListener('visibilitychange', updatePageVisibility)
  window.removeEventListener('pointermove', handlePointerMove)
  document.removeEventListener('pointerleave', handlePointerReset)
  window.removeEventListener('blur', handlePointerReset)
  canvas?.removeEventListener('webglcontextlost', handleContextLost)
  if (gl) {
    if (texture) gl.deleteTexture(texture)
    if (buffer) gl.deleteBuffer(buffer)
    if (program) gl.deleteProgram(program)
  }
  gl = null
  program = null
  texture = null
  buffer = null
})
</script>

<style scoped>
.home-aurora-canvas {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
  opacity: 0;
  transition: opacity 0.25s ease;
}
.home-aurora-canvas.is-ready {
  opacity: 1;
}
</style>
