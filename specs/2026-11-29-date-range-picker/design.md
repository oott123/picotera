# 设计：日期范围选择器

## 总体

重写 `dashboard/src/ui/TimeRangeFilter.vue`，用「触发按钮 + 浮层面板」替换两个原生 `datetime-local`。组件名、`v-model` 类型 `TimeRangeValue`（`{ startAt, endAt }`，RFC3339 UTC 字符串，未选为 `''`）和 `src/ui/index.ts` 的导出都不变，所以 `RequestsView` / `TracesView` / `OverviewView` / `AdminOverviewView` 四个调用点不用改。变化的只有 `endAt` 的含义，见「值的换算」。

不引入第三方库。浮层定位沿用 `@floating-ui/vue`，日期计算手写（只用 `Date` 的本地时间构造和 `Date.UTC` 求天数差），不用 `date-fns`。

## 文件划分

| 文件 | 职责 |
|---|---|
| `src/lib/dateRange.ts` | 纯 TypeScript，无 Vue 依赖：类型、解析 / 格式化、值换算、日历网格、点击循环和拖动的范围计算 |
| `src/ui/TimeRangeFilter.vue` | 对外组件：触发按钮、浮层的开关与定位，持有面板的草稿状态，负责与 `modelValue` 双向同步 |
| `src/ui/DateRangePanel.vue` | 面板：最上方快捷范围、两个日期输入、日历、两个时间输入；持有点击循环状态 |
| `src/ui/RangeCalendar.vue` | 单月日历：网格渲染、两侧翻页按钮、点击 / 拖动识别、拖动时的边界翻页 |
| `src/ui/DateTextInput.vue` | 单个日期文本输入（`YYYY-MM-DD`），带清除按钮 |
| `src/ui/TimeOfDayInput.vue` | 单个时间输入：时、分、秒三段加一个重置按钮 |
| `src/ui/TimeSegmentInput.vue` | 时 / 分 / 秒中的一段：可输入数字的下拉框，基于 `SelectMenu` |

只有 `TimeRangeFilter` 从 `src/ui/index.ts` 导出，其余是它的内部组件。`src/ui/icons/paths.ts` 新增 `chevron-left`、`chevrons-left`、`chevrons-right` 和 `calendar` 四个图标。

## 数据模型（`src/lib/dateRange.ts`）

```ts
interface PlainDate { year: number; month: number; day: number }   // month 为 1–12
interface TimeOfDay { hour: number; minute: number; second: number }
interface Endpoint { date: PlainDate; time: TimeOfDay }
interface RangeDraft { start: Endpoint | null; end: Endpoint | null }  // null 即未选
```

- 一侧未选时，这一侧的时间也不存在；时间输入框禁用并显示 `--`。
- 一侧从未选变为已选（日历点击、拖动、输入日期）时，时间取这一侧的默认值：开始 `00:00:00`，结束 `23:59:59`。清除一侧日期即同时清除它的时间。
- 草稿始终合法：两侧都已选时，开始端点（日期 + 时间）不晚于结束端点。各种操作如何保证这一点见下文。

### 值的换算

所有日期和时间都按浏览器本地时区解释。

- 开始：`startAt = new Date(y, m - 1, d, hh, mm, ss).toISOString()`。
- 结束：结束时间按秒**包含**在范围内，而后端的 `endAt` 是开区间（SQL 一律 `< end_at`），所以 `endAt = new Date(new Date(y, m - 1, d, hh, mm, ss).getTime() + 1000).toISOString()`。例如结束日 2026-12-31、结束时间 `23:59:59` 输出 `2027-01-01T00:00:00` 对应的 UTC 时间。
- 解析：`startAt` 取本地年月日时分秒；`endAt` 先减 1000 ms 再取，毫秒部分舍去。`''` 解析为未选。无法解析的字符串也视为未选，同时标记 `invalid`，由触发按钮显示错误态（见「浮层与触发按钮」）。
- 本地时间不存在的时刻（夏令时跳变）交给 `Date` 构造函数处理，不做额外校正。

`dayDiff(a, b)` 用 `Date.UTC` 计算，不受夏令时影响。

### 日历网格

`monthGrid(year, month)` 返回固定 42 个 `PlainDate`（6 行 × 7 列），周一为每周第一天，首尾用相邻月份的日期补齐。

### 规范化

`normalize(draft)`：两侧都已选、日期相同且开始时间晚于结束时间时，两侧时间都重置为默认值。所有改动日期的操作（日历点击、拖动、日期输入）结束时都调用它；快捷范围的结果本身满足条件，不需要调用。改动时间的操作不调用它，而是直接拒绝不合法的输入（见「时间输入」）。

