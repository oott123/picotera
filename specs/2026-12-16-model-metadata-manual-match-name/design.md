# 设计：匹配元数据面板的手动匹配名

## 现状

`dashboard/src/components/ModelMetadataMatchPanel.vue` 打开时用 `props.model.name` 调 `matchModelMetadata`（`POST /api/picotera/model-metadata/matches`，body `{ targetModel }`），queryKey 为 `queryKeys.modelMetadataMatches.model(props.model.name)`；候选的模型名差异高亮（`diffModelName`）也以 `props.model.name` 为基准。

## 方案

纯前端改动。后端接口本就接受任意 `targetModel`（空串 400），不需要改 contract、handler、`openapi.yaml` 或生成的 TS 类型。

### 状态

- `query = ref(props.model.name)`：输入框绑定值，初始为配置的模型名。
- `matchName = ref(props.model.name)`：实际用于匹配和差异高亮的名字。
- `watch(query, ...)`：每次变化清掉上一个定时器，300ms 后执行 `matchName.value = value === '' ? props.model.name : value`。`onBeforeUnmount` 清掉未触发的定时器。
- 输入框为空时以配置的模型名匹配（用户明确要求）；非空输入值原样使用，不 trim、不改大小写。

### 查询

- `queryKey` 改为 `computed(() => queryKeys.modelMetadataMatches.model(matchName.value))`，`queryFn` 改为 `() => matchModelMetadata(matchName.value)`。
- `watch(matchName, () => { selectedIndex.value = 0 })`：匹配名变化时选中项回到第一个候选；新数据加载期间 `candidates` 为空，`selected` 为 `null`，下方「已选」「价格对比」「元数据对比」随之隐藏。
- 防抖期间（`query !== matchName`）旧候选保持显示，且其差异高亮仍以旧的 `matchName` 为基准，二者始终一致。

### 差异高亮

`diffModelName` 中 `tokenizeModelName(props.model.name)` 改为 `tokenizeModelName(matchName.value)`。

### 界面

在面板最上方、「候选」section 之前新增一个 section：

- 标题「匹配名称」，样式与其他 section 标题一致（`text-xs font-medium text-ink-muted uppercase tracking-[0.03em]`）。
- 下方为 `<Input v-model="query" mono size="sm" :placeholder="model.name" />`，占满宽度；清空后 placeholder 显示的配置模型名即为此时的匹配名。

「候选」section 的状态提示不变：加载中「匹配中…」，无候选「没有找到候选」。

### 不变的部分

- `SidePanel` 标题仍为 `model.name`；保存写回的始终是 `props.model.name` 这一配置模型，匹配名只影响候选。
- 面板 key（`model-metadata-match:${name}`）、「在线更新」逻辑不变：它对 `modelMetadataMatches.all` 做 invalidate，当前 `matchName` 对应的查询随之重取。
- `queryKeys.modelMetadataMatches.model` 的签名不变。

## 文档

根目录 `CLAUDE.md` 与 `dashboard/CLAUDE.md` 没有描述面板内部交互，不需要更新。
