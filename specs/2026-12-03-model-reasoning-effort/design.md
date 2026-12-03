# 设计：模型推理强度

## 概览

模型元数据新增两项：

- **可用推理强度**（`reasoningEfforts`）：模型接受的推理强度档位列表。三种状态——未知（缺失）、不支持（`[]`）、支持（非空列表）。
- **默认推理强度**（`defaultReasoningEffort`）：不指定推理强度时模型自身采用的档位，缺失为未知。

两项与现有四项元数据走同一条链路：模型元数据目录（schema `1.2`）→ 匹配候选 → `model` 表 → 管理 API / 编辑表单 / 匹配面板 → 脚本 `ctx.routedModel` → 模型目录接口。它们只是描述，网关不据此改写请求。

pi 插件用可用推理强度生成 pi 的 `reasoning` 与 `thinkingLevelMap`。pi 没有「模型默认推理强度」这一概念（默认档位是 pi 的用户设置），插件不读取默认推理强度。

## 档位

取值和顺序固定为：

```
none, instant, minimal, low, medium, high, xhigh, max
```

档位值是各家 API 的推理强度原值，原样存储和展示，不做翻译。

规则：

- 列表中的档位必须按上面的顺序严格递增（同时排除重复）。
- 默认推理强度必须出现在可用推理强度列表中：可用推理强度未知或为 `[]` 时，默认推理强度只能未知。

## `contract`

`pkg/contract/model_metadata.go`：

```go
// ReasoningEfforts is every supported reasoning effort in ascending order,
// kept in step with the enum tags on ModelMetadata.
var ReasoningEfforts = []string{"none", "instant", "minimal", "low", "medium", "high", "xhigh", "max"}

type ModelMetadata struct {
	Pricing         *Pricing `json:"pricing,omitempty"`
	ContextTokens   *int32   `json:"contextTokens,omitempty" minimum:"1"`
	MaxInputTokens  *int32   `json:"maxInputTokens,omitempty" minimum:"1"`
	MaxOutputTokens *int32   `json:"maxOutputTokens,omitempty" minimum:"1"`
	InputModalities []string `json:"inputModalities,omitempty" enum:"text,image,pdf,video,audio" minItems:"1" uniqueItems:"true"`
	// ReasoningEfforts: nil is unknown, an empty list means the model takes no
	// reasoning effort.
	ReasoningEfforts       *[]string `json:"reasoningEfforts,omitempty" enum:"none,instant,minimal,low,medium,high,xhigh,max" uniqueItems:"true"`
	DefaultReasoningEffort *string   `json:"defaultReasoningEffort,omitempty" enum:"none,instant,minimal,low,medium,high,xhigh,max"`
}
```

`ReasoningEfforts` 用 `*[]string`：`omitempty` 只省略 nil 指针，指向空切片的指针序列化为 `[]`，于是「缺失 = 未知」与 `[]` 在 JSON 中可区分，与其余字段「缺失 = 未知」的约定一致。

`Validate()` 在现有检查之后追加：

- `ReasoningEfforts` 非 nil 时逐项检查：不在 `ReasoningEfforts` 取值集合中报 `reasoningEfforts[%d] %q is not a supported reasoning effort`；不大于前一项（按取值集合中的下标比较）报 `reasoningEfforts[%d] %q must come after %q`。
- `DefaultReasoningEffort` 非 nil 时：不在取值集合中报 `defaultReasoningEffort %q is not a supported reasoning effort`；`ReasoningEfforts` 为 nil 报 `defaultReasoningEffort requires reasoningEfforts`；不在列表中报 `defaultReasoningEffort %q is not in reasoningEfforts`。

`pkg/contract/model.go`：

- `ToModelView`：`db.Model.ReasoningEfforts`（`[]string`）为 nil 时视图字段为 nil，否则取其地址；`DefaultReasoningEffort`（`pgtype.Text`）无效时为 nil。
- `FromModelView`：视图字段为 nil 时参数为 nil 切片，否则为 `*v`；JSON `[]` 解码得到的是非 nil 空切片，原样传下去。
- 新增私有辅助函数 `sliceToPtr` / `ptrToSlice`、`textToPtr` / `ptrToText`，与已有的 `int4ToPtr` / `ptrToInt4` 放在一起。

pgx 的数组编解码保持 nil 与空切片的区别：nil 切片写为 SQL NULL，非 nil 空切片写为 `'{}'`；读取时 NULL 得到 nil，`'{}'` 得到非 nil 空切片。整条链路依赖这一点，不需要额外编码。

## 数据库

迁移 `056_model_reasoning_effort.sql`：

```sql
-- +goose Up
ALTER TABLE model
  ADD COLUMN reasoning_efforts TEXT[],
  ADD COLUMN default_reasoning_effort TEXT;

-- +goose Down
ALTER TABLE model
  DROP COLUMN default_reasoning_effort,
  DROP COLUMN reasoning_efforts;
```

