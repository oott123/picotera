import type { InputModality, ReasoningEffort } from '@/api'

// The order is also the checkbox order and the order a submitted list follows.
export const inputModalityOptions: { value: InputModality; label: string }[] = [
  { value: 'text', label: '文本' },
  { value: 'image', label: '图片' },
  { value: 'pdf', label: 'PDF' },
  { value: 'video', label: '视频' },
  { value: 'audio', label: '音频' },
]

export function formatInputModality(m: InputModality): string {
  return inputModalityOptions.find((o) => o.value === m)?.label ?? m
}

// The order is also the checkbox order and the order a submitted list follows.
export const reasoningEffortOptions: ReasoningEffort[] = [
  'none',
  'instant',
  'minimal',
  'low',
  'medium',
  'high',
  'xhigh',
  'max',
]

// Unknown is —, [] is 不支持; effort values are shown verbatim.
export function formatReasoningEfforts(list: ReasoningEffort[] | null | undefined): string {
  if (list == null) return '—'
  if (list.length === 0) return '不支持'
  return list.join('、')
}

// 1048576 → 1.05M, 200000 → 200K, 65536 → 65.5K; below 1000 verbatim.
export function formatTokenCount(n: number): string {
  if (n >= 1e6) return `${Number((n / 1e6).toFixed(2))}M`
  if (n >= 1e3) return `${Number((n / 1e3).toFixed(1))}K`
  return String(n)
}
