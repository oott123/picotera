# 设计：pi.dev 提供商插件

## 概览

1. picotera 新增一份「模型目录」文档：每个可用模型带上元数据、价格，以及能服务它的端点列表（按网关的候选顺序排列）；另附端点描述（含 SDK base path）和汇率。文档通过新的固定路由 `GET /api/unified/v1/models` 提供，modelList 类型端点也改为返回同一份文档。两者都用 API key 鉴权。
2. 新增 pi 插件 `integrations/pi/`（npm 包 `pi-picotera`），注册一个原生 pi `Provider`，id 为 `picotera`：
   - `/login picotera` 依次录入实例地址、API key，再选择路由：unified 的五个选项之一，或实例上的某个自定义端点。
   - `refreshModels` 拉取模型目录，按所选路由筛选模型并转换为 pi 模型；pi 专有字段按模型 ID 从 pi 内置目录借用。
   - 请求转发交给 pi 内置的 API 实现，按模型的 `api` 分派。

picotera 的模型元数据字段、数据库结构、管理 API 和前端都不变，`openapi.yaml` 也不变（新路由不是 Huma operation）。

## 服务端：模型目录

### 文档组装

新文件 `pkg/server/model_catalog.go`，在 `*Server` 上实现 `serveModelCatalog(w, r, auth clientAuth)`：鉴权失败走 `handleGatewayErr`，否则组装文档并以 200 返回。组装需要四次查询：

- `ListAvailableModels`：在现有列之外多返回 `m.pricing`。
- `ListAvailableModelRoutes`（新增）：过滤条件与 `ListAvailableModels` 的 `EXISTS` 子查询相同（模型、provider、provider_models 条目均未禁用，`upstream_url`、`credentials` 非空，条目的 `endpoints` 限制），每个 `(模型, provider, 端点路径)` 一行，返回 `model_name`、`provider_id`、`endpoint_path`、`entry_priority`（条目 `priority`，缺省 0）、`provider_priority`。
- `GetEndpoints`：端点行（类型、名称、`prefix_match`、`model_path`）。
- `GetExchangeRates`：汇率。

组装规则：

- 模型条目的元数据字段与现在相同；`pricing` 由 `contract.PricingFromJSONB` 解码，解码失败返回 500。
- 模型条目的 `endpoints`：对同一 `(模型, 端点路径)` 取得分最高的 provider（得分 = `entry_priority + provider_priority`，同分取 provider id 较大者，与 `compareCandidateOrder` 一致），再把端点路径排序：
  1. 按该 provider 的得分降序，同分按 provider id 降序（即 `compareCandidateOrder`）；
  2. 再按端点类型排序：anthropicMessages、openaiResponses、openaiChatCompletions、geminiStreamGenerateContent、geminiGenerateContent、其他类型；
  3. 最后按路径升序。

  第一项就是网关最先尝试的渠道；同一渠道挂了多个协议时，第 2 条把能力更完整的协议排在前面。在 `endpoint` 表里找不到对应行的路径直接跳过。
- 顶层 `endpoints`：所有模型条目引用到的端点各出现一次，按路径升序。
- 顶层 `exchange_rates`：返回的价格里出现的每个币种，只要 `exchange_rate` 表里有，就给出 `code → units_per_usd`。

排序和 base path 计算写成纯函数（`orderModelEndpoints`、`endpointBasePath`），便于单测。

### `base_path`

`base_path` 是官方 SDK 访问该端点时 base URL 的路径部分，客户端用实例 origin 拼上它即可。只对生成类端点计算，其余为 `null`：

| 端点 | 条件 | `base_path` |
| --- | --- | --- |
| 任意生成类型，`prefix_match = true` | — | `path` |
| anthropicMessages | 路径以 `/v1/messages` 结尾，`model_path = "model"` | 去掉 `/v1/messages` |
| openaiResponses | 路径以 `/responses` 结尾，`model_path = "model"` | 去掉 `/responses` |
| openaiChatCompletions | 路径以 `/chat/completions` 结尾，`model_path = "model"` | 去掉 `/chat/completions` |
| geminiGenerateContent | 路径形如 `<base>/models/{x}:generateContent`，`model_path = "{x}"` | `<base>` |
| geminiStreamGenerateContent | 路径形如 `<base>/models/{x}:streamGenerateContent`，`model_path = "{x}"` | `<base>` |

