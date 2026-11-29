<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef } from 'vue'
import Icon from './icons/Icon.vue'
import type { IconName } from './icons/paths'
import {
  addMonths,
  compareDate,
  formatDate,
  isSameDate,
  monthGrid,
  today,
  type PlainDate,
  type YearMonth,
} from '@/lib/dateRange'

const props = defineProps<{
  start: PlainDate | null
  end: PlainDate | null
}>()

const viewMonth = defineModel<YearMonth>('viewMonth', { required: true })

const emit = defineEmits<{
  dayClick: [PlainDate]
  // from <= to
  dragSelect: [PlainDate, PlainDate]
}>()

interface DragState {
  anchor: PlainDate
  hover: PlainDate
  moved: boolean
  // Months per flip of the paging zone under the pointer (±1 / ±12), null outside
  zone: number | null
}

const WEEKDAYS = ['一', '二', '三', '四', '五', '六', '日']
const PAGE_BUTTONS: Record<'prev' | 'next', { delta: number; label: string; icon: IconName }[]> = {
  prev: [
    { delta: -1, label: '上个月', icon: 'chevron-left' },
    { delta: -12, label: '上一年', icon: 'chevrons-left' },
  ],
  next: [
    { delta: 1, label: '下个月', icon: 'chevron-right' },
    { delta: 12, label: '下一年', icon: 'chevrons-right' },
  ],
}
const ZONE_DELAY_MS = 350
const ZONE_INTERVAL_MS = 600

const gridRef = useTemplateRef<HTMLElement>('gridRef')
const prevColRef = useTemplateRef<HTMLElement>('prevColRef')

const drag = ref<DragState | null>(null)
const dragging = computed(() => drag.value !== null)
let zoneTimer: ReturnType<typeof setTimeout> | undefined
let zoneInterval: ReturnType<typeof setInterval> | undefined

const todayDate = today()
const cells = computed(() => monthGrid(viewMonth.value.year, viewMonth.value.month))

const ordered = (a: PlainDate, b: PlainDate): [PlainDate, PlainDate] =>
  compareDate(a, b) <= 0 ? [a, b] : [b, a]

// The drag preview replaces the draft while dragging; an unset side is unbounded
const shownRange = computed(() => {
  const d = drag.value
  if (d?.moved) {
    const [s, e] = ordered(d.anchor, d.hover)
    return { s, e, any: true }
  }
  return { s: props.start, e: props.end, any: !!(props.start || props.end) }
})

const cellViews = computed(() => {
  const { s, e, any } = shownRange.value
  return cells.value.map((d, index) => {
    const inRange = any && (!s || compareDate(d, s) >= 0) && (!e || compareDate(d, e) <= 0)
    const col = index % 7
    return {
      key: formatDate(d),
      day: d.day,
      inRange,
      capStart: inRange && (col === 0 || isSameDate(d, s)),
      capEnd: inRange && (col === 6 || isSameDate(d, e)),
      endpoint: isSameDate(d, s) || isSameDate(d, e),
      otherMonth: d.month !== viewMonth.value.month,
      today: isSameDate(d, todayDate),
    }
  })
})

function pageButtonClass(delta: number) {
  return drag.value?.zone === delta
    ? 'bg-accent-faint text-accent-ink'
    : 'bg-transparent text-ink-muted hover:bg-surface-100 hover:text-ink'
}

function flip(delta: number) {
  viewMonth.value = addMonths(viewMonth.value, delta)
}

function dateOf(el: Element | null | undefined): PlainDate | null {
  const cell = el?.closest<HTMLElement>('[data-date]')
  if (!cell || !gridRef.value?.contains(cell)) return null
  const [year, month, day] = cell.dataset.date!.split('-').map(Number) as [number, number, number]
  return { year, month, day }
}

function stopZoneTimers() {
  clearTimeout(zoneTimer)
  clearInterval(zoneInterval)
}

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0) return
  const d = dateOf(e.target as Element)
  if (!d) return
  // Let an input being edited commit first; Safari does not move focus to buttons
  const active = document.activeElement
  if (active instanceof HTMLElement && !gridRef.value?.contains(active)) active.blur()
  drag.value = { anchor: d, hover: d, moved: false, zone: null }
  document.addEventListener('pointermove', onPointerMove)
  document.addEventListener('pointerup', onPointerUp)
  document.addEventListener('pointercancel', endDrag)
  document.addEventListener('keydown', onDragKeydown, true)
}

