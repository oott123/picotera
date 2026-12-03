<script setup lang="ts">
import { computed, ref } from 'vue'
import { useMutation, useQueryClient } from '@tanstack/vue-query'
import { SidePanel, Button, Input, Field, Select } from '@/ui'
import PricingEditor from '@/components/PricingEditor.vue'
import AnnotationsEditor from '@/components/AnnotationsEditor.vue'
import type { InputModality, ModelView, Pricing, ReasoningEffort } from '@/api'
import { invalidateModels, upsertModel } from '@/api/client'
import { inputModalityOptions, reasoningEffortOptions } from '@/utils/modelMetadata'

const emit = defineEmits<{ close: [] }>()
const props = defineProps<{
  model?: ModelView
  defaultName?: string
  lockedName?: boolean
  onSave?: () => void
}>()
const queryClient = useQueryClient()

// 未知 and 不支持 exclude each other and every effort; with nothing checked,
// 未知 is.
type ReasoningState = 'unknown' | 'unsupported'

const reasoningStateOptions: { value: ReasoningState; label: string }[] = [
  { value: 'unknown', label: '未知' },
  { value: 'unsupported', label: '不支持' },
]

const initialEfforts = props.model?.reasoningEfforts

const isEdit = !!props.model
const form = ref({
  name: props.model?.name ?? props.defaultName ?? '',
  disabled: props.model?.disabled ?? false,
  pricing: (props.model?.pricing ?? null) as Pricing | null,
  contextTokens: props.model?.contextTokens?.toString() ?? '',
  maxInputTokens: props.model?.maxInputTokens?.toString() ?? '',
  maxOutputTokens: props.model?.maxOutputTokens?.toString() ?? '',
  inputModalities: [...(props.model?.inputModalities ?? [])] as InputModality[],
  reasoningState: (initialEfforts == null
    ? 'unknown'
    : initialEfforts.length === 0
      ? 'unsupported'
      : null) as ReasoningState | null,
  reasoningEfforts: [...(initialEfforts ?? [])] as ReasoningEffort[],
  defaultReasoningEffort: (props.model?.defaultReasoningEffort ?? '') as ReasoningEffort | '',
  annotations: { ...props.model?.annotations } as Record<string, string>,
})

const tokenFields = [
  { key: 'contextTokens', label: '上下文长度' },
  { key: 'maxInputTokens', label: '最大输入 tokens' },
  { key: 'maxOutputTokens', label: '最大输出 tokens' },
] as const

// Empty is unknown (undefined); anything but a positive int32 is invalid (null).
function parseTokenLimit(raw: string): number | undefined | null {
  if (raw === '') return undefined
  if (!/^[1-9]\d*$/.test(raw)) return null
  const n = Number(raw)
  return n <= 2147483647 ? n : null
}

function toggleReasoningState(state: ReasoningState, checked: boolean) {
  form.value.reasoningState = checked ? state : 'unknown'
  form.value.reasoningEfforts = []
}

function toggleReasoningEffort(effort: ReasoningEffort, checked: boolean) {
  const efforts = form.value.reasoningEfforts.filter((e) => e !== effort)
  form.value.reasoningEfforts = checked ? [...efforts, effort] : efforts
  form.value.reasoningState = form.value.reasoningEfforts.length ? null : 'unknown'
}

// Only the checked efforts can be the default, in effort order.
const defaultReasoningEffortOptions = computed(() => [
  { value: '', label: '未知' },
  ...reasoningEffortOptions
    .filter((e) => form.value.reasoningEfforts.includes(e))
    .map((e) => ({ value: e, label: e })),
])

const saving = ref(false)
const error = ref('')
const saveMutation = useMutation({
  mutationFn: upsertModel,
  onSuccess: () => invalidateModels(queryClient),
})

