<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import type { InputModality, ModelMetadataMatchCandidate, ModelView, PricingTier } from '@/api'
import {
  invalidateModels,
  matchModelMetadata,
  refreshModelMetadata,
  upsertModel,
} from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import { useCurrencyContext } from '@/composables/useCurrencyContext'
import { formatInputModality, formatReasoningEfforts } from '@/utils/modelMetadata'
import {
  Button,
  DataTable,
  Input,
  MoneyDisplay,
  SidePanel,
  StateText,
  Td,
  Th,
  Tr,
  Icon,
} from '@/ui'

const props = defineProps<{
  model: ModelView
  onSave?: () => void
}>()

const emit = defineEmits<{ close: [] }>()

const queryClient = useQueryClient()
const error = ref('')
const selectedIndex = ref(0)
const query = ref(props.model.name)
// The name candidates are matched and diffed against; follows query after
// a pause in typing, and falls back to the model's own name when query is empty.
const matchName = ref(props.model.name)
let matchTimer: ReturnType<typeof setTimeout> | undefined
watch(query, (value) => {
  clearTimeout(matchTimer)
  matchTimer = setTimeout(() => {
    matchName.value = value === '' ? props.model.name : value
  }, 300)
})
watch(matchName, () => {
  selectedIndex.value = 0
})
onBeforeUnmount(() => clearTimeout(matchTimer))
const candidatesQuery = useQuery({
  queryKey: computed(() => queryKeys.modelMetadataMatches.model(matchName.value)),
  queryFn: () => matchModelMetadata(matchName.value),
})
const refreshMutation = useMutation({ mutationFn: refreshModelMetadata })
const saveMutation = useMutation({
  mutationFn: upsertModel,
  onSuccess: () => invalidateModels(queryClient),
})
const candidates = computed<ModelMetadataMatchCandidate[]>(() => candidatesQuery.data.value ?? [])
const loading = computed(() => candidatesQuery.isLoading.value || candidatesQuery.isFetching.value)
const refreshing = computed(() => refreshMutation.isPending.value)
const saving = computed(() => saveMutation.isPending.value)

const selected = computed(() => candidates.value[selectedIndex.value] ?? null)
const currentPricing = computed(() => {
  const pricing = props.model.pricing
  return pricing?.tiers?.length ? pricing : null
})
const hasCurrentPricing = computed(() => currentPricing.value !== null)
const targetPricing = computed(() => {
  const pricing = selected.value?.pricing
  return pricing?.tiers?.length ? pricing : null
})
const comparisonTiers = computed(() => {
  const currentTiers = currentPricing.value?.tiers ?? []
  const targetTiers = targetPricing.value?.tiers ?? []
  const minInputTokens = Array.from(
    new Set([
      ...currentTiers.map((tier) => tier.minInputTokens),
      ...targetTiers.map((tier) => tier.minInputTokens),
    ]),
  ).sort((a, b) => a - b)
  return minInputTokens.map((minTokens) => ({
    current: currentTiers.find((tier) => tier.minInputTokens === minTokens) ?? null,
    target: targetTiers.find((tier) => tier.minInputTokens === minTokens) ?? null,
  }))
})

const priceFields: { key: keyof PricingTier; label: string }[] = [
  { key: 'input', label: '输入' },
  { key: 'output', label: '输出' },
  { key: 'cacheRead', label: '缓存读取' },
  { key: 'cacheWrite', label: '缓存写入' },
  { key: 'cacheWrite1h', label: '1h 缓存写入' },
  { key: 'implicitCacheRead', label: '隐式缓存读取' },
]
const currency = useCurrencyContext()

function hasEqualPrices(keyA: keyof PricingTier, keyB: keyof PricingTier) {
  const pricingList = [currentPricing.value, targetPricing.value].filter(
    (pricing): pricing is NonNullable<typeof pricing> => pricing != null,
  )
  return pricingList.every((pricing) =>
    (pricing.tiers ?? []).every((tier) => tier[keyA] === tier[keyB]),
  )
}

const visiblePriceFields = computed(() =>
  priceFields.filter((field) => {
    if (field.key === 'cacheWrite1h') return !hasEqualPrices('cacheWrite', field.key)
    if (field.key === 'implicitCacheRead') return !hasEqualPrices('cacheRead', field.key)
    return true
  }),
)

type PriceComparison = 'higher' | 'lower' | 'same' | 'none'