### 快捷范围

`PRESETS` 是有序列表，每项为 `{ key, label, title, range(today: PlainDate): RangeDraft }`，`today` 取浏览器本地日期。结果都是两侧已选的整天范围，开始时间 `00:00:00`、结束时间 `23:59:59`：

| `label` | `title` | 开始日 | 结束日 |
|---|---|---|---|
| 今天 | 今天 | 今天 | 今天 |
| 7 天 | 最近 7 天（含今天） | 今天 − 6 天 | 今天 |
| 14 天 | 最近 14 天（含今天） | 今天 − 13 天 | 今天 |
| 30 天 | 最近 30 天（含今天） | 今天 − 29 天 | 今天 |
| 本周 | 本周一至本周日 | 本周一 | 本周日 |
| 本月 | 本月 1 日至月末 | 本月 1 日 | 本月最后一天 |

快捷范围只是生成一个绝对范围：`modelValue` 仍是两个 RFC3339 字符串，组件不记录「当前是哪个快捷项」，也不会随日期推移自动滚动。

## 点击循环

计算全部基于循环开始时的快照 `base`，而不是上一步的结果，所以「撤销刚才的移动」是精确的：

```ts
interface ClickCycle { base: RangeDraft; anchor: PlainDate; step: 0 | 1 | 2 }
```

点击日期 `d`：

- 当前有循环且 `anchor` 与 `d` 是同一天：`step = (step + 1) % n`。`base` 的开始日与结束日是同一天时 `n = 2`（此时 `step 1` 与 `step 2` 结果相同，第二次点击即撤销），否则 `n = 3`。
- 否则开始新循环：`base = 当前草稿`，`anchor = d`，`step = 1`。

草稿取值：`step 0` 为 `base`；`step 1` 为 `moveNearest(base, d)`；`step 2` 为 `moveOther(base, d)`。

- `nearestSide(base, d)`：`d` 在结束日之后时取结束，在开始日之前时取开始；其余情况按距离，到开始日、结束日的距离分别为 `|dayDiff(d, start.date)|` 和 `|dayDiff(d, end.date)|`，未选的一侧距离为无穷大，距离相等（包括两侧都未选）时取开始。前两条不能并入距离比较：开始日与结束日相同时两侧距离总是相等，按「相等取开始」会把开始日移到结束日之后。
- `moveNearest(base, d)`：把 `nearestSide` 那一侧的日期设为 `d`，时间保留（原先未选则取默认值），再 `normalize`。由 `nearestSide` 的前两条，这一步不会让两侧交叉。
- `moveOther(base, d)`：把另一侧的日期设为 `d`，时间同上；两侧都已选且开始日晚于结束日时交换两侧的**日期**，时间仍留在原来的一侧；最后 `normalize`。

例：`base` 为 1月1日 ~ 12月31日，连续点 2月1日依次得到 2月1日 ~ 12月31日、1月1日 ~ 2月1日、1月1日 ~ 12月31日，之后重复。`base` 为 2月1日 ~ 2月1日时，连点 2月10日依次得到 2月1日 ~ 2月10日、2月1日 ~ 2月1日，之后重复。`base` 为 不限 ~ 12月31日时，点 2月1日依次得到 不限 ~ 2月1日、2月1日 ~ 12月31日、不限 ~ 12月31日。

除日期点击之外的任何草稿变化（快捷范围、拖动、日期输入、时间输入、清除、外部 `modelValue` 变化）以及浮层关闭，都会结束当前循环（置为 `null`）。

## 日历（`RangeCalendar.vue`）

布局：顶部居中显示「2026 年 11 月」，下面是星期表头（一 … 日）和 6 × 7 的日期网格。网格左右各有一列与网格等高的翻页按钮，每列是两个竖向并排、各占一半高度的按钮：

| 位置 | 左列 | 右列 |
|---|---|---|
| 上 | 上个月（`chevron-left`） | 下个月（`chevron-right`） |
| 下 | 上一年（`chevrons-left`） | 下一年（`chevrons-right`） |

按钮的 `title` / `aria-label` 即表中文字，点击翻相应的月数（±1 或 ±12）。

日期格是 `<button>`，带 `data-date="YYYY-MM-DD"`。样式：

- 非本月日期用 `text-ink-faint`；今天加 `ring-1 ring-inset ring-line`。
- 开始日、结束日：与 `Button` 的 `primary` 变体相同的填充色和文字色。
- 范围内的日期：`bg-accent-faint text-accent-ink`。一侧未选时该侧视为无穷，例如 不限 ~ 12月31日 时 12月31日及之前的所有日期都高亮。两侧都未选时不高亮。
- 拖动过程中显示的是拖动预览范围（见下），而不是草稿。

