<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { autoUpdate, flip, offset, shift, useFloating } from '@floating-ui/vue'
import DateRangePanel from './DateRangePanel.vue'
import Icon from './icons/Icon.vue'
import {
  DEFAULT_TIME,
  draftToValue,
  formatDate,
  formatTime,
  isSameTime,
  valueToDraft,
  type Endpoint,
  type RangeDraft,
  type Side,
  type TimeRangeValue,
} from '@/lib/dateRange'

const props = defineProps<{
  modelValue: TimeRangeValue
}>()

const emit = defineEmits<{
  'update:modelValue': [TimeRangeValue]
}>()

const open = ref(false)
const referenceRef = useTemplateRef<HTMLElement>('referenceRef')
const floatingRef = useTemplateRef<HTMLElement>('floatingRef')
const panelRef = useTemplateRef<InstanceType<typeof DateRangePanel>>('panelRef')

const initial = valueToDraft(props.modelValue)
const draft = ref<RangeDraft>(initial.draft)
// modelValue holds an unparseable value, treated as unset
const invalid = ref(initial.invalid)

const { floatingStyles } = useFloating(referenceRef, floatingRef, {
  placement: 'bottom-start',
  strategy: 'fixed',
  whileElementsMounted: autoUpdate,
  middleware: [offset(4), flip({ padding: 8 }), shift({ padding: 8 })],
})

const sameValue = (a: TimeRangeValue, b: TimeRangeValue) =>
  a.startAt === b.startAt && a.endAt === b.endAt

function setDraft(next: RangeDraft) {
  draft.value = next
  invalid.value = false
  const v = draftToValue(next)
  if (!sameValue(v, props.modelValue)) emit('update:modelValue', v)
}

// Reparse only when the value changed from outside (route query, filter removed)
watch(
  () => props.modelValue,
  (v) => {
    if (sameValue(v, draftToValue(draft.value))) return
    const parsed = valueToDraft(v)
    draft.value = parsed.draft
    invalid.value = parsed.invalid
    panelRef.value?.resetCycle()
  },
)

function sideSummary(ep: Endpoint | null, side: Side): string {
  if (!ep) return '不限'
  if (isSameTime(ep.time, DEFAULT_TIME[side])) return formatDate(ep.date)
  return `${formatDate(ep.date)} ${formatTime(ep.time)}`
}

const empty = computed(() => !draft.value.start && !draft.value.end)
const summary = computed(() =>
  empty.value
    ? '不限时间'
    : `${sideSummary(draft.value.start, 'start')} → ${sideSummary(draft.value.end, 'end')}`,
)

function close() {
  open.value = false
}

function onDocMouseDown(e: MouseEvent) {
  const t = e.target as Node
  if (floatingRef.value?.contains(t)) return
  if (referenceRef.value?.contains(t)) return
  // Time segment menus are teleported to body as well
  if (t instanceof Element && t.closest('[data-floating-menu]')) return
  close()
}

function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Escape') return
  // An open menu closes itself; during a drag Esc cancels the drag
  if (document.querySelector('[data-floating-menu]')) return
  if (panelRef.value?.dragging) return
  close()
}

// The panel unmounts on close, which ends its click cycle
watch(open, (v) => {
  if (v) {
    document.addEventListener('mousedown', onDocMouseDown, true)
    document.addEventListener('keydown', onKeydown)
  } else {
    document.removeEventListener('mousedown', onDocMouseDown, true)
    document.removeEventListener('keydown', onKeydown)
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocMouseDown, true)
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div
    ref="referenceRef"
    class="inline-flex min-w-56 items-center gap-1 rounded-md border bg-surface-0 pr-1 text-sm transition-colors"
    :class="
      invalid
        ? 'border-err'
        : open
          ? 'border-accent ring-[3px] ring-accent/20'
          : 'border-line hover:border-surface-300'
    "
    :title="invalid ? '时间范围无法解析，已按未选处理' : undefined"
  >
    <button
      type="button"
      aria-haspopup="dialog"
      :aria-expanded="open"
      class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 rounded-md border-0 bg-transparent py-1.5 pl-2 text-left focus-visible:outline-2 focus-visible:outline-accent"
      @click="open = !open"
    >
      <Icon name="calendar" class="flex-none text-ink-muted" />
      <span class="truncate font-mono" :class="empty ? 'text-ink-faint' : 'text-ink'">{{
        summary
      }}</span>
    </button>
    <button
      v-if="!empty"
      type="button"
      title="清除"
      aria-label="清除"
      class="inline-flex flex-none cursor-pointer items-center justify-center rounded border-0 bg-transparent p-0.5 text-ink-faint transition-colors hover:bg-surface-100 hover:text-ink"
      @click="setDraft({ start: null, end: null })"
    >
      <Icon name="close-sm" :size="12" />
    </button>
  </div>

  <Teleport to="body">
    <div
      v-if="open"
      ref="floatingRef"
      role="dialog"
      aria-label="选择时间范围"
      class="z-[1000] w-[24rem] rounded-xl border border-line bg-surface-0 text-ink shadow-lg"
      :style="floatingStyles"
    >
      <DateRangePanel ref="panelRef" :model-value="draft" @update:model-value="setDraft" />
    </div>
  </Teleport>
</template>
