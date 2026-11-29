# 执行计划

设计见 `design.md`。`prototype.html` 是用原生 JS 写的交互原型，已经过用户试用确认，交互行为与 `design.md` 一致；其中「纯逻辑」一段直接移植到 `dateRange.ts`。原型的时间段下拉菜单挂在浮层内部，正式实现按 `design.md` 使用 `SelectMenu`（Teleport 到 `body`）。

所有命令在仓库根目录执行。

## 1. 纯逻辑 `dashboard/src/lib/dateRange.ts`

按 `design.md`「数据模型」「点击循环」实现并导出：

1. 类型 `PlainDate`、`TimeOfDay`、`Endpoint`、`RangeDraft`、`ClickCycle`，常量 `DEFAULT_TIME`（`start` / `end`）。
2. `formatDate`、`formatTime`、`parseDateText`（严格校验，返回日期或错误文案）、`dayDiff`、`compareDate`、`isSameDate`、`daysInMonth`。
3. `draftToValue(draft): TimeRangeValue` 和 `valueToDraft(value): { draft, invalid }`（结束端的 ±1 秒换算在这里）。
4. `PRESETS`（按 `design.md`「快捷范围」）、`isSameDraft`。
5. `normalize`、`nearestSide`、`moveNearest`、`moveOther`、`advanceClickCycle(cycle, draft, date): { cycle, draft }`、`dragRange(draft, from, to)`。
6. `monthGrid(year, month)`、`addMonths(view, delta)`、`addDays(date, n)`。

`TimeRangeValue` 类型从 `TimeRangeFilter.vue` 挪到这里定义，`TimeRangeFilter.vue` 和 `src/ui/index.ts` 改为从这里 re-export。

## 2. 图标

`src/ui/icons/paths.ts`：引入 `IconChevronLeft`、`IconChevronsLeft`、`IconChevronsRight`、`IconCalendar`，`IconName` 增加 `chevron-left`、`chevrons-left`、`chevrons-right`、`calendar`。

## 3. 子组件

1. `src/ui/TimeSegmentInput.vue`：基于 `SelectMenu` 的 `trigger` 插槽，按 `design.md`「时间输入」实现。props：`modelValue: number | null`（`null` 即禁用）、`options: number[]`、`max: number`、`defaultValue: number`、`label`（用于错误文案）；校验交给父组件：组件发 `commit(value)`，父组件返回错误文案或 `''`，组件据此显示错误边框或接受新值。
2. `src/ui/TimeOfDayInput.vue`：三段加重置按钮，props `modelValue: TimeOfDay | null`、`defaultValue: TimeOfDay`、`validate: (t: TimeOfDay) => string`；通过校验才 emit `update:modelValue`，错误文案通过 `error` 事件交给面板显示。
3. `src/ui/DateTextInput.vue`：props `modelValue: PlainDate | null`、`validate: (d: PlainDate | null) => string`；emit `update:modelValue`、`error`、`focusDate`（获得焦点且有值时）。
4. `src/ui/RangeCalendar.vue`：props `start`、`end`（`PlainDate | null`）、`v-model:viewMonth`；emit `dayClick`、`dragSelect`；`defineExpose({ dragging })`。拖动与边界翻页按 `design.md`「点击与拖动的识别」「拖动时的边界翻页」实现，组件卸载时移除 `document` 监听和计时器。
5. `src/ui/DateRangePanel.vue`：快捷范围按钮行加上以上组件，`v-model` 为 `RangeDraft`，持有 `ClickCycle` 和 `viewMonth`，暴露 `dragging` 和 `resetCycle()`。

全部只用 Tailwind 工具类，不写 `<style scoped>`，颜色只用 `design.md` 中列出的语义 token。

## 4. `src/ui/TimeRangeFilter.vue`

整体重写：触发按钮、浮层（`Teleport` + `useFloating`）、外部点击和 Esc 的关闭规则、草稿与 `modelValue` 的双向同步，均按 `design.md`「浮层与触发按钮」实现。四个调用点（`RequestsView`、`TracesView`、`OverviewView`、`AdminOverviewView`）不需要修改；逐个确认它们仍能通过类型检查。

