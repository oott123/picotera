# API：模型目录

## 入口

| 入口 | 方法 | 说明 |
| --- | --- | --- |
| `/api/unified/v1/models` | GET（另注册 OPTIONS 处理预检） | 固定路由，不依赖运营者的端点配置 |
| modelList 类型端点（运营者配置的路径） | GET / HEAD | 其他方法返回 404 `route_not_found`，与现在一致 |

鉴权与网关相同：API key 可放在 `Authorization: Bearer`、`X-Api-Key`、`X-Goog-Api-Key` 或 `?key=` 中。失败时的状态码和错误体沿用网关（缺少或无效的 key 返回 401，key 或其所有者被禁用返回 403）。两个入口返回同一份文档，不记录 request 行。

## 响应 200

```json
{
  "object": "list",
  "data": [
    {
      "id": "claude-opus-4-5",
      "object": "model",
      "context_tokens": 200000,
      "max_output_tokens": 64000,
      "input_modalities": ["text", "image", "pdf"],
      "pricing": {
        "currency": "USD",
        "tiers": [
          {
            "min_input_tokens": 0,
            "input": 5,
            "output": 25,
            "cache_read": 0.5,
            "cache_write": 6.25,
            "cache_write_1h": 10,
            "implicit_cache_read": 0
          }
        ]
      },
      "endpoints": ["/anthropic/v1/messages", "/openrouter/v1/chat/completions"]
    }
  ],
  "endpoints": [
    {
      "path": "/anthropic/v1/messages",
      "name": "Anthropic",
      "type": "anthropicMessages",
      "prefix_match": false,
      "base_path": "/anthropic"
    },
    {
      "path": "/openrouter/v1/chat/completions",
      "name": "OpenRouter",
      "type": "openaiChatCompletions",
      "prefix_match": false,
      "base_path": "/openrouter/v1"
    }
  ],
  "exchange_rates": { "USD": 1 }
}
```

### `data[]`

按 `id` 升序，范围与现有 modelList 相同：未禁用、且至少有一个可用上游的模型。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 模型名 |
| `object` | string | 固定为 `"model"` |
| `context_tokens` | integer，可省略 | 上下文长度，未知时省略 |
| `max_input_tokens` | integer，可省略 | 最大输入 tokens，未知时省略 |
| `max_output_tokens` | integer，可省略 | 最大输出 tokens，未知时省略 |
| `input_modalities` | string[]，可省略 | `text` / `image` / `pdf` / `video` / `audio`，未知时省略 |
| `pricing` | object，可省略 | 模型级价格（不含 provider 条目上的价格覆盖），未设置时省略 |
| `pricing.currency` | string | 币种代码 |
| `pricing.tiers[]` | object[] | 按 `min_input_tokens` 严格升序，第一档为 0；价格单位为该币种每百万 tokens |
| `endpoints` | string[] | 服务该模型的端点路径，按网关候选顺序排列（规则见 `design.md`），始终存在，可以为空数组 |

`tiers[]` 的字段依次为 `min_input_tokens`、`input`、`output`、`cache_read`、`cache_write`、`cache_write_1h`、`implicit_cache_read`，与 `contract.PricingTier` 一一对应，改用 snake_case 命名，与本文档其他字段一致。

### `endpoints[]`

`data[].endpoints` 引用到的每个端点各出现一次，按 `path` 升序。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `path` | string | 端点路径（可含 `{name}` 占位符） |
| `name` | string | 端点名称 |
| `type` | string | 端点类型的字符串形式，与管理 API 的 `endpointType` 相同 |
| `prefix_match` | boolean | 是否为前缀端点 |
| `base_path` | string 或 `null` | 官方 SDK 的 base URL 路径部分，origin 拼上它就是 base URL；`""` 表示根路径，`null` 表示不能按 SDK 约定访问 |

### `exchange_rates`

对象，键为 `data[].pricing.currency` 中出现、且 `exchange_rate` 表里存在的币种代码，值为 `units_per_usd`（数字）。始终存在，可以为空对象。

## 错误

| 状态 | 场景 |
| --- | --- |
| 401 / 403 | 鉴权失败，错误体与网关相同 |
| 500 | 查询失败，或某个模型的 `pricing` 无法解码 |