`reasoning_efforts` 为 NULL 表示未知，`'{}'` 表示不支持。取值规则由 `ModelMetadata.Validate` 保证，不加 CHECK 约束（与其余元数据列一致）。已有模型两列为 NULL。

`db/queries/model.sql`：`GetModelByName` / `GetModels` 的列表补上两列；`UpsertModel` 增加 `$9`、`$10` 并在 `ON CONFLICT DO UPDATE` 中一并覆盖。

`db/queries/routing.sql`：`ListAvailableModels` 补选 `m.reasoning_efforts`、`m.default_reasoning_effort`。

改完运行 `sqlc generate`。

## `pkg/modelmeta`

- `schemaVersion = "1.2"`，严格相等。
- 目录模型结构新增：
  ```go
  ReasoningEfforts       *[]string `json:"reasoning_efforts"`
  DefaultReasoningEffort *string   `json:"default_reasoning_effort"`
  ```
  JSON `null` 与字段缺失都得到 nil（未知），`[]` 得到指向空切片的指针（不支持）。
- `convertModelMetadata` 原样复制这两个字段，再由已有的 `meta.Validate()` 检查。一个模型不合法则整份目录作废，错误形如 `provider "openai" model "gpt-x": reasoningEfforts[1] "low" must come after "medium"`。
- 匹配候选 `ModelMetadataMatchCandidate` 内嵌 `ModelMetadata`，自动带上两个新字段。

## 服务端

### 脚本上下文 `ctx.routedModel`

`pkg/jsx/types.go` 的 `ModelMetadata` 新增：

```go
// ReasoningEfforts is null when unknown and [] when the model takes no
// reasoning effort.
ReasoningEfforts       []string `json:"reasoningEfforts"`
DefaultReasoningEffort *string  `json:"defaultReasoningEffort"`
```

字段始终存在。`ReasoningEfforts` 用普通切片：nil 序列化为 `null`，空切片序列化为 `[]`，正是脚本侧要看到的三种状态。`fetchModel`（`pkg/server/annotations.go`）直接取 `row.ReasoningEfforts`，`DefaultReasoningEffort` 从 `pgtype.Text` 转换；模型不存在时两者为 `null`。

### 模型目录接口

`modelCatalogEntry`（`pkg/server/model_catalog.go`）新增：

```go
ReasoningEfforts       *[]string `json:"reasoning_efforts,omitempty"`
DefaultReasoningEffort *string   `json:"default_reasoning_effort,omitempty"`
```

未知时省略，`[]` 原样输出。`buildModelCatalog` 循环中构造条目（不含价格）的部分提取为 `newModelCatalogEntry(m db.ListAvailableModelsRow, paths []string) modelCatalogEntry`，便于不连数据库测试；切片非 nil 时取其地址，默认值经新增的 `pgTextToPtr`（与 `pgInt4ToPtr` 放在一起）转换。价格仍在循环中解码并赋值。

### 管理 API

`handlePutModel` 已调用 `ModelMetadata.Validate()`，无需改动。

## 前端

### 数据层

- 重新生成 `openapi.yaml` 与 `dashboard/src/openapi-types.d.ts`。
- `api/index.ts`：新增 `export type ReasoningEffort = NonNullable<ModelView['defaultReasoningEffort']>`。
- `utils/modelMetadata.ts`：
  - `reasoningEffortOptions: ReasoningEffort[]`，即八个档位按顺序排列；它也是复选框顺序和提交顺序。
  - `formatReasoningEfforts(list)`：未知（`null` / `undefined`）为 `—`，`[]` 为「不支持」，否则以「、」连接档位原值。

### `ModelForm.vue`

「输入模态」之后新增：

- 「推理强度」：一个 `SegmentedControl`，选项为「未知」「不支持」「支持」。选「支持」时下方出现八个档位复选框（文案为档位原值，等宽字体）。
- 「默认推理强度」：仅在「支持」时显示，`Select`，选项为「未知」（值 `''`）加当前勾选的档位（按档位顺序），`searchable` 关闭。
- 表单状态：`reasoningMode: 'unknown' | 'unsupported' | 'supported'`、`reasoningEfforts: ReasoningEffort[]`、`defaultReasoningEffort: ReasoningEffort | ''`。初始值由模型推出：`reasoningEfforts` 缺失为 `unknown`，`[]` 为 `unsupported`，否则为 `supported` 并带出列表与默认值。
- 提交：
  - `unknown`：两个字段都不放进请求体。
  - `unsupported`：`reasoningEfforts: []`，不带默认值。
  - `supported`：按 `reasoningEffortOptions` 顺序输出勾选的档位；一个都没勾选时显示「请至少勾选一个推理强度档位」并中止；默认值非空且不在勾选项中时显示「默认推理强度必须是已勾选的档位」并中止；默认值为空串时不带该字段。
