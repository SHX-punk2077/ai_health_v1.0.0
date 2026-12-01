<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

export interface TrendChartPoint {
  label: string
  value: number
}

const props = withDefaults(
  defineProps<{
    points: TrendChartPoint[]
    unit?: string
    color?: string
    height?: number
    ariaLabel?: string
    showArea?: boolean
  }>(),
  { unit: '', color: 'var(--brand-teal-600)', height: 220, showArea: true },
)

const wrapRef = ref<HTMLElement | null>(null)
const svgRef = ref<SVGSVGElement | null>(null)
const width = ref(320)
const hoverIndex = ref(-1)

let observer: ResizeObserver | null = null

onMounted(() => {
  if (!wrapRef.value) return
  const measure = () => {
    width.value = Math.max(200, wrapRef.value?.clientWidth ?? 320)
  }
  measure()
  observer = new ResizeObserver(measure)
  observer.observe(wrapRef.value)
})

onBeforeUnmount(() => {
  observer?.disconnect()
  observer = null
})

const pad = { top: 14, right: 14, bottom: 26, left: 44 }
const plotWidth = computed(() => Math.max(10, width.value - pad.left - pad.right))
const plotHeight = computed(() => Math.max(10, props.height - pad.top - pad.bottom))

const bounds = computed(() => {
  const values = props.points.map((p) => p.value)
  if (!values.length) return { min: 0, max: 1 }
  let min = Math.min(...values)
  let max = Math.max(...values)
  if (min === max) {
    const delta = Math.abs(min) * 0.1 || 1
    min -= delta
    max += delta
  }
  const padding = (max - min) * 0.18
  return { min: min - padding, max: max + padding }
})

const coords = computed(() =>
  props.points.map((point, index) => {
    const span = bounds.value.max - bounds.value.min || 1
    const x =
      props.points.length === 1
        ? pad.left + plotWidth.value / 2
        : pad.left + (plotWidth.value * index) / (props.points.length - 1)
    const y = pad.top + plotHeight.value - ((point.value - bounds.value.min) / span) * plotHeight.value
    return { x, y, ...point }
  }),
)

const linePath = computed(() => {
  if (!coords.value.length) return ''
  return coords.value.map((c, i) => (i === 0 ? 'M' : 'L') + c.x.toFixed(2) + ' ' + c.y.toFixed(2)).join(' ')
})

const areaPath = computed(() => {
  if (coords.value.length < 2) return ''
  const bottom = pad.top + plotHeight.value
  return (
    linePath.value +
    ' L ' +
    coords.value[coords.value.length - 1].x.toFixed(2) +
    ' ' +
    bottom.toFixed(2) +
    ' L ' +
    coords.value[0].x.toFixed(2) +
    ' ' +
    bottom.toFixed(2) +
    ' Z'
  )
})

const yTicks = computed(() => {
  const ticks: { y: number; label: string }[] = []
  for (let i = 0; i <= 3; i++) {
    const ratio = i / 3
    ticks.push({
      y: pad.top + plotHeight.value * ratio,
      label: formatValue(bounds.value.max - (bounds.value.max - bounds.value.min) * ratio),
    })
  }
  return ticks
})

const xTicks = computed(() => {
  const items = coords.value
  if (!items.length) return []
  const indexes = new Set<number>([0, Math.floor((items.length - 1) / 2), items.length - 1])
  return [...indexes]
    .filter((i) => i >= 0)
    .map((i) => ({ x: items[i].x, label: items[i].label }))
})

function formatValue(value: number): string {
  if (!Number.isFinite(value)) return '-'
  const abs = Math.abs(value)
  if (abs >= 1000) return Math.round(value).toLocaleString('zh-CN')
  if (abs >= 10) return String(Number(value.toFixed(1)))
  return String(Number(value.toFixed(2)))
}

const hoverPoint = computed(() => {
  const index = hoverIndex.value
  if (index < 0 || index >= coords.value.length) return null
  const point = coords.value[index]
  const left = Math.min(Math.max(point.x, 56), width.value - 56)
  return { ...point, left }
})

function onMove(event: PointerEvent) {
  const svg = svgRef.value
  if (!svg || coords.value.length === 0) return
  const rect = svg.getBoundingClientRect()
  const x = event.clientX - rect.left
  let nearest = 0
  let distance = Number.POSITIVE_INFINITY
  coords.value.forEach((point, index) => {
    const d = Math.abs(point.x - x)
    if (d < distance) {
      distance = d
      nearest = index
    }
  })
  hoverIndex.value = nearest
}

function onLeave() {
  hoverIndex.value = -1
}

const gradientId = 'trend-area-' + Math.random().toString(36).slice(2, 8)
</script>

