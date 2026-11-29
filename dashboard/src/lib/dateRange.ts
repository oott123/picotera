// Pure logic behind the date range picker. Every date and time is in the browser's
// local time zone.

export interface TimeRangeValue {
  startAt: string
  endAt: string
}

export interface PlainDate {
  year: number
  month: number // 1–12
  day: number
}

export interface TimeOfDay {
  hour: number
  minute: number
  second: number
}

export interface Endpoint {
  date: PlainDate
  time: TimeOfDay
}

// null means unset, treated as -∞ / +∞
export interface RangeDraft {
  start: Endpoint | null
  end: Endpoint | null
}

export type Side = 'start' | 'end'

export interface YearMonth {
  year: number
  month: number
}

export interface ClickCycle {
  base: RangeDraft
  anchor: PlainDate
  step: 0 | 1 | 2
}

export const DEFAULT_TIME: Readonly<Record<Side, Readonly<TimeOfDay>>> = {
  start: { hour: 0, minute: 0, second: 0 },
  end: { hour: 23, minute: 59, second: 59 },
}

const DAY_MS = 86_400_000

const pad = (n: number, width = 2) => String(n).padStart(width, '0')

// The Date constructor and Date.UTC map years 0–99 to 1900–1999, hence setFullYear
function localDateTime(d: PlainDate, t: TimeOfDay): Date {
  const dt = new Date(2000, 0, 1, t.hour, t.minute, t.second)
  dt.setFullYear(d.year, d.month - 1, d.day)
  return dt
}

function utcDate(year: number, month: number, day: number): Date {
  const dt = new Date(0)
  dt.setUTCFullYear(year, month - 1, day)
  return dt
}

function fromUtcDate(dt: Date): PlainDate {
  return { year: dt.getUTCFullYear(), month: dt.getUTCMonth() + 1, day: dt.getUTCDate() }
}

export function formatDate(d: PlainDate): string {
  return `${pad(d.year, 4)}-${pad(d.month)}-${pad(d.day)}`
}

export function formatTime(t: TimeOfDay): string {
  return `${pad(t.hour)}:${pad(t.minute)}:${pad(t.second)}`
}

export function daysInMonth(year: number, month: number): number {
  return utcDate(year, month + 1, 0).getUTCDate()
}

export type DateTextResult = { ok: true; date: PlainDate | null } | { ok: false; error: string }

// '' means unset; anything else must be an existing YYYY-MM-DD date
export function parseDateText(text: string): DateTextResult {
  if (text === '') return { ok: true, date: null }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(text)) return { ok: false, error: '日期格式应为 YYYY-MM-DD' }
  const [year, month, day] = text.split('-').map(Number) as [number, number, number]
  if (year < 1 || month < 1 || month > 12 || day < 1 || day > daysInMonth(year, month)) {
    return { ok: false, error: '日期不存在' }
  }
  return { ok: true, date: { year, month, day } }
}

// a − b in days, unaffected by DST
export function dayDiff(a: PlainDate, b: PlainDate): number {
  return Math.round(
    (utcDate(a.year, a.month, a.day).getTime() - utcDate(b.year, b.month, b.day).getTime()) /
      DAY_MS,
  )
}

export function compareDate(a: PlainDate, b: PlainDate): number {
  return dayDiff(a, b)
}

export function isSameDate(a: PlainDate | null, b: PlainDate | null): boolean {
  return !!a && !!b && dayDiff(a, b) === 0
}

export function timeSeconds(t: TimeOfDay): number {
  return t.hour * 3600 + t.minute * 60 + t.second
}

export function isSameTime(a: TimeOfDay, b: TimeOfDay): boolean {
  return timeSeconds(a) === timeSeconds(b)
}

export function today(): PlainDate {
  const n = new Date()
  return { year: n.getFullYear(), month: n.getMonth() + 1, day: n.getDate() }
}

export function addDays(d: PlainDate, n: number): PlainDate {
  return fromUtcDate(utcDate(d.year, d.month, d.day + n))
}

export function addMonths(view: YearMonth, delta: number): YearMonth {
  const idx = view.year * 12 + (view.month - 1) + delta
  return { year: Math.floor(idx / 12), month: (((idx % 12) + 12) % 12) + 1 }
}

// Always 6 × 7 cells, weeks start on Monday, padded with adjacent months
export function monthGrid(year: number, month: number): PlainDate[] {
  const offset = (utcDate(year, month, 1).getUTCDay() + 6) % 7
  return Array.from({ length: 42 }, (_, i) => fromUtcDate(utcDate(year, month, 1 - offset + i)))
}

// The end second is inclusive while the backend's endAt is exclusive, hence +1 s
export function draftToValue(draft: RangeDraft): TimeRangeValue {
  return {
    startAt: draft.start ? localDateTime(draft.start.date, draft.start.time).toISOString() : '',
    endAt: draft.end
      ? new Date(localDateTime(draft.end.date, draft.end.time).getTime() + 1000).toISOString()
      : '',
  }
}

function endpointFromDate(dt: Date): Endpoint {
  return {
    date: { year: dt.getFullYear(), month: dt.getMonth() + 1, day: dt.getDate() },
    time: { hour: dt.getHours(), minute: dt.getMinutes(), second: dt.getSeconds() },
  }
}

// An unparseable string becomes unset and flags invalid
export function valueToDraft(value: TimeRangeValue): { draft: RangeDraft; invalid: boolean } {
  let invalid = false
  const parse = (s: string, shift: number): Endpoint | null => {
    if (s === '') return null
    const t = Date.parse(s)
    if (Number.isNaN(t)) {
      invalid = true
      return null
    }
    return endpointFromDate(new Date(Math.floor((t - shift) / 1000) * 1000))
  }
  return { draft: { start: parse(value.startAt, 0), end: parse(value.endAt, 1000) }, invalid }
}