## 5. 检查

```bash
pnpm --dir dashboard format
pnpm --dir dashboard lint
pnpm --dir dashboard type-check
```

## 6. 在浏览器中验证

`mise run server` 与 `mise run web` 启动后，在请求列表页（时间范围筛选）、追踪页和概览页（自定义范围）逐项验证：

1. 两侧都未选时按钮显示「不限时间」；打开浮层，日历显示当月，时间输入禁用。
2. 输入开始日 `2026-01-01`、结束日 `2026-12-31`，各按 Enter：按钮显示 `2026-01-01 → 2026-12-31`，列表请求带上 `startAt` / `endAt`，`endAt` 为 `2027-01-01` 本地零点对应的 UTC 时间。
3. 输入 `2026-2-1`、`2026-02-30`、晚于结束日的开始日，分别出现三种错误文案且不提交；Esc 恢复原值，浮层不关闭。
4. 在 2026 年 2 月视图中连续点击 2 月 1 日四次，依次得到 `2026-02-01 → 2026-12-31`、`2026-01-01 → 2026-02-01`、`2026-01-01 → 2026-12-31`、`2026-02-01 → 2026-12-31`。
5. 清除开始日后（不限 ~ 12月31日）连续点击 2 月 1 日三次，依次得到 不限 ~ 2月1日、2月1日 ~ 12月31日、不限 ~ 12月31日。两侧都清除后点击一次得到 2月1日 ~ 不限。范围为 2月1日 ~ 2月1日时连点 2月10日，依次得到 2月1日 ~ 2月10日、2月1日 ~ 2月1日，之后重复。
6. 从 2 月 10 日拖到 2 月 3 日，得到 2月3日 ~ 2月10日；拖动过程中列表不发请求，松开后发一次。
7. 四个翻页按钮分别点击一次，视图依次翻 -1 月、-1 年、+1 年、+1 月。从 2 月 20 日按下并拖到左侧「上个月」按钮停留，约 0.35 秒后翻到 1 月，之后每 0.6 秒再翻一个月；拖到 2025 年 12 月 15 日松开，得到 2025-12-15 ~ 2026-02-20。再次按下并拖到左侧「上一年」按钮（或浮层左外侧的下半区），按年翻页；拖到右侧下半区按年往后翻。拖动中按 Esc 取消，范围不变，浮层不关闭。
8. 快捷范围：依次点击六个按钮，摘要分别为 今天 ~ 今天、今天−6 ~ 今天、今天−13 ~ 今天、今天−29 ~ 今天、本周一 ~ 本周日、本月 1 日 ~ 月末，对应按钮高亮、日历跳到结束日所在月、浮层保持打开；之后在日历上点一下，高亮消失。周日打开时「7 天」与「本周」同时高亮。
9. 时间：开始小时下拉选 `09`；分钟输入 `7` 按 Enter 得到 `07`；输入 `77` 报错且不提交；同一天内把开始时间设得晚于结束时间报错；重置按钮恢复默认值，按钮摘要在时间等于默认值时省略时间部分。
10. 同一天、开始时间 `18:00:00`、结束时间 `20:00:00` 时，用日历把范围改成另一个单日，两侧时间保持不变；构造开始时间晚于结束时间的单日结果（如 开始 `20:00:00` 的日期点到结束日当天），两侧时间重置为默认值。
11. 点击浮层外部、按 Esc 关闭浮层；时间段下拉展开时按 Esc 只收起下拉。
12. 按钮上的清除按钮清空两侧且不打开浮层；请求列表页从 `DynamicFilterBar` 移除时间范围筛选后，再次打开浮层显示为未选。
13. 在请求列表页手动把 URL 的 `startAt` 改为非法值，按钮显示错误边框和提示。
14. 在 dark、solarized-light、solarized-dark 主题下各打开一次，确认端点、范围底色、今天标记、错误态都清晰可辨。

## 7. 文档

按 `design.md`「文档」更新 `dashboard/DESIGN_SYSTEM.md`。
