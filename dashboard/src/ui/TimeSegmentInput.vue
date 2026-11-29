<script setup lang="ts">
import { computed, ref } from 'vue'
import SelectMenu, { type SelectOption } from './SelectMenu.vue'

const props = defineProps<{
  // null when this side is unset; the segment is disabled
  modelValue: number | null
  options: readonly number[]
  max: number
  // Committed when the text is cleared
  defaultValue: number
  // Used in the error message
  label: string
  // Validates and applies the value; returns an error message or ''
  submit: (value: number) => string
}>()

const emit = defineEmits<{ error: [string] }>()

const pad = (n: number) => String(n).padStart(2, '0')

// null means not edited: the input shows the current value
const editText = ref<string | null>(null)
const invalid = ref(false)

const shownText = computed(() => (props.modelValue === null ? '--' : pad(props.modelValue)))
const text = computed(() => editText.value ?? shownText.value)
const selectOptions = computed<SelectOption<number>[]>(() =>
  props.options.map((v) => ({ value: v, label: pad(v) })),
)

function fail(message: string) {
  invalid.value = true
  emit('error', message)
}

function apply(value: number) {
  const err = props.submit(value)
  if (err) return fail(err)
  editText.value = null
  if (invalid.value) {
    invalid.value = false
    emit('error', '')
  }
}

function commit() {
  if (props.modelValue === null || editText.value === null) return
  const t = editText.value
  if (t === shownText.value) {
    editText.value = null
    if (invalid.value) {
      invalid.value = false
      emit('error', '')
    }
    return
  }
  if (t === '') return apply(props.defaultValue)
  if (!/^\d{1,2}$/.test(t) || Number(t) > props.max) {
    return fail(`${props.label}应为 0–${props.max} 的整数`)
  }
  apply(Number(t))
}

function onPick(value: number | '') {
  if (value === '') return
  apply(value)
}

function onFocus(e: FocusEvent, show: () => void) {
  show()
  ;(e.target as HTMLInputElement).select()
}

function onClick(open: boolean, show: () => void) {
  if (!open) show()
}

function onInput(e: Event, open: boolean, close: () => void) {
  editText.value = (e.target as HTMLInputElement).value
  if (open) close()
}

// Focus moving into the menu (or nowhere, as in Safari) leaves closing to SelectMenu's
// outside-click handling; focus moving to another control closes the menu here.
function onBlur(e: FocusEvent, close: () => void) {
  commit()
  const next = e.relatedTarget as Element | null
  if (next && !next.closest('[data-floating-menu]')) close()
}

function onKeydown(e: KeyboardEvent, open: boolean, show: () => void) {
  // While the menu is open SelectMenu handles Enter / Esc / arrows on document
  if (open) return
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    show()
  } else if (e.key === 'Enter') {
    e.preventDefault()
    commit()
  } else if (e.key === 'Escape' && text.value !== shownText.value) {
    e.stopPropagation()
    editText.value = null
    if (invalid.value) {
      invalid.value = false
      emit('error', '')
    }
  }
}

function reset() {
  editText.value = null
  invalid.value = false
}

defineExpose({ reset })
</script>

<template>
  <SelectMenu
    :model-value="modelValue ?? ''"
    :options="selectOptions"
    :disabled="modelValue === null"
    floating-class="font-mono"
    @update:model-value="onPick"
  >
    <template #trigger="{ open, show, close }">
      <input
        type="text"
        inputmode="numeric"
        maxlength="2"
        spellcheck="false"
        autocomplete="off"
        :aria-label="label"
        :value="text"
        :disabled="modelValue === null"
        class="w-8 rounded-md border bg-surface-0 py-1.5 text-center font-mono text-sm text-ink transition-colors focus:outline-none focus:ring-[3px] disabled:cursor-not-allowed disabled:opacity-55"
        :class="
          invalid
            ? 'border-err focus:border-err focus:ring-err/20'
            : 'border-line hover:border-surface-300 focus:border-accent focus:ring-accent/20'
        "
        @focus="onFocus($event, show)"
        @click="onClick(open, show)"
        @input="onInput($event, open, close)"
        @blur="onBlur($event, close)"
        @keydown="onKeydown($event, open, show)"
      />
    </template>
  </SelectMenu>
</template>