日历只发事件，不改草稿：`dayClick(date)` 和 `dragSelect(from, to)`（`from <= to`）。显示的月份 `viewMonth` 是 `v-model`，由面板持有。

### 点击与拖动的识别

使用 Pointer Events，网格容器设 `touch-action: none` 和 `select-none`。

1. 在日期格上按下主键（`pointerdown`，`button === 0`）：记录 `anchor = 该日期`、`hover = 该日期`、`moved = false`，在 `document` 上挂 `pointermove` / `pointerup` / `pointercancel` / `keydown` 监听。
2. `pointermove`：`document.elementFromPoint` 后取 `closest('[data-date]')`，若命中本日历的日期格则更新 `hover`；`hover` 与 `anchor` 不是同一天时 `moved = true`，之后不再变回 `false`。指针不在日期格上时 `hover` 保持不变。
3. `pointerup`：`moved` 为 `false` 发 `dayClick(anchor)`；否则发 `dragSelect(min(anchor, hover), max(anchor, hover))`。
4. `pointercancel` 或按下 Esc：放弃这次拖动，不发事件。
5. 以上三种结束情况都移除 `document` 监听并停止翻页计时器。

拖动预览范围为 `[min(anchor, hover), max(anchor, hover)]`，所以从后往前拖与从前往后拖结果相同。

### 拖动时的边界翻页

拖动中按指针坐标判定翻页区，结果是一个月数 `zone ∈ {-12, -1, 1, 12}` 或无：

- 方向由横坐标与网格矩形（`getBoundingClientRect`）的关系决定：`clientX < left` 往前，`clientX > right` 往后，其余为无。
- 步长由纵坐标与翻页按钮列竖向中线的关系决定：中线以上（含移出浮层上方）为 1 个月，以下（含移出浮层下方）为 12 个月。

于是指针停在哪个翻页按钮上就按哪个按钮翻，移出浮层后按同样的上下半区继续生效。

- 进入一个翻页区：350 ms 后翻一次，之后每 600 ms 再翻一次，直到指针离开该区域或拖动结束。在两个翻页区之间移动视为离开再进入，计时重新开始。
- 处于翻页区时，对应的翻页按钮使用 `bg-accent-faint`，提示即将翻页。
- 翻页不改变 `anchor` 和 `hover`；`anchor` 所在月份翻出视野后，预览范围照常按日期比较渲染。

## 面板（`DateRangePanel.vue`）

自上而下四块，块之间用 `border-line-soft` 分隔：

1. 快捷范围：`PRESETS` 的按钮排成一行（`flex-wrap`），`title` 为表中说明。
2. 日期行：`开始日` 与 `结束日` 两个 `DateTextInput`，中间一个 `→`。标签用 `Field` 的大写小字样式。
3. 日历：`RangeCalendar`。
4. 时间行：`开始时间` 与 `结束时间` 两个 `TimeOfDayInput`。

面板通过 `v-model` 接收和更新 `RangeDraft`，自身持有 `ClickCycle` 和 `viewMonth`。

- 点击快捷按钮：草稿替换为 `range(today)` 的结果，`viewMonth` 跳到结束日所在月，浮层保持打开。草稿与某项 `range(today)` 的结果完全相同（两侧日期和时间都相同）时，该按钮高亮为 `bg-accent-faint text-accent-ink`；多项相同时（如周日的「7 天」与「本周」）都高亮。高亮在每次渲染时重新计算，不做额外状态。
- `dayClick` 按「点击循环」更新草稿；`dragSelect(from, to)` 把开始日设为 `from`、结束日设为 `to`，两侧时间保留（原先未选取默认值），再 `normalize`。
- `viewMonth` 的初始值：结束日所在月；结束日未选则取开始日所在月；都未选则取今天所在月。日期输入框获得焦点且有值时、提交日期输入后，`viewMonth` 跳到该日期所在月。
- 面板暴露 `dragging` 状态，供浮层判断 Esc 的归属。

### 日期输入（`DateTextInput.vue`）

- 等宽字体文本框，`placeholder` 为 `不限`；有值时右侧显示清除按钮（`close-sm` 图标）。
- 文本先存在本地，按 Enter 或失焦时提交：
  - 空字符串：这一侧变为未选。
  - 必须完整匹配 `^\d{4}-\d{2}-\d{2}$`，否则报错「日期格式应为 YYYY-MM-DD」；年份 `0000`、月份不在 1–12、日超出当月天数时报错「日期不存在」。
  - 提交后开始日晚于结束日时报错「开始日不能晚于结束日」。
  - 报错时不提交，文本保留供修改，输入框显示错误边框，错误文字显示在日期行下方。
  - 通过校验后更新草稿并 `normalize`。
