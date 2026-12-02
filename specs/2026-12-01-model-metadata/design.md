# 设计：模型元数据

## 概览

1. 内嵌并在线更新的「价格表」改为「模型元数据目录」：Go 包 `pkg/pricing` → `pkg/modelmeta`，文件 `pricing.json` → `models.json`，schema 升到 `1.1`，环境变量、管理 API、前端面板全部随之改名。
2. 目录中的每个模型除价格外，还提供上下文长度、最大输入 tokens、最大输出 tokens、输入模态四项元数据。
3. `model` 表新增四个可空列存这四项元数据（NULL = 未知），`ModelView` 和匹配候选共用一个 `contract.ModelMetadata` 结构（价格 + 四项元数据）。
4. 元数据在管理端展示和编辑，由匹配面板整体覆盖写入；在网关侧通过 `ctx.routedModel` 暴露给脚本，并由 modelList 端点返回。

计费相关代码不改名：`contract.Pricing` / `PricingTier`、`pkg/server/pricing.go`（`computeCost`）、`costsFor`、历史费用重算、`PricingEditor.vue`、`PricingExportPanel.vue` 维持原样。

## 目录文件

- 工作区中已更新为 schema `1.1` 的 `pkg/pricing/pricing.json` 用 `git mv` 移到 `pkg/modelmeta/models.json`，内容不变。外部生成流程的输出路径要改到新位置。
- `DefaultURLs` 指向新路径：
  ```go
  var DefaultURLs = []string{
  	"https://raw.githubusercontent.com/oott123/picotera/refs/heads/master/pkg/modelmeta/models.json",
  	"https://cnb.cool/brynhild-inc/picotera/-/git/raw/master/pkg/modelmeta/models.json",
  }
  ```
- 目录中模型条目读取的字段：

  | 字段 | 类型 | 含义 |
  | --- | --- | --- |
  | `limits.context_tokens` | 整数，可缺失 | 上下文长度 |
  | `limits.max_input_tokens` | 整数，可缺失 | 最大输入 tokens |
  | `limits.max_output_tokens` | 整数，可缺失 | 最大输出 tokens |
  | `input_modalities` | 字符串数组或 `null`，可缺失 | 输入模态，`null` / 缺失为未知 |

  其余字段（`id`、`name`、`aliases`、`currency`、`unit`、`prices`）的读取方式与现在相同。

## 输入模态

取值固定为 `text`、`image`、`pdf`、`video`、`audio`，与目录一致。一个已知的模态列表至少一项、不能重复，顺序按写入时保留。

## `contract`

新文件 `pkg/contract/model_metadata.go`（替换 `pricing_match.go`）：

```go
// ModelMetadata is the catalog-sourced description of a model. A nil field is
// unknown.
type ModelMetadata struct {
	Pricing         *Pricing `json:"pricing,omitempty"`
	ContextTokens   *int32   `json:"contextTokens,omitempty" minimum:"1"`
	MaxInputTokens  *int32   `json:"maxInputTokens,omitempty" minimum:"1"`
	MaxOutputTokens *int32   `json:"maxOutputTokens,omitempty" minimum:"1"`
	InputModalities []string `json:"inputModalities,omitempty" enum:"text,image,pdf,video,audio" minItems:"1" uniqueItems:"true"`
}
```

- `InputModalities` 为 `nil` 表示未知；非 nil 的空切片是非法值。
- `func (m *ModelMetadata) Validate() error`：调用 `m.Pricing.Validate()`；三个 token 字段非 nil 时必须 `>= 1`（`contextTokens must be >= 1` 等）；`InputModalities` 非 nil 时长度至少为 1（`inputModalities must not be empty`）、每项属于取值集合（`inputModalities[%d] %q is not a supported modality`）、不重复（`inputModalities[%d] %q is duplicated`）。Huma 已按 tag 校验请求体，`Validate` 供 handler 复核和目录解析共用。
- 模态取值集合定义为包内常量切片 `InputModalities = []string{"text", "image", "pdf", "video", "audio"}`，与 tag 中的 enum 保持一致。

`ModelView` 内嵌 `ModelMetadata`，JSON 中这些字段平铺在模型对象上：

```go
type ModelView struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	ModelMetadata
	Annotations map[string]string `json:"annotations"`
}
```

`ToModelView` / `FromModelView` 在 `pgtype.Int4` 与 `*int32`、`[]string`（nil ↔ SQL NULL）之间转换。`PUT /models` 是整体替换：请求中缺失的元数据字段写为 NULL，与 `pricing` 现有语义一致。

匹配候选与刷新接口见 `api.md`。

## 数据库

迁移 `055_model_metadata.sql`：

```sql
-- +goose Up
ALTER TABLE model
  ADD COLUMN context_tokens INTEGER,
  ADD COLUMN max_input_tokens INTEGER,
  ADD COLUMN max_output_tokens INTEGER,
  ADD COLUMN input_modalities TEXT[];

-- +goose Down
ALTER TABLE model
  DROP COLUMN input_modalities,
  DROP COLUMN max_output_tokens,
  DROP COLUMN max_input_tokens,
  DROP COLUMN context_tokens;
```