- 切换模式、取消勾选都不自动改动其他字段，不一致在提交时报错。

### `ModelMetadataMatchPanel.vue`

- 「元数据对比」表在「输入模态」之后追加两行：「可用推理强度」（`formatReasoningEfforts`）、「默认推理强度」（档位原值，未知为 `—`）。差异高亮规则与已有行一致。
- `hasCurrentMetadata` 增加条件：`reasoningEfforts != null` 或 `defaultReasoningEffort != null`。
- 保存：候选 `reasoningEfforts != null` 时写入（包括 `[]`），`defaultReasoningEffort != null` 时写入；缺失的字段不进请求体，即写为未知。

### `ModelsView.vue`

不改动。表格不显示推理强度，「匹配元数据」按钮的合并规则不变。`toggleDisabled` 以 `{ ...m }` 整体回写，新字段随之保留。

## pi 插件（`integrations/pi`）

### 目录解析（`src/catalog.ts`）

`CatalogModel` 新增 `reasoning_efforts?: string[]`。`parseModel` 在字段存在时要求为数组、每项为非空字符串，允许空数组；与 `input_modalities` 一样不限定取值集合，未知档位交给映射层忽略。`default_reasoning_effort` 不读取。

### 映射（`src/models.ts`）

pi 的思考档位为 `off`、`minimal`、`low`、`medium`、`high`、`xhigh`、`max`，`thinkingLevelMap` 把它们映射到 API 原值，`null` 表示该档位不可用，缺省表示交给 pi 的协议实现决定。

新增 `toPiThinking(efforts, api, sameApi)`，返回 `{ thinkingLevelMap }` 或 `undefined`：

1. `efforts` 缺失或为 `[]` 时返回 `undefined`。
2. 对 `low`、`medium`、`high`、`xhigh`、`max` 五个档位：`efforts` 含该档位时映射为同名字符串，否则为 `null`。
3. `minimal`：`efforts` 含 `minimal` 时为 `"minimal"`；否则含 `instant` 时为 `"instant"`；都不含时为 `null`。
4. `api` 为 `google-generative-ai` 时，第 2、3 步得到的值不在 `minimal`、`low`、`medium`、`high`、`xhigh` 之中的（即 `"max"`、`"instant"`）改为 `null`，因为 pi 的 Gemini 实现只接受这五个值，其余会直接抛错。
5. 六个档位全为 `null`（例如列表里只有 `none`）时返回 `undefined`。
6. `off`：
   - `efforts` 含 `none` 时为 `"none"`；
   - 否则 `api` 为 `openai-responses` 时为 `null`——pi 的 Responses 实现在关闭思考时会发送 `effort: "none"`，模型不接受 `none` 就只能禁止关闭；
   - 否则同协议内置模型的 `thinkingLevelMap` 有 `off` 键时照抄其值（可能为 `null`），没有则不设置。Anthropic 与 Gemini 用独立开关关闭思考，与推理强度列表无关。

`toPiModel` 中：

- `toPiThinking` 返回结果时：`reasoning` 为 `true`，`thinkingLevelMap` 使用该结果。
- 返回 `undefined` 时保持现状：`reasoning` 取内置模型的值（默认 `false`），`thinkingLevelMap` 借用同协议内置模型。`[]` 也走这一步，因为不支持推理强度的模型仍可能用 token 预算思考（例如 `claude-sonnet-4-5`）。

`compat`、`promptCache` 的借用规则不变。

### 发布

`CHANGELOG.md` 顶部新增 `## [Unreleased]` 一节，记录思考档位改为取自 PicoTera 的可用推理强度。`package.json` 的版本号不改。

## 文档

- 根目录 `CLAUDE.md`：
  - Package Layout 中 `pkg/modelmeta/` 一条：schema 改为 `1.2`，元数据补充 `reasoningEfforts`（档位集合与顺序、`null` 未知 / `[]` 不支持）与 `defaultReasoningEffort`（必须在列表中）。
  - Database Schema 中 `model` 的元数据列补充迁移 056 的两列及其 NULL / `'{}'` 语义；「`PUT /models` 和匹配面板整体覆盖」的列数随之更新。
  - Model catalog 段补充 `reasoning_efforts` / `default_reasoning_effort`。
- `docs/scripting.md`：`routedModel` 一行补充 `reasoningEfforts: (...)[] | null`（`[]` 为不支持）与 `defaultReasoningEffort: ... | null`。
- `docs/pi-provider.md`：「模型字段」一节说明 `reasoning` 与 `thinkingLevelMap` 的来源及上述映射规则、默认推理强度不使用；「模型目录接口」的示例与字段说明补充两个新字段。