去掉后缀后剩下的部分如果还含 `{` 或 `}`，结果是 `null`。不满足条件的生成类端点也是 `null`。空串表示 origin 根路径，是合法值。

### 路由

- `server.go` 的 unified 路由组（已挂 `corsMiddleware`）中注册 `GET /api/unified/v1/models` 和对应的 OPTIONS，处理函数为 `handleUnifiedModels`：先调 `authenticateGatewayClient`，再调 `serveModelCatalog`。路径常量 `unifiedModelsPath` 定义在 `unified_routes.go`。它不属于生成路由，所以不加进 `unifiedRoutes`、不进端点标签列表，也不记录 request 行。
- `handleModelList` 保留 GET/HEAD 方法检查，之后调用 `serveModelCatalog`。原来的内联 `modelEntry` 移除。

## 插件

### 包结构

```
integrations/pi/
  package.json          # pi-picotera, "type": "module", pi.extensions = ["./src/index.ts"]
  pnpm-workspace.yaml   # packages: []，让这个目录成为独立的 pnpm 项目
  pnpm-lock.yaml
  tsconfig.json
  CHANGELOG.md
  src/index.ts          # 扩展入口：pi.registerProvider(createPicoteraProvider())
  src/provider.ts       # Provider：auth、getModels、refreshModels、stream
  src/catalog.ts        # 模型目录类型、严格校验、fetchCatalog
  src/route.ts          # 路由选项：解析、列出可选项、映射到 pi api 与 baseUrl
  src/models.ts         # 目录 → pi 模型（筛选、字段转换、价格换算、借用内置字段）
  src/builtin.ts        # 内置目录查询，基于 @earendil-works/pi-ai/providers/all
  src/*.test.ts
```

- 嵌套的 `pnpm-workspace.yaml` 让 pnpm 把该目录当作独立根目录，根工作区、Dockerfile、nix 的 `pnpmDeps` 都不受影响。
- pi 直接加载 TypeScript 源码，所以包里发布 `src/`，不需要构建步骤。模块间用带 `.ts` 后缀的相对导入。
- `@earendil-works/pi-ai` 和 `@earendil-works/pi-coding-agent` 按 pi 的约定写在 `peerDependencies`（`"*"`），同时作为 devDependencies 供类型检查使用。没有运行时依赖。
- 脚本：`test` = `node --test src/*.test.ts`（依赖 Node 内置的类型剥离），`type-check` = `tsc --noEmit`。被测模块（`catalog.ts`、`route.ts`、`models.ts`）只用 `import type` 引入 pi 的类型；内置目录查询以函数参数的形式注入，测试时可以替换。
- 面向最终用户的字符串（登录提示、错误信息）用英文。

### 凭据与登录

配置由三项组成，每项都可以来自 `/login picotera` 存下的凭据，也可以来自环境变量：

| 配置 | 凭据字段 | 环境变量 |
| --- | --- | --- |
| picotera API key | `key` | `PICOTERA_API_KEY` |
| 实例 origin | `env.PICOTERA_URL` | `PICOTERA_URL` |
| 路由选项 id（见下节） | `env.PICOTERA_ROUTE` | `PICOTERA_ROUTE` |

按 pi 的约定逐项合并，凭据优先：`credential.key ?? ctx.env("PICOTERA_API_KEY")`，另外两项同理。环境变量通过 `AuthContext.env` 读取。

存储凭据就是 `~/.pi/agent/auth.json` 中的 `picotera` 条目（`{ "type": "api_key", "key", "env": { "PICOTERA_URL", "PICOTERA_ROUTE" } }`），用户也可以手工编写；`key` 支持 pi 的 `!command` 写法，命令由 pi 执行。手写的值没有经过登录校验，所以 `resolve` 对合并结果统一校验，不区分来源。

登录流程（`auth.apiKey.login`）：

