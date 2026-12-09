# 设计：按整词渲染模型名差异

## 现状

`dashboard/src/components/ModelMetadataMatchPanel.vue` 的 `diffModelName` 对 `props.model.name`（当前模型名）和候选 `modelId` 逐字符做只含插入 / 删除的 LCS 动态规划，再回溯出 `same` / `insert` / `delete` 片段。字符级 LCS 会把零散的相同字符对齐起来，`claude-haiku-4-5-20251001` → `claude-haiku-4-5` 因而渲染成 `claude-haiku-4-<del>5-202</del>5<del>1001</del>`。

后端打分与排序不在本次范围内。

## 方案

把 DP 和回溯的单位从字符换成**词元（token）**，算法本身（插入 / 删除两种操作的 LCS、回溯规则、相邻同类片段合并）不变。

### 分词

用一条 Unicode 正则把模型名切成三类词元，拼回去与原串逐字节相同：

```ts
/\p{L}+|\p{N}+|[^\p{L}\p{N}]/gu
```

- 连续字母一个词元（`claude`、`haiku`、`sonnet`）；
- 连续数字一个词元（`20251001`、`4`、`5`）；
- 每个非字母数字字符单独一个词元（`-`、`.`、`/`、`_`、`:`、`@` 等）。

字母与数字的交界也切开，所以 `qwen3-coder` → `qwen2.5-coder` 渲染为 `qwen<del>3</del><ins>2.5</ins>-coder`，`gpt-4o` → `gpt-4` 渲染为 `gpt-4<del>o</del>`，而日期 `20251001` 作为整体增删。

比较区分大小写，与现在逐字符比较一致。

### 结果

词元级 LCS 只会整词对齐，示例变为：

| 当前模型名 | 候选 | 渲染 |
| --- | --- | --- |
| `claude-haiku-4-5-20251001` | `claude-haiku-4-5` | `claude-haiku-4-5<del>-20251001</del>` |
| `qwen3-coder` | `qwen2.5-coder` | `qwen<del>3</del><ins>2.5</ins>-coder` |
| `gpt-4o` | `gpt-4` | `gpt-4<del>o</del>` |

被标记的字符总数可能比字符级 diff 多（提案明确允许），换来每个高亮片段都是完整的词或分隔符。

没有公共词元的区段，回溯在平局时先取插入，反转后呈现为「先整段删除、再整段插入」，与现在的片段顺序规则一致。

### 分隔符替换

回溯得到的片段再过一遍 `mergeSeparatorReplacements`：相邻的一个 `delete` 和一个 `insert`（任意先后），若两者都恰好是单个分隔符字符（`/^[^\p{L}\p{N}]$/u`），合并为一个 `replace` 片段，`text` 取候选的字符。`replace` 只显示候选的那个字符，用 `bg-warn-faint text-warn-ink` 标记。因此 `claude-haiku-4.5` → `claude-haiku-4-5` 渲染为 `claude-haiku-4` + 黄底 `-` + `5`，分隔符互换只占一个字符。字母、数字词元的替换不合并，仍是删除 + 插入两段。

`DiffSegment.kind` 增加 `'replace'`。

## 已选模型名

候选表格里的模型名带着增删高亮，不便直接阅读。在「候选」section 与「价格对比」section 之间新增一个 section，`v-if="selected"`，与相邻 section 同样的结构和间距（`flex flex-col gap-2 mt-4`）：

- 小标题「已选」，样式与「元数据对比」的小标题一致；
- 下方是一张与候选表格同构的 `DataTable`，表头「模型」「供应商」，只有一行：`selected.modelId` 的纯文本（不带 diff 高亮，样式与候选表格的模型名单元格一致）和 `selected.providerName`（`font-medium`，与候选表格的供应商单元格一致）。行不可点击、不带选中态。

## 涉及文件

- `dashboard/src/components/ModelMetadataMatchPanel.vue`：`diffModelName` 改为词元级，新增分词函数；`pushDiff` 不变；模板新增「已选」section。