function comparePrice(
  current: PricingTier | null,
  target: PricingTier | null,
  key: keyof PricingTier,
): PriceComparison {
  const currentCurrency = currentPricing.value?.currency
  const targetCurrency = targetPricing.value?.currency
  if (!current || !target || !currentCurrency || !targetCurrency) return 'none'
  const currentValue = current[key]
  const targetValue = target[key]
  const converted = currency.convertTo(currentValue, currentCurrency, targetCurrency)
  if (currentCurrency !== targetCurrency && !converted.converted) {
    return 'none'
  }
  if (targetValue > converted.amount) return 'higher'
  if (targetValue < converted.amount) return 'lower'
  return 'same'
}

function formatTierThreshold(tier: { current: PricingTier | null; target: PricingTier | null }) {
  const current = tier.current?.minInputTokens
  const target = tier.target?.minInputTokens
  if (current != null && current === target) return `≥ ${current.toLocaleString()} 输入 tokens`
  return `当前 ≥ ${current?.toLocaleString() ?? '—'} · 目标 ≥ ${target?.toLocaleString() ?? '—'} 输入 tokens`
}

type MetadataRow = {
  label: string
  current: string
  target: string
}

function formatTokens(n: number | undefined) {
  return n == null ? '—' : n.toLocaleString()
}

function formatModalities(list: InputModality[] | null | undefined) {
  return list?.length ? list.map(formatInputModality).join('、') : '—'
}

const hasCurrentMetadata = computed(() => {
  const m = props.model
  return (
    m.contextTokens != null ||
    m.maxInputTokens != null ||
    m.maxOutputTokens != null ||
    !!m.inputModalities?.length ||
    m.reasoningEfforts != null ||
    m.defaultReasoningEffort != null
  )
})

const metadataRows = computed<MetadataRow[]>(() => {
  const current = props.model
  const target = selected.value
  return [
    {
      label: '上下文长度',
      current: formatTokens(current.contextTokens),
      target: formatTokens(target?.contextTokens),
    },
    {
      label: '最大输入 tokens',
      current: formatTokens(current.maxInputTokens),
      target: formatTokens(target?.maxInputTokens),
    },
    {
      label: '最大输出 tokens',
      current: formatTokens(current.maxOutputTokens),
      target: formatTokens(target?.maxOutputTokens),
    },
    {
      label: '输入模态',
      current: formatModalities(current.inputModalities),
      target: formatModalities(target?.inputModalities),
    },
    {
      label: '可用推理强度',
      current: formatReasoningEfforts(current.reasoningEfforts),
      target: formatReasoningEfforts(target?.reasoningEfforts),
    },
    {
      label: '默认推理强度',
      current: current.defaultReasoningEffort ?? '—',
      target: target?.defaultReasoningEffort ?? '—',
    },
  ]
})

type DiffSegment = {
  text: string
  // replace: one separator swapped for another; text is the candidate's.
  kind: 'same' | 'insert' | 'delete' | 'replace'
}

// Letters, digits and each separator are separate tokens, so a diff never
// marks half a word.
const MODEL_NAME_TOKEN = /\p{L}+|\p{N}+|[^\p{L}\p{N}]/gu

function tokenizeModelName(name: string): string[] {
  return name.match(MODEL_NAME_TOKEN) ?? []
}

function diffModelName(candidateName: string): DiffSegment[] {
  const from = tokenizeModelName(matchName.value)
  const to = tokenizeModelName(candidateName)
  const width = to.length + 1
  const dp = Array((from.length + 1) * width).fill(0) as number[]
  const at = (i: number, j: number) => dp[i * width + j] ?? 0
  const set = (i: number, j: number, value: number) => {
    dp[i * width + j] = value
  }

  for (let i = 0; i <= from.length; i++) set(i, 0, i)
  for (let j = 0; j <= to.length; j++) set(0, j, j)

  for (let i = 1; i <= from.length; i++) {
    for (let j = 1; j <= to.length; j++) {
      if (from[i - 1] === to[j - 1]) {
        set(i, j, at(i - 1, j - 1))
      } else {
        set(i, j, Math.min(at(i - 1, j), at(i, j - 1)) + 1)
      }
    }
  }

  const out: DiffSegment[] = []
  let i = from.length
  let j = to.length
  while (i > 0 || j > 0) {
    const fromToken = i > 0 ? from[i - 1] : undefined
    const toToken = j > 0 ? to[j - 1] : undefined
    if (fromToken !== undefined && toToken !== undefined && fromToken === toToken) {
      pushDiff(out, fromToken, 'same')
      i--
      j--
    } else if (toToken !== undefined && (i === 0 || at(i, j - 1) <= at(i - 1, j))) {
      pushDiff(out, toToken, 'insert')
      j--
    } else if (fromToken !== undefined) {
      pushDiff(out, fromToken, 'delete')
      i--
    } else {
      break
    }
  }

  return mergeSeparatorReplacements(out.reverse())
}