function dayRange(from: PlainDate, to: PlainDate): RangeDraft {
  return {
    start: { date: from, time: { ...DEFAULT_TIME.start } },
    end: { date: to, time: { ...DEFAULT_TIME.end } },
  }
}

export interface RangePreset {
  key: string
  label: string
  title: string
  range: (today: PlainDate) => RangeDraft
}

// Presets produce an absolute range; nothing rolls over with time
export const PRESETS: readonly RangePreset[] = [
  { key: 'today', label: '今天', title: '今天', range: (t) => dayRange(t, t) },
  {
    key: '7d',
    label: '7 天',
    title: '最近 7 天（含今天）',
    range: (t) => dayRange(addDays(t, -6), t),
  },
  {
    key: '14d',
    label: '14 天',
    title: '最近 14 天（含今天）',
    range: (t) => dayRange(addDays(t, -13), t),
  },
  {
    key: '30d',
    label: '30 天',
    title: '最近 30 天（含今天）',
    range: (t) => dayRange(addDays(t, -29), t),
  },
  {
    key: 'week',
    label: '本周',
    title: '本周一至本周日',
    range: (t) => {
      const dow = (utcDate(t.year, t.month, t.day).getUTCDay() + 6) % 7
      return dayRange(addDays(t, -dow), addDays(t, 6 - dow))
    },
  },
  {
    key: 'month',
    label: '本月',
    title: '本月 1 日至月末',
    range: (t) => dayRange({ ...t, day: 1 }, { ...t, day: daysInMonth(t.year, t.month) }),
  },
]

function isSameEndpoint(a: Endpoint | null, b: Endpoint | null): boolean {
  if (!a || !b) return a === b
  return isSameDate(a.date, b.date) && isSameTime(a.time, b.time)
}

export function isSameDraft(a: RangeDraft, b: RangeDraft): boolean {
  return isSameEndpoint(a.start, b.start) && isSameEndpoint(a.end, b.end)
}

// On the same day with start time after end time, reset both times to their defaults
export function normalize(draft: RangeDraft): RangeDraft {
  const { start, end } = draft
  if (
    start &&
    end &&
    isSameDate(start.date, end.date) &&
    timeSeconds(start.time) > timeSeconds(end.time)
  ) {
    return {
      start: { date: start.date, time: { ...DEFAULT_TIME.start } },
      end: { date: end.date, time: { ...DEFAULT_TIME.end } },
    }
  }
  return draft
}

// Keeps the side's time, or takes the default when the side was unset
export function setSideDate(draft: RangeDraft, side: Side, date: PlainDate | null): RangeDraft {
  if (!date) return { ...draft, [side]: null }
  const ep = draft[side]
  return { ...draft, [side]: { date, time: ep ? ep.time : { ...DEFAULT_TIME[side] } } }
}

// Past the end picks end and before the start picks start, so a move never crosses the
// sides (distances tie when start and end are the same day). Otherwise the closer side,
// an unset side being infinitely far; ties go to start.
export function nearestSide(draft: RangeDraft, d: PlainDate): Side {
  if (draft.end && compareDate(d, draft.end.date) > 0) return 'end'
  if (draft.start && compareDate(d, draft.start.date) < 0) return 'start'
  const ds = draft.start ? Math.abs(dayDiff(d, draft.start.date)) : Infinity
  const de = draft.end ? Math.abs(dayDiff(d, draft.end.date)) : Infinity
  return ds <= de ? 'start' : 'end'
}

export function moveNearest(draft: RangeDraft, d: PlainDate): RangeDraft {
  return normalize(setSideDate(draft, nearestSide(draft, d), d))
}

// When the dates cross only they are swapped; each time stays on its side
export function moveOther(draft: RangeDraft, d: PlainDate): RangeDraft {
  const side: Side = nearestSide(draft, d) === 'start' ? 'end' : 'start'
  let next = setSideDate(draft, side, d)
  if (next.start && next.end && compareDate(next.start.date, next.end.date) > 0) {
    next = {
      start: { date: next.end.date, time: next.start.time },
      end: { date: next.start.date, time: next.end.time },
    }
  }
  return normalize(next)
}

// Every step derives from the snapshot taken when the cycle began, so undo is exact.
// A single-day base cycles through two states only: moving either side gives the same range.
export function advanceClickCycle(
  cycle: ClickCycle | null,
  draft: RangeDraft,
  date: PlainDate,
): { cycle: ClickCycle; draft: RangeDraft } {
  let next: ClickCycle
  if (cycle && isSameDate(cycle.anchor, date)) {
    const singleDay =
      !!cycle.base.start && isSameDate(cycle.base.start.date, cycle.base.end?.date ?? null)
    next = { ...cycle, step: ((cycle.step + 1) % (singleDay ? 2 : 3)) as ClickCycle['step'] }
  } else {
    next = { base: draft, anchor: date, step: 1 }
  }
  const result =
    next.step === 0
      ? next.base
      : next.step === 1
        ? moveNearest(next.base, date)
        : moveOther(next.base, date)
  return { cycle: next, draft: result }
}

// Requires from <= to; times are kept, or defaulted for an unset side
export function dragRange(draft: RangeDraft, from: PlainDate, to: PlainDate): RangeDraft {
  return normalize(setSideDate(setSideDate(draft, 'start', from), 'end', to))
}
