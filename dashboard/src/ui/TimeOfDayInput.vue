<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import IconButton from './IconButton.vue'
import Icon from './icons/Icon.vue'
import TimeSegmentInput from './TimeSegmentInput.vue'
import { formatTime, isSameTime, type TimeOfDay } from '@/lib/dateRange'

const props = defineProps<{
  // null when this side is unset; the whole input is disabled
  modelValue: TimeOfDay | null
  defaultValue: TimeOfDay
  // Returns an error message, or '' when valid
  validate: (t: TimeOfDay) => string
}>()

const emit = defineEmits<{
  'update:modelValue': [TimeOfDay]
  error: [string]
}>()

type Field = keyof TimeOfDay

const SEGMENTS: { field: Field; label: string; options: number[]; max: number }[] = [
  { field: 'hour', label: '小时', options: Array.from({ length: 24 }, (_, i) => i), max: 23 },
  { field: 'minute', label: '分钟', options: [0, 15, 30, 45], max: 59 },
  { field: 'second', label: '秒', options: [0, 59], max: 59 },
]

const segmentRefs = useTemplateRef<InstanceType<typeof TimeSegmentInput>[]>('segmentRefs')

function apply(t: TimeOfDay): string {
  const err = props.validate(t)
  if (!err) emit('update:modelValue', t)
  return err
}

function submitter(field: Field) {
  return (value: number) => (props.modelValue ? apply({ ...props.modelValue, [field]: value }) : '')
}

const canReset = computed(
  () => !!props.modelValue && !isSameTime(props.modelValue, props.defaultValue),
)

function onReset() {
  const err = apply({ ...props.defaultValue })
  emit('error', err)
}

function reset() {
  segmentRefs.value?.forEach((s) => s.reset())
}

defineExpose({ reset })
</script>

<template>
  <div class="flex items-center gap-0.5">
    <template v-for="(seg, i) in SEGMENTS" :key="seg.field">
      <span v-if="i > 0" class="text-ink-faint">:</span>
      <TimeSegmentInput
        ref="segmentRefs"
        :model-value="modelValue ? modelValue[seg.field] : null"
        :options="seg.options"
        :max="seg.max"
        :default-value="defaultValue[seg.field]"
        :label="seg.label"
        :submit="submitter(seg.field)"
        @error="emit('error', $event)"
      />
    </template>
    <IconButton
      size="sm"
      class="ml-1"
      :disabled="!canReset"
      :title="`重置为 ${formatTime(defaultValue)}`"
      :aria-label="`重置为 ${formatTime(defaultValue)}`"
      @mousedown.prevent
      @click="onReset"
    >
      <Icon name="close-sm" :size="12" />
    </IconButton>
  </div>
</template>