const SEPARATOR = /^[^\p{L}\p{N}]$/u

// Folds an adjacent delete + insert of one separator each (e.g. `.` → `-`) into
// a single replace segment, so the swap takes one character instead of two.
function mergeSeparatorReplacements(segments: DiffSegment[]): DiffSegment[] {
  const out: DiffSegment[] = []
  for (let k = 0; k < segments.length; k++) {
    const a = segments[k]
    const b = segments[k + 1]
    if (
      a &&
      b &&
      SEPARATOR.test(a.text) &&
      SEPARATOR.test(b.text) &&
      ((a.kind === 'delete' && b.kind === 'insert') || (a.kind === 'insert' && b.kind === 'delete'))
    ) {
      out.push({ text: a.kind === 'insert' ? a.text : b.text, kind: 'replace' })
      k++
    } else if (a) {
      out.push(a)
    }
  }
  return out
}

function pushDiff(out: DiffSegment[], text: string, kind: DiffSegment['kind']) {
  const last = out[out.length - 1]
  if (last?.kind === kind) {
    last.text = text + last.text
    return
  }
  out.push({ text, kind })
}

async function updateOnline() {
  error.value = ''
  try {
    await refreshMutation.mutateAsync()
    // Every cached candidate list was matched against the old catalog; the
    // active one here refetches as part of the invalidation.
    await queryClient.invalidateQueries({ queryKey: queryKeys.modelMetadataMatches.all })
    if (candidatesQuery.error.value) throw candidatesQuery.error.value
    selectedIndex.value = candidates.value.length ? 0 : -1
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : '在线更新模型元数据失败'
  }
}

async function save() {
  const candidate = selected.value
  if (!candidate) return
  error.value = ''
  // A field the candidate lacks stays out of the body, which the full-replace
  // PUT writes as unknown.
  const body: ModelView = {
    name: props.model.name,
    disabled: props.model.disabled ?? false,
    annotations: props.model.annotations ?? {},
  }
  if (candidate.pricing) body.pricing = candidate.pricing
  if (candidate.contextTokens != null) body.contextTokens = candidate.contextTokens
  if (candidate.maxInputTokens != null) body.maxInputTokens = candidate.maxInputTokens
  if (candidate.maxOutputTokens != null) body.maxOutputTokens = candidate.maxOutputTokens
  if (candidate.inputModalities) body.inputModalities = candidate.inputModalities
  if (candidate.reasoningEfforts != null) body.reasoningEfforts = candidate.reasoningEfforts
  if (candidate.defaultReasoningEffort != null) {
    body.defaultReasoningEffort = candidate.defaultReasoningEffort
  }
  try {
    await saveMutation.mutateAsync(body)
    props.onSave?.()
    emit('close')
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : '保存模型元数据失败'
  }
}
</script>

