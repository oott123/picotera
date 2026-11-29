<script setup lang="ts">
import { computed, ref } from 'vue'
import Icon from './icons/Icon.vue'
import { formatDate, parseDateText, type PlainDate } from '@/lib/dateRange'

const props = defineProps<{
  modelValue: PlainDate | null
  // Checks beyond the format (e.g. start not after end); returns an error message or ''
  validate: (d: PlainDate | null) => string
}>()

const emit = defineEmits<{
  'update:modelValue': [PlainDate | null]
  error: [string]
  focusDate: [PlainDate]
}>()

// null means not edited: the input shows the current value
const editText = ref<string | null>(null)
const invalid = ref(false)

const shownText = computed(() => (props.modelValue ? formatDate(props.modelValue) : ''))
const text = computed(() => editText.value ?? shownText.value)

function clearError() {
  if (!invalid.value) return
  invalid.value = false
  emit('error', '')
}

function fail(message: string) {
  invalid.value = true
  emit('error', message)
}

function submit(date: PlainDate | null) {
  const err = props.validate(date)
  if (err) return fail(err)
  editText.value = null
  clearError()
  emit('update:modelValue', date)
}

function commit() {
  if (editText.value === null) return
  if (editText.value === shownText.value) {
    editText.value = null
    clearError()
    return
  }
  const parsed = parseDateText(editText.value)
  if (!parsed.ok) return fail(parsed.error)
  submit(parsed.date)
}

function onFocus() {
  if (props.modelValue) emit('focusDate', props.modelValue)
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter') {
    e.preventDefault()
    commit()
  } else if (e.key === 'Escape' && text.value !== shownText.value) {
    // Keep the popover open
    e.stopPropagation()
    editText.value = null
    clearError()
  }
}

function onClear() {
  editText.value = ''
  submit(null)
}

function reset() {
  editText.value = null
  invalid.value = false
}

defineExpose({ reset })
</script>

<template>
  <div
    class="flex items-center gap-1 rounded-md border bg-surface-0 px-2 py-1.5 transition-colors focus-within:ring-[3px]"
    :class="
      invalid
        ? 'border-err focus-within:border-err focus-within:ring-err/20'
        : 'border-line hover:border-surface-300 focus-within:border-accent focus-within:ring-accent/20'
    "
  >
    <input
      type="text"
      placeholder="不限"
      spellcheck="false"
      autocomplete="off"
      :value="text"
      class="w-0 min-w-0 flex-1 border-0 bg-transparent font-mono text-sm text-ink outline-none placeholder:text-ink-faint"
      @input="editText = ($event.target as HTMLInputElement).value"
      @focus="onFocus"
      @blur="commit"
      @keydown="onKeydown"
    />
    <button
      v-if="text !== ''"
      type="button"
      title="清除"
      aria-label="清除"
      class="inline-flex flex-none cursor-pointer items-center justify-center rounded border-0 bg-transparent p-0.5 text-ink-faint transition-colors hover:bg-surface-100 hover:text-ink"
      @mousedown.prevent
      @click="onClear"
    >
      <Icon name="close-sm" :size="12" />
    </button>
  </div>
</template>
