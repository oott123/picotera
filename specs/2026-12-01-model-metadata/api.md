# API：模型元数据

## 管理 API（`/api/picotera`）

### 变更：模型对象 `ModelView`

`GET /models`、`GET /models/{name}`、`PUT /models` 的模型对象新增四个可选字段，字段缺失表示未知：

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `contextTokens` | integer (int32) | `>= 1` |
| `maxInputTokens` | integer (int32) | `>= 1` |
| `maxOutputTokens` | integer (int32) | `>= 1` |
| `inputModalities` | string[] | 至少一项，不重复，每项 ∈ `text`、`image`、`pdf`、`video`、`audio` |

`pricing` 不变。`PUT /models` 为整体替换，请求中缺失的字段写为未知。违反约束返回 422（Huma 校验）或 400（handler 复核）。

```json
{
  "name": "claude-haiku-4-5",
  "disabled": false,
  "pricing": { "currency": "USD", "tiers": [ ... ] },
  "contextTokens": 200000,
  "maxOutputTokens": 64000,
  "inputModalities": ["text", "image", "pdf"],
  "annotations": {}
}
```

### 替换：`POST /pricing/matches` → `POST /model-metadata/matches`

- OperationID：`matchModelMetadata`，admin 组。
- Summary：`Match model metadata candidates for a model against the current catalog`
- 请求体不变：`{ "targetModel": string }`。
- 响应 `MatchModelMetadataResponse`：

```go
type ModelMetadataMatchCandidate struct {
	ProviderID   string `json:"providerId" example:"anthropic"`
	ProviderName string `json:"providerName" example:"Anthropic"`
	ModelID      string `json:"modelId" example:"claude-sonnet-4-6"`
	ModelName    string `json:"modelName" example:"Claude Sonnet 4.6"`
	Score        int    `json:"score" example:"0"`
	ModelMetadata
}

type MatchModelMetadataResponse struct {
	Body struct {
		Candidates []ModelMetadataMatchCandidate `json:"candidates"`
	}
}
```

`pricing` 由必有字段变为可选：目录中价格无法转换的模型也会作为候选返回，此时不带 `pricing`。

### 替换：`POST /pricing/refresh` → `POST /model-metadata/refresh`

- OperationID：`refreshModelMetadata`，admin 组。
- Summary：`Fetch the online model metadata catalog and replace the in-memory one`
- 响应 `RefreshModelMetadataResponse`，结构与原 `RefreshPricingResponse` 相同（`sourceUrl`、`generatedAt`），`sourceUrl` 的 example 改为 `https://raw.githubusercontent.com/oott123/picotera/refs/heads/master/pkg/modelmeta/models.json`。
- 全部地址失败返回 502，`detail` 为 `failed to refresh model metadata catalog`。

原 `/pricing/matches`、`/pricing/refresh` 删除。

## 网关：modelList 端点

响应中每个条目在 `id`、`object` 之外附带已知的元数据，未知的字段省略：

```json
{
  "object": "list",
  "data": [
    {
      "id": "claude-haiku-4-5",
      "object": "model",
      "context_tokens": 200000,
      "max_output_tokens": 64000,
      "input_modalities": ["text", "image", "pdf"]
    },
    { "id": "my-local-model", "object": "model" }
  ]
}
```

## 脚本：`ctx.routedModel`

```ts
type ModelSummary = {
  name: string
  annotations: Record<string, string>
  contextTokens: number | null
  maxInputTokens: number | null
  maxOutputTokens: number | null
  inputModalities: ('text' | 'image' | 'pdf' | 'video' | 'audio')[] | null
}
```

模型未在 `model` 表中配置时四个字段均为 `null`。`rewriteModel` 改写模型名后，四个字段随新模型更新。

## 配置

| 环境变量 | 说明 |
| --- | --- |
| `PICOTERA_MODEL_METADATA_URL` | 替换 `PICOTERA_PRICING_URL`。单个绝对 http(s) 地址，配置后只从它在线更新目录。 |