function onPointerMove(e: PointerEvent) {
  const st = drag.value
  if (!st || !gridRef.value || !prevColRef.value) return
  const d = dateOf(document.elementFromPoint(e.clientX, e.clientY))
  if (d && !isSameDate(d, st.hover)) {
    st.hover = d
    if (!isSameDate(d, st.anchor)) st.moved = true
  }
  // Direction from x against the grid; month vs year from y against the paging column's midline
  const grid = gridRef.value.getBoundingClientRect()
  const col = prevColRef.value.getBoundingClientRect()
  const step = e.clientY < col.top + col.height / 2 ? 1 : 12
  const zone = e.clientX < grid.left ? -step : e.clientX > grid.right ? step : null
  if (zone === st.zone) return
  stopZoneTimers()
  st.zone = zone
  if (zone === null) return
  zoneTimer = setTimeout(() => {
    flip(zone)
    zoneInterval = setInterval(() => flip(zone), ZONE_INTERVAL_MS)
  }, ZONE_DELAY_MS)
}

function endDrag(): DragState | null {
  stopZoneTimers()
  document.removeEventListener('pointermove', onPointerMove)
  document.removeEventListener('pointerup', onPointerUp)
  document.removeEventListener('pointercancel', endDrag)
  document.removeEventListener('keydown', onDragKeydown, true)
  const st = drag.value
  drag.value = null
  return st
}

function onPointerUp() {
  const st = endDrag()
  if (!st) return
  if (!st.moved) emit('dayClick', st.anchor)
  else emit('dragSelect', ...ordered(st.anchor, st.hover))
}

// Capture phase, so Esc cancels the drag without closing the popover
function onDragKeydown(e: KeyboardEvent) {
  if (e.key !== 'Escape') return
  e.preventDefault()
  e.stopPropagation()
  endDrag()
}

// Keyboard-activated clicks have detail 0; pointer clicks are handled on pointerup
function onGridClick(e: MouseEvent) {
  if (e.detail !== 0) return
  const d = dateOf(e.target as Element)
  if (d) emit('dayClick', d)
}

onBeforeUnmount(endDrag)

defineExpose({ dragging })
</script>

<template>
  <div class="flex flex-col gap-1.5">
    <div class="text-center font-mono text-sm font-semibold text-ink">
      {{ viewMonth.year }} 年 {{ viewMonth.month }} 月
    </div>
    <div class="flex items-stretch gap-1">
      <div ref="prevColRef" class="flex w-6 flex-none flex-col gap-1">
        <button
          v-for="btn in PAGE_BUTTONS.prev"
          :key="btn.delta"
          type="button"
          :title="btn.label"
          :aria-label="btn.label"
          class="flex flex-1 cursor-pointer items-center justify-center rounded-md border-0 transition-colors"
          :class="pageButtonClass(btn.delta)"
          @click="flip(btn.delta)"
        >
          <Icon :name="btn.icon" />
        </button>
      </div>
      <div
        ref="gridRef"
        class="grid flex-1 touch-none select-none grid-cols-7 gap-y-0.5"
        @pointerdown="onPointerDown"
        @click="onGridClick"
      >
        <div v-for="w in WEEKDAYS" :key="w" class="pb-1 text-center text-2xs text-ink-faint">
          {{ w }}
        </div>
        <button
          v-for="c in cellViews"
          :key="c.key"
          type="button"
          :data-date="c.key"
          class="group flex h-[2.125rem] cursor-pointer items-center justify-center border-0 p-0 font-mono text-sm focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent"
          :class="[
            c.inRange
              ? 'bg-accent-faint text-accent-ink'
              : c.otherMonth
                ? 'bg-transparent text-ink-faint'
                : 'bg-transparent text-ink',
            c.capStart ? 'rounded-l-md' : '',
            c.capEnd ? 'rounded-r-md' : '',
          ]"
          :aria-pressed="c.endpoint"
        >
          <span
            class="inline-flex size-8 items-center justify-center rounded-md"
            :class="
              c.endpoint
                ? 'bg-accent text-white'
                : [c.today ? 'ring-1 ring-inset ring-line' : '', 'group-hover:bg-surface-100']
            "
            >{{ c.day }}</span
          >
        </button>
      </div>
      <div class="flex w-6 flex-none flex-col gap-1">
        <button
          v-for="btn in PAGE_BUTTONS.next"
          :key="btn.delta"
          type="button"
          :title="btn.label"
          :aria-label="btn.label"
          class="flex flex-1 cursor-pointer items-center justify-center rounded-md border-0 transition-colors"
          :class="pageButtonClass(btn.delta)"
          @click="flip(btn.delta)"
        >
          <Icon :name="btn.icon" />
        </button>
      </div>
    </div>
  </div>
</template>