<template>
  <figure ref="wrapRef" class="trend-chart">
    <svg
      ref="svgRef"
      class="trend-chart__svg"
      :width="width"
      :height="height"
      :viewBox="'0 0 ' + width + ' ' + height"
      role="img"
      :aria-label="ariaLabel || '健康指标趋势图'"
      @pointermove="onMove"
      @pointerleave="onLeave"
    >
      <defs>
        <linearGradient :id="gradientId" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" :stop-color="color" stop-opacity="0.18" />
          <stop offset="100%" :stop-color="color" stop-opacity="0.01" />
        </linearGradient>
      </defs>

      <g class="trend-chart__grid">
        <line
          v-for="tick in yTicks"
          :key="'g' + tick.y"
          :x1="pad.left"
          :x2="pad.left + plotWidth"
          :y1="tick.y"
          :y2="tick.y"
        />
      </g>

      <g class="trend-chart__y">
        <text v-for="tick in yTicks" :key="'y' + tick.y" :x="pad.left - 10" :y="tick.y + 4" text-anchor="end">
          {{ tick.label }}
        </text>
      </g>

      <path v-if="showArea && areaPath" :d="areaPath" :fill="'url(#' + gradientId + ')'" stroke="none" />
      <path v-if="coords.length > 1" :d="linePath" fill="none" :stroke="color" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />

      <g v-if="hoverPoint" class="trend-chart__hover-line">
        <line :x1="hoverPoint.x" :x2="hoverPoint.x" :y1="pad.top" :y2="pad.top + plotHeight" />
      </g>

      <g class="trend-chart__points">
        <circle
          v-for="(point, index) in coords"
          :key="'p' + index"
          :cx="point.x"
          :cy="point.y"
          :r="index === hoverIndex ? 5 : 3.2"
          :fill="index === hoverIndex ? color : 'var(--neutral-0)'"
          :stroke="color"
          stroke-width="2"
        />
      </g>

      <g class="trend-chart__x">
        <text v-for="tick in xTicks" :key="'x' + tick.x" :x="tick.x" :y="height - 8" text-anchor="middle">
          {{ tick.label }}
        </text>
      </g>
    </svg>

    <figcaption v-if="hoverPoint" class="trend-chart__tip" :style="{ left: hoverPoint.left + 'px' }">
      <span class="trend-chart__tip-label">{{ hoverPoint.label }}</span>
      <span class="trend-chart__tip-value num">{{ formatValue(hoverPoint.value) }}<em v-if="unit">{{ unit }}</em></span>
    </figcaption>

    <!-- 图表本身只有指针交互：提供可聚焦、可朗读的等价数据表 -->
    <details v-if="points.length" class="trend-chart__data">
      <summary>查看数据表（{{ points.length }} 个数据点）</summary>
      <table>
        <caption>{{ ariaLabel || '健康指标趋势数据' }}</caption>
        <thead>
          <tr>
            <th scope="col">时间</th>
            <th scope="col">数值{{ unit ? '（' + unit + '）' : '' }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(point, index) in points" :key="index">
            <td>{{ point.label }}</td>
            <td class="num">{{ formatValue(point.value) }}</td>
          </tr>
        </tbody>
      </table>
    </details>
  </figure>
</template>

<style scoped>
.trend-chart {
  position: relative;
  width: 100%;
  margin: 0;
  min-height: 120px;
}
.trend-chart__svg {
  display: block;
  width: 100%;
  overflow: visible;
}
.trend-chart__grid line {
  stroke: var(--neutral-border);
  stroke-width: 1;
  stroke-dasharray: 3 5;
}
.trend-chart__y text,
.trend-chart__x text {
  font-family: var(--font-number);
  font-size: 11px;
  fill: var(--neutral-400);
  font-variant-numeric: tabular-nums;
}
.trend-chart__hover-line line {
  stroke: var(--neutral-border-strong);
  stroke-width: 1;
  stroke-dasharray: 3 3;
}
.trend-chart__tip {
  position: absolute;
  top: 4px;
  transform: translateX(-50%);
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 6px 10px;
  border-radius: var(--radius-sm);
  background: var(--neutral-900);
  color: #fff;
  font-size: var(--fs-12);
  white-space: nowrap;
  pointer-events: none;
  box-shadow: var(--shadow-md);
  z-index: 2;
}
.trend-chart__tip-label {
  color: rgba(255, 255, 255, 0.72);
}
.trend-chart__tip-value {
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}
.trend-chart__tip-value em {
  margin-left: 3px;
  font-style: normal;
  font-weight: 500;
  color: rgba(255, 255, 255, 0.72);
}
.trend-chart__data {
  margin-top: 10px;
  font-size: var(--fs-12);
  color: var(--neutral-600);
}
.trend-chart__data summary {
  cursor: pointer;
  color: var(--brand-teal-700);
  font-weight: 600;
}
.trend-chart__data summary:focus-visible {
  outline: 2px solid var(--brand-teal-600);
  outline-offset: 2px;
}
.trend-chart__data table {
  width: 100%;
  margin-top: 8px;
  border-collapse: collapse;
}
.trend-chart__data caption {
  caption-side: top;
  text-align: left;
  padding-bottom: 6px;
  color: var(--neutral-500);
}
.trend-chart__data th,
.trend-chart__data td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--neutral-border);
  text-align: left;
}
.trend-chart__data th {
  font-weight: 600;
  color: var(--neutral-700);
  background: var(--neutral-25);
}
</style>