async function submit() {
  error.value = ''
  const body: ModelView = {
    name: form.value.name,
    disabled: form.value.disabled,
    annotations: form.value.annotations,
    ...(form.value.pricing ? { pricing: form.value.pricing } : {}),
  }
  for (const field of tokenFields) {
    const n = parseTokenLimit(form.value[field.key])
    if (n === null) {
      error.value = `${field.label}必须是正整数`
      return
    }
    if (n !== undefined) body[field.key] = n
  }
  const modalities = inputModalityOptions
    .map((o) => o.value)
    .filter((m) => form.value.inputModalities.includes(m))
  if (modalities.length) body.inputModalities = modalities
  if (form.value.reasoningState === 'unsupported') body.reasoningEfforts = []
  if (form.value.reasoningState === null) {
    const efforts = reasoningEffortOptions.filter((e) => form.value.reasoningEfforts.includes(e))
    const def = form.value.defaultReasoningEffort
    if (def !== '' && !efforts.includes(def)) {
      error.value = '默认推理强度必须是已勾选的档位'
      return
    }
    body.reasoningEfforts = efforts
    if (def !== '') body.defaultReasoningEffort = def
  }
  saving.value = true
  try {
    await saveMutation.mutateAsync(body)
    props.onSave?.()
    emit('close')
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : '操作失败'
  }
  saving.value = false
}
</script>

<template>
  <SidePanel
    :title="isEdit ? form.name || '模型' : '新增模型'"
    :kicker="isEdit ? '编辑模型' : lockedName ? '新增模型 · 来自上游' : '模型'"
    @close="emit('close')"
  >
    <form id="model-form" class="flex flex-col gap-4" @submit.prevent="submit">
      <Field label="名称">
        <Input
          v-model="form.name"
          required
          placeholder="例如 gpt-4o"
          :disabled="isEdit || lockedName"
        />
      </Field>
      <Field label="定价" as="div">
        <PricingEditor v-model="form.pricing" />
      </Field>
      <Field v-for="field in tokenFields" :key="field.key" :label="field.label">
        <Input v-model="form[field.key]" inputmode="numeric" placeholder="未知" />
      </Field>
      <Field label="输入模态" as="div">
        <div class="flex flex-wrap gap-x-4 gap-y-2">
          <label
            v-for="option in inputModalityOptions"
            :key="option.value"
            class="inline-flex items-center gap-2 text-sm cursor-pointer"
          >
            <input
              v-model="form.inputModalities"
              type="checkbox"
              :value="option.value"
              class="cursor-pointer"
            />
            <span>{{ option.label }}</span>
          </label>
        </div>
      </Field>
      <Field label="推理强度" as="div">
        <div class="flex flex-wrap gap-x-4 gap-y-2">
          <label
            v-for="option in reasoningStateOptions"
            :key="option.value"
            class="inline-flex items-center gap-2 text-sm cursor-pointer"
          >
            <input
              type="checkbox"
              :checked="form.reasoningState === option.value"
              class="cursor-pointer"
              @change="
                toggleReasoningState(option.value, ($event.target as HTMLInputElement).checked)
              "
            />
            <span>{{ option.label }}</span>
          </label>
          <label
            v-for="effort in reasoningEffortOptions"
            :key="effort"
            class="inline-flex items-center gap-2 text-sm cursor-pointer"
          >
            <input
              type="checkbox"
              :checked="form.reasoningEfforts.includes(effort)"
              class="cursor-pointer"
              @change="toggleReasoningEffort(effort, ($event.target as HTMLInputElement).checked)"
            />
            <span class="font-mono">{{ effort }}</span>
          </label>
        </div>
      </Field>
      <Field v-if="form.reasoningEfforts.length" label="默认推理强度" as="div">
        <Select
          v-model="form.defaultReasoningEffort"
          class="w-full"
          :options="defaultReasoningEffortOptions"
          :searchable="false"
        />
      </Field>
      <Field label="状态" as="div">
        <label class="inline-flex items-center gap-2 text-sm cursor-pointer">
          <input v-model="form.disabled" type="checkbox" class="cursor-pointer" />
          <span>禁用此模型（不参与调度）</span>
        </label>
      </Field>
      <Field label="标注" as="div">
        <AnnotationsEditor v-model="form.annotations" />
      </Field>
    </form>

    <template v-if="error" #error>{{ error }}</template>

    <template #footer>
      <Button variant="ghost" @click="emit('close')">取消</Button>
      <Button type="submit" form="model-form" :disabled="saving">
        {{ saving ? '保存中…' : isEdit ? '更新' : '创建' }}
      </Button>
    </template>
  </SidePanel>
</template>