取值规则由 `ModelMetadata.Validate` 在写入前保证，不加 CHECK 约束（与 `pricing` 一致）。已有模型的四列为 NULL。

`db/queries/model.sql`：`GetModelByName` / `GetModels` 的列表补上四列，使 sqlc 仍返回 `db.Model`；`UpsertModel` 增加四个参数并在 `ON CONFLICT DO UPDATE` 中一并覆盖。

`db/queries/routing.sql`：`ListAvailableModelNames` 改为 `ListAvailableModels`，返回 `m.name` 与四列。`m.name` 是主键且 `EXISTS` 不会放大行数，去掉 `DISTINCT`；过滤条件与排序不变。

## `pkg/modelmeta`

由 `pkg/pricing` 改名而来，文件划分不变（`match.go`、`source.go` 及各自测试）。

### 解析与校验

- `schemaVersion = "1.1"`，严格相等。
- 目录模型结构新增：
  ```go
  Limits          limits   `json:"limits"`
  InputModalities []string `json:"input_modalities"`
  ```
  `limits` 的三个字段为 `*int64`（`context_tokens`、`max_input_tokens`、`max_output_tokens`）。
- `parseCatalog` 在现有检查之后，把每个模型转换为 `contract.ModelMetadata` 并存进 `catalog`，匹配时直接使用，不再每次转换：
  - 价格：沿用现有 `convertModelPricing`，无法转换时 `Pricing` 为 nil。
  - token 上限：非 nil 时必须在 `[1, math.MaxInt32]` 内，否则报错 `limits.context_tokens must be between 1 and 2147483647`（字段名随字段变化），通过后转成 `*int32`。
  - 输入模态：原样复制（JSON `null` / 缺失得到 nil，`[]` 得到空切片并在下一步被拒绝）。
  - 调用 `ModelMetadata.Validate()`。
  - 任一模型转换失败，整个目录作废，错误形如 `provider "openai" model "gpt-x": <原因>`。内嵌目录失败即启动失败，在线目录失败即该地址失败。
- 目录中的每个模型都是候选，包括价格无法转换的模型。

### 匹配

打分与排序逻辑不变。`(*Source).Match` 返回 `[]contract.ModelMetadataMatchCandidate`。

### `Source`

除改名外行为不变：内嵌目录为初始值，`Refresh` 按地址顺序拉取（每个 30 秒超时、≤ 64 MiB、HTTP 200），singleflight 合并并发调用，全部失败时保留当前目录。

## 配置

`configx.Config.PricingURL` → `ModelMetadataURL`（`mapstructure:"model_metadata_url"`，环境变量 `PICOTERA_MODEL_METADATA_URL`）。校验规则不变，错误文案 `model_metadata_url must be an absolute http(s) url`。

## 服务端

- `Server.pricing` → `Server.modelMeta *modelmeta.Source`；`NewServer` 失败文案 `failed to load model metadata catalog: %w`。
- `handle_pricing_match.go`、`handle_pricing_refresh.go` 合并为 `handle_model_metadata.go`：`handleMatchModelMetadata`、`handleRefreshModelMetadata`、`refreshModelMetadataAtStartup`。日志与错误文案中的 `pricing catalog` 改为 `model metadata catalog`。
- `handlePutModel` 用 `input.Body.ModelMetadata.Validate()` 替代 `input.Body.Pricing.Validate()`，失败返回 400。

### 脚本上下文 `ctx.routedModel`

`pkg/jsx/types.go`：

```go
// ModelMetadata is the routed model's configured limits and modalities; null
// is unknown.
type ModelMetadata struct {
	ContextTokens   *int32   `json:"contextTokens"`
	MaxInputTokens  *int32   `json:"maxInputTokens"`
	MaxOutputTokens *int32   `json:"maxOutputTokens"`
	InputModalities []string `json:"inputModalities"`
}

type ModelSummary struct {
	Name        string            `json:"name"`
	Annotations map[string]string `json:"annotations"`
	ModelMetadata
}
```

四个字段始终存在，未知为 `null`。价格不进入脚本上下文。

`pkg/server`：

- `fetchModelAnnotations` 改为 `fetchModel(ctx, name) (map[string]string, jsx.ModelMetadata)`，同一次 `GetModelByName` 读出注解和元数据。模型不存在或查询失败时元数据全为 null（日志行为不变）；注解解码失败只影响注解。
- `gatewayModelState` 新增 `Metadata jsx.ModelMetadata`，在 `resolveAndRewriteModel` 首次解析和 `rewriteModel` 改名后与 `Annotations` 一起赋值。
- 新增 `func (m gatewayModelState) summary() jsx.ModelSummary`，`resolveAndRewriteModel` 和 `resolveAndSortCandidates` 两处 `PatchContext` 都用它构造 `RoutedModel`。候选解析对 `Annotations` 的覆盖逻辑不变，元数据不随候选解析变化。