- 文本与草稿不一致时按 Esc：文本恢复为草稿值并清除错误，同时 `stopPropagation`，不关闭浮层；一致时 Esc 照常冒泡。
- 草稿从外部变化时（日历操作、外部 `modelValue` 变化），文本同步为新值并清除错误。

### 时间输入（`TimeOfDayInput.vue` / `TimeSegmentInput.vue`）

`TimeOfDayInput` 是 `HH : MM : SS` 三段 `TimeSegmentInput` 加一个重置按钮（`close-sm` 图标，`title` 为「重置为 00:00:00」或「重置为 23:59:59」）。所在一侧未选时整体禁用，三段显示 `--`。

`TimeSegmentInput` 用 `SelectMenu` 的 `trigger` 插槽放一个两字符宽的等宽文本框：

| 段 | 下拉选项 | 取值范围 |
|---|---|---|
| 时 | `00` – `23` | 0–23 |
| 分 | `00`、`15`、`30`、`45` | 0–59 |
| 秒 | `00`、`59` | 0–59 |

- 点击或聚焦文本框打开下拉；选中选项立即提交。
- 在文本框中输入任何字符即关闭下拉，此后 Enter 由文本框处理；ArrowDown 重新打开下拉。
- 按 Enter 或失焦时，文本与当前值不同才提交：
  - 空字符串：该段重置为这一侧默认时间中的对应值（开始为 `00`，结束的时为 `23`、分秒为 `59`）。
  - 必须完整匹配 `^\d{1,2}$` 且在取值范围内，否则报错「小时应为 0–23 的整数」或「分钟应为 0–59 的整数」或「秒应为 0–59 的整数」。
  - 两侧日期相同且提交后开始时间晚于结束时间时报错「开始时间不能晚于结束时间」。
  - 报错时不提交，该段显示错误边框，错误文字显示在时间行下方；Esc 恢复文本并清除错误（规则同日期输入）。
- 显示值始终补零到两位。

## 浮层与触发按钮（`TimeRangeFilter.vue`）

### 触发按钮

- 外观与 `Input` 一致（`border-line`、`rounded-md`、`bg-surface-0`、`px-2 py-1.5 text-sm`），左侧 `calendar` 图标。
- 摘要文字用等宽字体：`{开始} → {结束}`。每侧格式为 `YYYY-MM-DD HH:mm:ss`，时间等于这一侧默认值时省略时间部分；未选的一侧显示 `不限`；两侧都未选时整体显示 `不限时间`（`text-ink-faint`）。
- 任一侧已选时，右侧显示清除按钮，点击后发出 `{ startAt: '', endAt: '' }`，且不打开浮层。
- `modelValue` 中有无法解析的值时，按钮使用 `border-err`，`title` 为「时间范围无法解析，已按未选处理」。

### 浮层

- `Teleport` 到 `body`，用 `useFloating` 定位，参数与 `SelectMenu` 一致（`bottom-start`、`strategy: 'fixed'`、`offset(4)`、`flip`、`shift`、`autoUpdate`）；外观为 `bg-surface-0 border border-line rounded-xl shadow-lg`，宽度固定。
- 点击触发按钮切换开关。
- 在捕获阶段监听 `document` 的 `mousedown`：目标位于浮层、触发按钮或任意 `[data-floating-menu]`（时间段的下拉菜单也 Teleport 到 `body`）之内时忽略，否则关闭。
- Esc 关闭浮层，以下情况除外：页面上存在 `[data-floating-menu]`（由该下拉菜单自己关闭）、面板 `dragging` 为真（由日历取消拖动）。输入框内的 Esc 已按上文在冒泡阶段截断。
- 关闭时结束点击循环；草稿不需要丢弃，因为它与 `modelValue` 始终一致。

### 与 `modelValue` 的同步

- `TimeRangeFilter` 持有 `RangeDraft`。草稿每次变化后按「值的换算」算出 `{ startAt, endAt }`，与 `modelValue` 不同就立即 emit。拖动只在 `pointerup` 时改草稿，所以拖动过程中不会 emit。
- 监听 `modelValue`：它与当前草稿换算出的值不同（即外部改了值，比如路由 query 变化或 `DynamicFilterBar` 移除了筛选）时，重新解析成草稿，并结束点击循环。

## 文档

- `dashboard/DESIGN_SYSTEM.md`：重写「Filtering」中 `TimeRangeFilter` 一条，说明触发按钮 + 浮层、四块面板（含快捷范围）、点击循环与拖动、结束时间按秒包含（`endAt` = 结束时间 + 1 秒）、立即生效。