<template>
  <SidePanel :title="model.name" kicker="匹配元数据" @close="emit('close')">
    <section class="flex flex-col gap-2 mb-4">
      <span class="text-xs font-medium text-ink-muted uppercase tracking-[0.03em]">匹配名称</span>
      <Input v-model="query" mono size="sm" :placeholder="model.name" />
    </section>

    <section class="flex flex-col gap-2">
      <div class="flex items-baseline justify-between">
        <span class="text-xs font-medium text-ink-muted uppercase tracking-[0.03em]">候选</span>
        <span class="text-xs text-ink-faint tabular-nums">{{ candidates.length }}</span>
      </div>

      <StateText v-if="loading" compact>匹配中…</StateText>
      <StateText v-else-if="!candidates.length" compact>没有找到候选</StateText>
      <DataTable v-else>
        <thead>
          <tr>
            <Th>模型</Th>
            <Th>供应商</Th>
          </tr>
        </thead>
        <tbody>
          <Tr
            v-for="(candidate, idx) in candidates"
            :key="`${candidate.providerId}:${candidate.modelId}`"
            :selected="idx === selectedIndex"
            class="cursor-pointer"
            @click="selectedIndex = idx"
          >
            <Td>
              <div class="font-mono text-xs text-ink whitespace-normal break-all leading-[1.55]">
                <span
                  v-for="(segment, segmentIndex) in diffModelName(candidate.modelId)"
                  :key="segmentIndex"
                  :class="[
                    segment.kind === 'insert' ? 'bg-ok-faint text-ok-ink px-0.5 rounded-xs' : '',
                    segment.kind === 'delete'
                      ? 'bg-err-faint text-err-ink line-through px-0.5 rounded-xs'
                      : '',
                    segment.kind === 'replace'
                      ? 'bg-warn-faint text-warn-ink px-0.5 rounded-xs'
                      : '',
                  ]"
                  >{{ segment.text }}</span
                >
              </div>
            </Td>
            <Td>
              <span class="font-medium">{{ candidate.providerName }}</span>
            </Td>
          </Tr>
        </tbody>
      </DataTable>
    </section>

    <section v-if="selected" class="flex flex-col gap-2 mt-4">
      <span class="text-xs font-medium text-ink-muted uppercase tracking-[0.03em]">已选</span>
      <DataTable>
        <thead>
          <tr>
            <Th>模型</Th>
            <Th>供应商</Th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <Td>
              <div class="font-mono text-xs text-ink whitespace-normal break-all leading-[1.55]">
                {{ selected.modelId }}
              </div>
            </Td>
            <Td>
              <span class="font-medium">{{ selected.providerName }}</span>
            </Td>
          </tr>
        </tbody>
      </DataTable>
    </section>

    <section v-if="selected" class="flex flex-col gap-2 mt-4">
      <div class="flex items-baseline justify-between">
        <span class="text-xs font-medium text-ink-muted uppercase tracking-[0.03em]">价格对比</span>
        <span v-if="targetPricing" class="text-2xs text-ink-faint">{{
          targetPricing.currency
        }}</span>
      </div>
      <StateText v-if="!targetPricing" compact>
        {{ hasCurrentPricing ? '候选没有价格，保存后将清除当前价格' : '候选没有价格' }}
      </StateText>
      <DataTable v-else>
        <thead>
          <tr>
            <Th>价格项目</Th>
            <Th v-if="hasCurrentPricing">当前价格 · {{ currentPricing?.currency }}</Th>
            <Th>目标价格 · {{ targetPricing.currency }}</Th>
          </tr>
        </thead>
        <tbody>
          <template v-for="(tier, tierIndex) in comparisonTiers" :key="tierIndex">
            <tr>
              <td
                :colspan="hasCurrentPricing ? 3 : 2"
                class="px-4 pt-3 pb-1 text-2xs font-medium text-ink-muted uppercase tracking-[0.03em]"
              >
                阶梯 {{ tierIndex + 1 }} · {{ formatTierThreshold(tier) }}
              </td>
            </tr>
            <tr v-for="field in visiblePriceFields" :key="`${tierIndex}:${field.key}`">
              <Td>{{ field.label }}</Td>
              <Td v-if="hasCurrentPricing">
                <MoneyDisplay
                  :amount="tier.current?.[field.key] ?? null"
                  :currency="currentPricing?.currency"
                  :max-digits="6"
                />
              </Td>
              <Td>
                <span
                  :class="{
                    'text-err-ink': comparePrice(tier.current, tier.target, field.key) === 'higher',
                    'text-ok-ink': comparePrice(tier.current, tier.target, field.key) === 'lower',
                  }"
                >
                  <MoneyDisplay
                    :amount="tier.target?.[field.key] ?? null"
                    :currency="targetPricing.currency"
                    :max-digits="6"
                  />
                </span>
              </Td>
            </tr>
          </template>
        </tbody>
      </DataTable>
    </section>

    <section v-if="selected" class="flex flex-col gap-2 mt-4">
      <span class="text-xs font-medium text-ink-muted uppercase tracking-[0.03em]">元数据对比</span>
      <DataTable>
        <thead>
          <tr>
            <Th>项目</Th>
            <Th v-if="hasCurrentMetadata">当前</Th>
            <Th>目标</Th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in metadataRows" :key="row.label">
            <Td>{{ row.label }}</Td>
            <Td v-if="hasCurrentMetadata" class="tabular-nums">{{ row.current }}</Td>
            <Td
              class="tabular-nums"
              :class="{ 'font-medium': hasCurrentMetadata && row.target !== row.current }"
              >{{ row.target }}</Td
            >
          </tr>
        </tbody>
      </DataTable>
    </section>

    <template v-if="error" #error>{{ error }}</template>

    <template #footer>
      <Button variant="ghost" @click="emit('close')">取消</Button>
      <Button variant="ghost" :disabled="loading || refreshing || saving" @click="updateOnline">
        <Icon
          :name="loading || refreshing ? 'loader' : 'refresh'"
          :size="13"
          :class="loading || refreshing ? 'animate-spin' : ''"
        />
        <span>在线更新</span>
      </Button>
      <Button :disabled="loading || refreshing || saving || !selected" @click="save">
        {{ saving ? '保存中…' : '保存' }}
      </Button>
    </template>
  </SidePanel>
</template>