### modelList 端点

`handleModelList` 改用 `ListAvailableModels`，条目结构：

```go
type modelEntry struct {
	ID              string   `json:"id"`
	Object          string   `json:"object"`
	ContextTokens   *int32   `json:"context_tokens,omitempty"`
	MaxInputTokens  *int32   `json:"max_input_tokens,omitempty"`
	MaxOutputTokens *int32   `json:"max_output_tokens,omitempty"`
	InputModalities []string `json:"input_modalities,omitempty"`
}
```

字段名与目录一致，未知的字段省略。

## 前端

### 数据层

- `api/index.ts`：`PricingMatchCandidate` → `ModelMetadataMatchCandidate`；新增 `export type InputModality = NonNullable<ModelView['inputModalities']>[number]`。
- `api/client.ts`：`matchPricing` → `matchModelMetadata`（失败文案「匹配模型元数据失败」），`refreshPricing` → `refreshModelMetadata`（失败文案「在线更新模型元数据失败」）。
- `api/queryKeys.ts`：`pricingMatches` → `modelMetadataMatches`（键前缀 `'modelMetadataMatches'`）。
- 新文件 `utils/modelMetadata.ts`：
  - `inputModalityOptions: { value: InputModality; label: string }[]`，顺序和文案：`text` 文本、`image` 图片、`pdf` PDF、`video` 视频、`audio` 音频。
  - `formatInputModality(m)` 返回对应文案。
  - `formatTokenCount(n)`：`n >= 1e6` 显示为保留至多两位小数的 `M`，`n >= 1e3` 显示为保留至多一位小数的 `K`，去掉末尾的 0（`1048576` → `1.05M`、`200000` → `200K`、`65536` → `65.5K`），否则原样。

### `ModelsView.vue`

- 「价格」列之后新增「上下文」列：显示 `formatTokenCount(contextTokens)`，`title` 列出三项 token 上限的完整数值（未知的显示「未知」）；`contextTokens` 未知时显示 `—`。
- 再新增「输入模态」列：每个模态一个 `Tag`，文案取 `formatInputModality`；未知时显示 `—`。
- 「匹配元数据」按钮所在单元格：价格为空时占价格一列；上下文与输入模态都未知时再并入这两列（即三者都没有时跨三列，只有价格时在价格之后跨两列）。按钮居左。
- 该按钮与行操作按钮的文案、`title`、`aria-label` 为「匹配元数据」，面板 key 改为 `model-metadata-match:${name}`。

### `ModelForm.vue`

「定价」之后新增：

- 「上下文长度」「最大输入 tokens」「最大输出 tokens」三个 `Input`，`inputmode="numeric"`，占位「未知」。表单内以字符串保存；提交时空串表示未知（字段省略），否则必须匹配 `/^[1-9]\d*$/` 且 `<= 2147483647`，不满足时显示「<字段名>必须是正整数」并中止提交。
- 「输入模态」：按 `inputModalityOptions` 渲染一排复选框；一个都不勾选表示未知（字段省略）。提交时按 `inputModalityOptions` 顺序输出。

### `ModelMetadataMatchPanel.vue`

由 `ModelPricingMatchPanel.vue` 改名：

- `kicker` 改为「匹配元数据」；空候选提示「没有找到候选」；在线更新失败的默认文案「在线更新模型元数据失败」。
- 价格对比区：候选 `pricing` 为空时不显示阶梯表，改用 `StateText`：当前有价格时为「候选没有价格，保存后将清除当前价格」，否则为「候选没有价格」。所有读取 `selected.pricing` 的计算属性和函数改为空值安全。
- 价格对比区之后新增「元数据对比」表，行依次为上下文长度、最大输入 tokens、最大输出 tokens、输入模态，列为「当前」「目标」；当前模型四项都未知时不显示「当前」列。token 用 `toLocaleString()` 显示完整数值，模态用 `formatInputModality` 以「、」连接，未知显示 `—`；显示「当前」列且目标值与当前值不同时，目标单元格加 `font-medium`。
- 保存：请求体为 `{ name, disabled, annotations }` 加上候选的 `pricing`、`contextTokens`、`maxInputTokens`、`maxOutputTokens`、`inputModalities`（候选中缺失的字段不放进请求体，即写为 NULL）。按钮文案「保存」/「保存中…」，失败默认文案「保存模型元数据失败」。

## 文档

- 根目录 `CLAUDE.md`：Package Layout 中 `pkg/pricing/` 一条改写为 `pkg/modelmeta/`（目录文件名、schema `1.1`、四项元数据与整份目录的校验规则、`PICOTERA_MODEL_METADATA_URL`、新 API 路径、`ModelMetadataMatchPanel`）；admin 列表中的 `match-pricing` / `refresh-pricing` 改为 `match-model-metadata` / `refresh-model-metadata`；Database Schema 中补充 `model` 的四个元数据列。
- `docs/scripting.md`：`routedModel` 一行的类型说明补充四个元数据字段及其 `null` 语义。
