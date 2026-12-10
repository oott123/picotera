# pi 提供商插件

`pi-picotera` 是 [pi](https://pi.dev) 的提供商插件，为 pi 注册一个 id 为 `picotera` 的提供商：从 PicoTera 实例读取模型列表、元数据和价格，请求经 PicoTera 转发。

## 安装

```bash
pi install npm:pi-picotera
```

插件需要一个 PicoTera API key，和网关请求使用的 key 相同。

## 配置

插件需要三项配置：

| 配置 | 环境变量 | `auth.json` 字段 |
| --- | --- | --- |
| API key | `PICOTERA_API_KEY` | `key` |
| 实例地址 | `PICOTERA_URL` | `env.PICOTERA_URL` |
| 路由 | `PICOTERA_ROUTE` | `env.PICOTERA_ROUTE` |

实例地址只能是 origin，例如 `https://picotera.example.com`，不带路径和末尾斜杠。三项逐项合并，`auth.json` 中的值优先于环境变量；任何一项缺失时视为未配置，取值不合法时报错并指出出错的配置项及其来源。

### 交互登录

在 pi 中执行 `/login picotera`，依次输入实例地址和 API key，再从列表中选择路由。列表只包含至少有一个模型可用的路由。登录结果写入 `~/.pi/agent/auth.json`。

### 手工编写 `auth.json`

```json
{
  "picotera": {
    "type": "api_key",
    "key": "!pass show picotera/api-key",
    "env": {
      "PICOTERA_URL": "https://picotera.example.com",
      "PICOTERA_ROUTE": "unified:auto"
    }
  }
}
```

`key` 支持 pi 的 `!command` 写法，由 pi 执行命令并取其输出。

### 仅用环境变量

```bash
export PICOTERA_API_KEY=sk-...
export PICOTERA_URL=https://picotera.example.com
export PICOTERA_ROUTE=unified:auto
pi
```

## 路由

| `PICOTERA_ROUTE` | 请求发往 | 可用模型 |
| --- | --- | --- |
| `unified:auto` | 与模型首选渠道同协议的 unified 路由 | 有生成端点的模型 |
| `unified:anthropic-messages` | `/api/unified/v1/messages` | 同上 |
| `unified:openai-responses` | `/api/unified/v1/responses` | 同上 |
| `unified:openai-completions` | `/api/unified/v1/chat/completions` | 同上 |
| `unified:google-generative-ai` | `/api/unified/v1beta/models/{model}:streamGenerateContent` | 同上 |
| `endpoint:<path>` | 实例上路径为 `<path>` 的端点 | 该端点服务的模型 |

「生成端点」指 Anthropic Messages、OpenAI Responses、OpenAI Chat Completions、Gemini streamGenerateContent 四种类型的端点。

`unified:auto` 按网关的候选顺序取模型的第一个生成端点，用它的协议发请求，所以网关首先尝试的渠道无需 llmbridge 转换。模型列表每次刷新都会重新计算协议。

`endpoint:<path>` 只能选择按官方 SDK 约定可访问的端点：Anthropic、OpenAI 类端点的路径以 `/v1/messages`、`/responses`、`/chat/completions` 结尾且 `modelPath` 为 `model`；Gemini 端点的路径形如 `<base>/models/{x}:streamGenerateContent` 且 `modelPath` 为 `{x}`；或者是前缀端点。所选端点被删除或不再服务任何模型时，刷新模型会报错，需要重新 `/login picotera` 或修改 `PICOTERA_ROUTE`。

## 模型字段

上下文长度、最大输出、输入模态、可用推理强度和价格以 PicoTera 为准。PicoTera 没有提供的字段，按模型 ID 从 pi 内置目录借用：

* 同协议匹配：Anthropic Messages、OpenAI Responses、Gemini 分别查 pi 内置的 `anthropic`、`openai`、`google` 提供商中同 ID 且同协议的模型，借用显示名、`reasoning`、上下文与输出上限、输入模态，以及 `thinkingLevelMap`、`compat`、`promptCache`。
* 同 ID 匹配：同协议没有匹配时，取 pi 内置目录中第一个同 ID 的模型，只借用显示名、`reasoning`、上下文与输出上限、输入模态。OpenAI Chat Completions 总是走这一步。

都没有匹配时，上下文为 128000，最大输出为 16384，`reasoning` 为 `false`，显示名为模型 ID。

PicoTera 给出非空的可用推理强度时，`reasoning` 为 `true`，`thinkingLevelMap` 由该列表生成，不再借用内置模型：

* `low`、`medium`、`high`、`xhigh`、`max` 映射到同名推理强度，列表中没有的档位不可用。
* `minimal` 映射到 `minimal`；没有 `minimal` 时用 `instant`。
* Gemini 只接受 `minimal`、`low`、`medium`、`high`、`xhigh`，映射到 `max` 或 `instant` 的档位不可用。
* `off`：列表含 `none` 时映射到 `none`；否则 OpenAI Responses 下不可关闭思考，其他协议沿用同协议内置模型的 `off`。

可用推理强度未知、为空，或者只有 `none` 时，`reasoning` 和 `thinkingLevelMap` 仍按上面的规则借用。默认推理强度不使用，pi 的默认思考档位由其自身设置决定。

价格按 PicoTera 的汇率换算为美元，阶梯价格对应 pi 的 `tiers`；1 小时缓存写入和隐式缓存读取的价格不映射。模型没有价格，或其币种没有汇率时，费用为 0，与 PicoTera 不记录费用一致。

## 会话

请求带上 pi 的会话 ID，PicoTera 据此把同一会话的请求归入一条 trace：

* Anthropic Messages、OpenAI Chat Completions：模型的 `compat.sendSessionAffinityHeaders` 设为 `true`，由 pi 发送 `x-session-affinity`。
* OpenAI Responses：pi 自带的 `x-client-request-id`。
* Gemini：插件添加 `X-PicoTera-Session-Id`，PicoTera 不会把它转发给上游。请求中已有同名头（不区分大小写）时保留原值。

缓存保留设为 `none` 时，pi 不发送前两种头，这些请求不归入 trace。

## 离线启动

刷新成功后，模型列表持久化在 pi 的模型缓存中。pi 下次启动时先恢复缓存，再在线刷新；刷新失败时保留上一次的列表。

## 已知限制

* 所选协议与网关实际选中的上游协议不同时，请求经 llmbridge 转换，例如 `unified:anthropic-messages` 下的 GPT 模型，或 `unified:auto` 下发生了跨协议 failover，或 `sortProviders` 脚本调整了渠道顺序。
* 借用的 `compat` 是 pi 按直连官方 API 编写的，经 PicoTera 转发到其他上游时不一定成立。

## 模型目录接口

插件读取的是 `GET /api/unified/v1/models`，用 API key 鉴权。modelList 类型的端点返回同一份文档。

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
      "reasoning_efforts": ["low", "medium", "high", "xhigh", "max"],
      "default_reasoning_effort": "high",
      "pricing": {
        "currency": "USD",
        "tiers": [
          { "min_input_tokens": 0, "input": 5, "output": 25, "cache_read": 0.5, "cache_write": 6.25, "cache_write_1h": 10, "implicit_cache_read": 0 }
        ]
      },
      "endpoints": ["/anthropic/v1/messages"]
    }
  ],
  "endpoints": [
    { "path": "/anthropic/v1/messages", "name": "Anthropic", "type": "anthropicMessages", "prefix_match": false, "base_path": "/anthropic" }
  ],
  "exchange_rates": { "USD": 1 }
}
```

* `data[].endpoints`：服务该模型的端点路径，按网关候选顺序排列。同一渠道的多个协议中，Anthropic Messages、OpenAI Responses、OpenAI Chat Completions、Gemini streamGenerateContent、Gemini generateContent 依次靠前。
* `data[].reasoning_efforts`：可用推理强度，取值按 `none`、`instant`、`minimal`、`low`、`medium`、`high`、`xhigh`、`max` 的顺序排列；`[]` 表示模型不支持推理强度，未知时省略。
* `data[].default_reasoning_effort`：默认推理强度，必定出现在 `reasoning_efforts` 中，未知时省略。
* `endpoints[].base_path`：官方 SDK 的 base URL 路径部分，实例 origin 拼上它即为 base URL；`null` 表示该端点不能按 SDK 约定访问。
* `exchange_rates`：价格中出现的币种对美元的汇率（每美元兑多少该币种）。