1. `text` 提示输入实例地址。必须能被 `new URL` 解析、协议为 http/https，并且与 `url.origin` 完全相等（不带路径、查询串和末尾斜杠），否则报错。
2. `secret` 提示输入 API key，不能为空。
3. 用这个 key 调用 `fetchCatalog`。401/403 报 `picotera rejected the API key`，其他非 200 状态或文档校验失败如实报错。
4. `select` 提示选择路由。只列出至少有一个模型可用的选项（规则见下节）；一个都没有时报 `no usable models on this picotera instance`。

`resolve` 和 `check` 先合并三项配置，只要有一项缺失（凭据里没有，环境变量也未设置）就返回 `undefined`，视为未配置。设置为空串的环境变量算作已设置，进入下面的校验。

- `check` 只看三项是否齐全，不做校验。
- `resolve` 校验合并后的值：API key 不能为空，`PICOTERA_URL` 用登录时同一个 `parseOrigin` 校验，`PICOTERA_ROUTE` 用 `parseRoute` 校验。不合法时抛错，错误信息写明出错的配置项及其来源（存储凭据或哪个环境变量）。
- `resolve` 返回 `{ auth: { apiKey }, env: { PICOTERA_URL, PICOTERA_ROUTE }, source }`。`source` 在有存储凭据时为 `stored credential`，否则为 `PICOTERA_* environment variables`。pi 刷新模型时，用 `resolve` 的结果构造 `context.credential`（`key` 取 `auth.apiKey`，`env` 取返回的 `env`），所以 `refreshModels` 只需要读 `context.credential`，环境变量里的配置也就跟着生效。
- `resolve` 不返回 `baseUrl`，因为 pi 会用 `auth.baseUrl` 覆盖每个模型自己的 `baseUrl`。

picotera 同时接受 `Authorization: Bearer`、`X-Api-Key`、`X-Goog-Api-Key`，所以 pi 各 SDK 默认的鉴权头都能用。

### 路由选项

| 选项 id | 显示 | 可用模型 | pi `api` | `baseUrl` |
| --- | --- | --- | --- | --- |
| `unified:auto` | Unified · auto | 有生成端点的模型 | 由模型第一个生成端点的类型决定 | 对应 unified 路由的 base |
| `unified:anthropic-messages` | Unified · Anthropic Messages | 有生成端点的模型 | `anthropic-messages` | `<origin>/api/unified` |
| `unified:openai-responses` | Unified · OpenAI Responses | 有生成端点的模型 | `openai-responses` | `<origin>/api/unified/v1` |
| `unified:openai-completions` | Unified · OpenAI Chat Completions | 有生成端点的模型 | `openai-completions` | `<origin>/api/unified/v1` |
| `unified:google-generative-ai` | Unified · Gemini | 有生成端点的模型 | `google-generative-ai` | `<origin>/api/unified/v1beta` |
| `endpoint:<path>` | `<name> (<path>)` | `endpoints` 中含该路径的模型 | 端点类型对应的 api | `<origin>` + `base_path` |

- 「生成端点」指类型为 anthropicMessages、openaiResponses、openaiChatCompletions、geminiStreamGenerateContent 之一的端点，也就是 unified 流式请求的候选类型（pi 总是流式请求）。
- 端点类型与 pi api 的对应：anthropicMessages → `anthropic-messages`，openaiResponses → `openai-responses`，openaiChatCompletions → `openai-completions`，geminiStreamGenerateContent → `google-generative-ai`。
- `unified:auto`：取模型 `endpoints` 中第一个生成端点，用它的类型决定 api，请求发到同格式的 unified 路由。picotera 最先尝试的渠道因此和请求同格式，不经 llmbridge 转换；只有 failover 到其他格式的渠道，或 `sortProviders` 脚本调整了顺序时才会转换。每次刷新都会重新计算。
- 登录时可选的自定义端点：生成端点类型、`base_path` 非 `null`、至少服务一个模型。
- 刷新时，如果 `PICOTERA_ROUTE` 无法解析，或所选自定义端点已经不在文档里、不再是生成端点、`base_path` 变成 `null`，`refreshModels` 抛错并提示重新执行 `/login picotera` 或修改 `PICOTERA_ROUTE`；pi 会保留上一次的模型列表。

### 模型转换

