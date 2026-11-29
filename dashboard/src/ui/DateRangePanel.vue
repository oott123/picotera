<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import DateTextInput from './DateTextInput.vue'
import RangeCalendar from './RangeCalendar.vue'
import TimeOfDayInput from './TimeOfDayInput.vue'
import {
  DEFAULT_TIME,
  PRESETS,
  advanceClickCycle,
  compareDate,
  dragRange,
  isSameDate,
  isSameDraft,
  normalize,
  setSideDate,
  timeSeconds,
  today,
  type ClickCycle,
  type PlainDate,
  type RangeDraft,
  type Side,
  type TimeOfDay,
  type YearMonth,
} from '@/lib/dateRange'

const draft = defineModel<RangeDraft>({ required: true })

const SIDES: { side: Side; dateLabel: string; timeLabel: string }[] = [
  { side: 'start', dateLabel: '开始日', timeLabel: '开始时间' },
  { side: 'end', dateLabel: '结束日', timeLabel: '结束时间' },
]

const calendarRef = useTemplateRef<InstanceType<typeof RangeCalendar>>('calendarRef')
const dateInputRefs = useTemplateRef<InstanceType<typeof DateTextInput>[]>('dateInputRefs')
const timeInputRefs = useTemplateRef<InstanceType<typeof TimeOfDayInput>[]>('timeInputRefs')

const cycle = ref<ClickCycle | null>(null)
const dateError = ref('')
const timeError = ref('')

const monthOf = (d: PlainDate): YearMonth => ({ year: d.year, month: d.month })
const viewMonth = ref<YearMonth>(
  monthOf(draft.value.end?.date ?? draft.value.start?.date ?? today()),
)

const dragging = computed(() => calendarRef.value?.dragging ?? false)

const activePresets = computed(() => {
  const t = today()
  return new Set(PRESETS.filter((p) => isSameDraft(draft.value, p.range(t))).map((p) => p.key))
})

// Any draft change resyncs every input, including those whose own value is unchanged
watch(draft, () => {
  dateInputRefs.value?.forEach((i) => i.reset())
  timeInputRefs.value?.forEach((i) => i.reset())
  dateError.value = ''
  timeError.value = ''
})

// Every draft change except a day click ends the click cycle
function update(next: RangeDraft) {
  cycle.value = null
  draft.value = next
}

function onPreset(range: (t: PlainDate) => RangeDraft) {
  const next = range(today())
  viewMonth.value = monthOf(next.end!.date)
  update(next)
}

function onDayClick(date: PlainDate) {
  const r = advanceClickCycle(cycle.value, draft.value, date)
  draft.value = r.draft
  cycle.value = r.cycle
}

function onDragSelect(from: PlainDate, to: PlainDate) {
  update(dragRange(draft.value, from, to))
}

function validateDate(side: Side) {
  return (date: PlainDate | null) => {
    const next = setSideDate(draft.value, side, date)
    if (next.start && next.end && compareDate(next.start.date, next.end.date) > 0) {
      return '开始日不能晚于结束日'
    }
    return ''
  }
}

function onDateCommit(side: Side, date: PlainDate | null) {
  if (date) viewMonth.value = monthOf(date)
  update(normalize(setSideDate(draft.value, side, date)))
}

function withTime(side: Side, time: TimeOfDay): RangeDraft {
  const ep = draft.value[side]!
  return { ...draft.value, [side]: { date: ep.date, time } }
}

function validateTime(side: Side) {
  return (time: TimeOfDay) => {
    const { start, end } = withTime(side, time)
    if (
      start &&
      end &&
      isSameDate(start.date, end.date) &&
      timeSeconds(start.time) > timeSeconds(end.time)
    ) {
      return '开始时间不能晚于结束时间'
    }
    return ''
  }
}

function onTimeCommit(side: Side, time: TimeOfDay) {
  update(withTime(side, time))
}

function resetCycle() {
  cycle.value = null
}

defineExpose({ dragging, resetCycle })
</script>

<template>
  <div class="flex flex-col">
    <div class="flex flex-wrap gap-1 px-3 py-2.5">
      <button
        v-for="p in PRESETS"
        :key="p.key"
        type="button"
        :title="p.title"
        class="cursor-pointer rounded-md border px-2 py-1 text-xs transition-colors"
        :class="
          activePresets.has(p.key)
            ? 'border-transparent bg-accent-faint font-medium text-accent-ink'
            : 'border-line bg-surface-0 text-ink-muted hover:bg-surface-100 hover:text-ink'
        "
        @click="onPreset(p.range)"
      >
        {{ p.label }}
      </button>
    </div>

    <div class="border-t border-line-soft px-3 py-2.5">
      <div class="flex items-end gap-1.5">
        <template v-for="(s, i) in SIDES" :key="s.side">
          <span v-if="i > 0" class="pb-2 text-ink-faint">→</span>
          <div class="flex min-w-0 flex-1 flex-col gap-1">
            <span class="text-2xs font-medium uppercase tracking-[0.03em] text-ink-muted">{{
              s.dateLabel
            }}</span>
            <DateTextInput
              ref="dateInputRefs"
              :model-value="draft[s.side]?.date ?? null"
              :validate="validateDate(s.side)"
              @update:model-value="onDateCommit(s.side, $event)"
              @error="dateError = $event"
              @focus-date="viewMonth = monthOf($event)"
            />
          </div>
        </template>
      </div>
      <div v-if="dateError" class="mt-1.5 text-sm text-err">{{ dateError }}</div>
    </div>

    <div class="border-t border-line-soft px-3 py-2.5">
      <RangeCalendar
        ref="calendarRef"
        v-model:view-month="viewMonth"
        :start="draft.start?.date ?? null"
        :end="draft.end?.date ?? null"
        @day-click="onDayClick"
        @drag-select="onDragSelect"
      />
    </div>

    <div class="border-t border-line-soft px-3 py-2.5">
      <div class="flex items-end gap-1.5">
        <template v-for="(s, i) in SIDES" :key="s.side">
          <span v-if="i > 0" class="pb-2 text-ink-faint">→</span>
          <div class="flex min-w-0 flex-1 flex-col gap-1">
            <span class="text-2xs font-medium uppercase tracking-[0.03em] text-ink-muted">{{
              s.timeLabel
            }}</span>
            <TimeOfDayInput
              ref="timeInputRefs"
              :model-value="draft[s.side]?.time ?? null"
              :default-value="DEFAULT_TIME[s.side]"
              :validate="validateTime(s.side)"
              @update:model-value="onTimeCommit(s.side, $event)"
              @error="timeError = $event"
            />
          </div>
        </template>
      </div>
      <div v-if="timeError" class="mt-1.5 text-sm text-err">{{ timeError }}</div>
    </div>
  </div>
</template>
