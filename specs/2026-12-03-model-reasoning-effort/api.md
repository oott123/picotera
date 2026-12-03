# API：模型推理强度

档位取值（按顺序）：`none`、`instant`、`minimal`、`low`、`medium`、`high`、`xhigh`、`max`。

## 管理 API（`/api/picotera`）

### 变更：模型对象 `ModelView`

`GET /models`、`GET /models/{name}`、`PUT /models` 的模型对象新增两个可选字段：

| 字段 | 类型 | 缺失 | 约束 |
| --- | --- | --- | --- |
| `reasoningEfforts` | string[] | 未知 | 每项为档位取值，按档位顺序严格递增；`[]` 表示模型不支持推理强度 |
| `defaultReasoningEffort` | string | 未知 | 档位取值，且必须出现在 `reasoningEfforts` 中 |

`PUT /models` 为整体替换，请求中缺失的字段写为未知。违反约束返回 422（Huma 校验）或 400（handler 复核），错误文案见 `design.md`。

```json
{
  "name": "gpt-5-4",
  "disabled": false,
  "reasoningEfforts": ["none", "low", "medium", "high", "xhigh"],
  "defaultReasoningEffort": "none",
  "annotations": {}
}
```

```json
{ "name": "gpt-4o", "disabled": false, "reasoningEfforts": [], "annotations": {} }
```

### 变更：`POST /model-metadata/matches`

候选对象 `ModelMetadataMatchCandidate` 同样新增 `reasoningEfforts`、`defaultReasoningEffort`，取自目录，语义与上表相同。

## 网关：模型目录（`GET /api/unified/v1/models` 与 modelList 端点）

`data[]` 条目新增两个可选字段，未知时省略：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `reasoning_efforts` | string[] | 可用推理强度；`[]` 表示不支持 |
| `default_reasoning_effort` | string | 默认推理强度 |

```json
{
  "id": "claude-opus-5-5",
  "object": "model",
  "reasoning_efforts": ["low", "medium", "high", "xhigh", "max"],
  "default_reasoning_effort": "medium",
  "endpoints": ["/anthropic/v1/messages"]
}
```

## 脚本：`ctx.routedModel`

```ts
type ReasoningEffort = 'none' | 'instant' | 'minimal' | 'low' | 'medium' | 'high' | 'xhigh' | 'max'

type ModelSummary = {
  name: string
  annotations: Record<string, string>
  contextTokens: number | null
  maxInputTokens: number | null
  maxOutputTokens: number | null
  inputModalities: ('text' | 'image' | 'pdf' | 'video' | 'audio')[] | null
  reasoningEfforts: ReasoningEffort[] | null // [] = 不支持
  defaultReasoningEffort: ReasoningEffort | null
}
```

两个字段始终存在；模型未在 `model` 表中配置时均为 `null`。`rewriteModel` 改写模型名后随新模型更新。

## 模型元数据目录（schema `1.2`）

`schema_version` 必须为 `"1.2"`。模型条目新增读取：

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `reasoning_efforts` | 字符串数组或 `null`，可缺失 | `null` / 缺失为未知，`[]` 为不支持 |
| `default_reasoning_effort` | 字符串或 `null`，可缺失 | `null` / 缺失为未知 |

约束与管理 API 相同，任一模型不满足则整份目录作废。