每个入选的模型转换成一个 pi chat 模型（`provider: "picotera"`，`id` 为 picotera 模型名），api 和 baseUrl 按上节确定。

借用内置字段（`builtin.ts`）：

- 同协议匹配：按 api 选定内置 provider（`anthropic-messages` → `anthropic`，`openai-responses` → `openai`，`google-generative-ai` → `google`），用 `getBuiltinModel(provider, id)` 查询；查到且该模型的 `api` 与所选 api 相同，就借用 `name`、`reasoning`、`thinkingLevelMap`、`compat`、`promptCache`。`openai-completions` 没有对应的内置 provider，因为各家的 completions 兼容参数都绑定在自己的 URL 上。
- 同 ID 匹配：同协议没查到时，按 `getBuiltinProviders()` 的顺序找第一个 ID 相同的内置 chat 模型，只借 `name` 和 `reasoning`。

字段来源（按顺序取第一个有值的）：

| pi 字段 | 来源 |
| --- | --- |
| `name` | 内置模型 → picotera 模型名 |
| `reasoning` | 内置模型 → `false` |
| `contextWindow` | `context_tokens` → 内置模型 → `128000` |
| `maxTokens` | `max_output_tokens` → 内置模型 → `16384` |
| `input` | `input_modalities`（含 `image` 时为 `["text", "image"]`，否则 `["text"]`）→ 内置模型 → `["text"]` |
| `cost` | picotera 价格换算 → 全 0 |
| `thinkingLevelMap` / `compat` / `promptCache` | 仅同协议匹配到的内置模型 |

`128000` / `16384` 是 pi `models.json` 的默认值。价格只认 picotera 的数据：picotera 没有价格时它也不记费用，pi 显示 0 正好与之一致。

价格换算：

- 币种为 `USD` 时汇率为 1；否则取 `exchange_rates[currency]`（每美元兑多少该币种），各价格除以它。查不到汇率时 cost 全为 0。
- 第一档（`min_input_tokens = 0`）映射到 `cost.input` / `output` / `cacheRead` / `cacheWrite`。
- 之后每一档映射为 `cost.tiers[]`，`inputTokensAbove = min_input_tokens - 1`：picotera 的档位在输入 ≥ 阈值时生效，pi 的档位在输入 > 阈值时生效。
- pi 没有对应的字段，`cache_write_1h` 和 `implicit_cache_read` 不映射。

### 刷新与持久化

参照 pi 内置的 llama.cpp 扩展：

1. `context.stored` 中有本 provider 的模型时，先通过 `context.publish({ update })` 恢复，供离线启动使用。
2. `allowNetwork` 为 false、`signal` 已中止，或没有 `context.credential`（未配置）时直接返回。
3. 拉取目录、按路由转换，再 `context.publish({ persist: { models, checkedAt: Date.now() }, update })`。

`getModels()` 返回当前列表。`stream` / `streamSimple` 委托给 `@earendil-works/pi-ai/compat` 的同名函数，由它按 `model.api` 分派到内置实现。

`fetchCatalog(origin, key, signal)` 请求 `GET <origin>/api/unified/v1/models`，带 `Authorization: Bearer <key>`，并用 `catalog.ts` 的校验函数逐字段检查返回的文档：字段类型、`endpoints` 引用的路径必须出现在顶层 `endpoints` 中、端点 `type` 是字符串。任何不符都抛错，不做容错。

## 文档

- 新文件 `docs/pi-provider.md`（中文，与 `docs/` 下其他文档一致）：安装（`pi install npm:pi-picotera`）、`/login picotera`、手工编写 `auth.json` 条目（含 `!command`）、三个 `PICOTERA_*` 环境变量及其与存储凭据的合并规则、路由选项的含义、字段来源与借用规则、已知限制（所选协议与实际上游不同时会经 llmbridge 转换，借来的 `compat` 是按直连官方 API 写的）。`package.json` 的 `homepage` 指向它。
- 根目录 `CLAUDE.md`：Unified generation routes 一节补充 `GET /api/unified/v1/models` 和模型目录文档；Package Layout 增加 `integrations/pi/`；Build & Run 增加插件的测试与类型检查命令。
