# 执行计划：pi.dev 提供商插件

设计见 `design.md`，接口见 `api.md`。

## 1. 查询

1. `db/queries/routing.sql`：
   - `ListAvailableModels` 的 SELECT 列表加上 `m.pricing`。
   - 新增 `ListAvailableModelRoutes :many`：`FROM provider p JOIN provider_endpoint pe ON pe.provider_id = p.id CROSS JOIN LATERAL jsonb_array_elements(p.provider_models) AS elem JOIN model m ON m.name = elem ->> 'model'`，WHERE 条件照搬 `ListAvailableModels` 的 `EXISTS` 子查询并加上 `m.disabled = FALSE`；返回 `m.name AS model_name`、`p.id AS provider_id`、`pe.endpoint_path`、`COALESCE((elem ->> 'priority')::int, 0)::int AS entry_priority`、`p.priority AS provider_priority`。
2. 运行 `sqlc generate`。

## 2. 模型目录

1. 新文件 `pkg/server/model_catalog.go`：
   - 响应结构体（文档、模型条目、价格与档位、端点描述），JSON 字段按 `api.md`；`base_path` 用 `*string`，不加 `omitempty`。
   - `endpointBasePath(e db.Endpoint) *string`，按 `design.md` 的表格计算；gemini 的路径用一个正则匹配 `^(.*)/models/\{([A-Za-z_][A-Za-z0-9_]*)\}:(generateContent|streamGenerateContent)$`，冒号后的方法名必须与端点类型一致，`model_path` 必须是同名占位符。
   - `orderModelEndpoints(routes []db.ListAvailableModelRoutesRow, endpoints map[string]db.Endpoint) map[string][]string`：按 `(模型, 路径)` 取最优 provider，再按「得分 / provider id（`compareCandidateOrder`）→ 端点类型次序 → 路径」排序；跳过 `endpoints` 中没有的路径。
   - `buildModelCatalog(ctx, q db.Querier)`：执行四个查询并组装文档（顶层 `endpoints` 去重并按路径排序，`exchange_rates` 只包含用到的币种）；`pricing` 解码失败时返回错误。
   - `(*Server).serveModelCatalog(w, r, auth clientAuth)`：鉴权失败走 `handleGatewayErr`；组装失败时用 `writeGatewayError` 返回 500 `failed to query models` / `errorx.InternalError`；成功时以 `application/json` 返回 200。
2. `pkg/server/handle_model_list.go`：保留方法检查和 `r.Body.Close()`，之后调用 `h.serveModelCatalog(w, r, auth)`，删除内联的 `modelEntry` 及组装代码。
3. `pkg/server/unified_routes.go`：新增常量 `unifiedModelsPath = "/api/unified/v1/models"`。
4. `pkg/server/server.go` `registerEndpoints`：在 unified 路由组里注册 `r.Get(unifiedModelsPath, s.handleUnifiedModels)` 和 `r.Options(unifiedModelsPath, s.handleUnifiedModels)`。`handleUnifiedModels` 写在 `model_catalog.go`：调用 `s.authenticateGatewayClient(r.Context(), r)` 后交给 `serveModelCatalog`。
5. 新文件 `pkg/server/model_catalog_test.go`：
   - `endpointBasePath`：三种 SDK 后缀的命中与未命中；`model_path` 不是 `model`；去掉后缀后仍含占位符；`/v1/messages` 恰好是整条路径（得到 `""`）；gemini 两种类型各自的命中，方法名与类型不符，占位符名与 `model_path` 不符；前缀端点；非生成类型。
   - `orderModelEndpoints`：同一路径多个 provider 时取最优；得分排序与 provider id 平局；同一 provider 多协议时的类型次序；未知路径被跳过。
6. `go build ./... && go test ./pkg/server/...`。

## 3. 插件

1. 建立 `integrations/pi/`：
   - `package.json`：`name` 为 `pi-picotera`，`version` 为 `0.1.0`，`"type": "module"`，`keywords: ["pi-package"]`，`pi.extensions: ["./src/index.ts"]`，`files: ["src", "!src/**/*.test.ts", "CHANGELOG.md"]`，`homepage` 指向仓库中的 `docs/pi-provider.md`，`peerDependencies` 为 `@earendil-works/pi-ai` 和 `@earendil-works/pi-coding-agent`（均为 `"*"`），`devDependencies` 为这两个包加上 `typescript`、`@types/node`，`scripts` 为 `test`（`node --test src/*.test.ts`）和 `type-check`（`tsc --noEmit`）。
   - `pnpm-workspace.yaml`：`packages: []`。
   - `tsconfig.json`：`strict`、`noEmit`、`module`/`moduleResolution` 为 `nodenext`、`allowImportingTsExtensions`、`verbatimModuleSyntax`、`erasableSyntaxOnly`（保证 Node 能直接剥离类型）。
   - `CHANGELOG.md`：`## [0.1.0]` 一条。
   - 在该目录下运行 `pnpm install`，生成独立的 `pnpm-lock.yaml`。
2. `src/catalog.ts`：模型目录的 TS 类型；`parseCatalog(value: unknown): Catalog` 严格校验（`design.md`「刷新与持久化」最后一段），出错时抛出带字段路径的 `Error`；`fetchCatalog(origin, key, signal)`：401/403 抛 `picotera rejected the API key`，其他非 200 抛 `picotera returned HTTP <status>`。
3. `src/route.ts`：
   - `type Route = { kind: "unified"; api: UnifiedApi | "auto" } | { kind: "endpoint"; path: string }`；`parseRoute(id)` 只接受 `design.md` 列出的选项 id，`formatRoute(route)` 生成 id。
   - 端点类型 → pi api 的映射，以及 unified 各 api 的 base 路径。
   - `listRouteOptions(catalog)`：返回登录 `select` 用的 `{ id, label, description }`，按「生成端点」「自定义端点」规则过滤（unified 五项在前，自定义端点按路径排序）。
   - `resolveModelTarget(route, model, catalog, origin)`：返回 `{ api, baseUrl }`，模型不属于该路由时返回 `undefined`；自定义端点失效时抛错，提示重新 `/login picotera`。
4. `src/models.ts`：`toPiModels(catalog, origin, route, lookup: BuiltinLookup): Model<Api>[]`。按 `design.md`「模型转换」处理字段来源、价格换算和档位映射。`BuiltinLookup` 是 `{ sameApi(api, id), sameId(id) }` 形式的接口，只用 `import type` 引入 pi 的类型。
5. `src/builtin.ts`：用 `getBuiltinModel`、`getBuiltinProviders`、`getBuiltinModels`（`@earendil-works/pi-ai/providers/all`）实现 `BuiltinLookup`。
6. `src/provider.ts`：`createPicoteraProvider(): Provider`，按 `design.md`「凭据与登录」「刷新与持久化」实现 `auth.apiKey.login` / `check` / `resolve`、`getModels`、`refreshModels`、`stream`、`streamSimple`（后两者委托给 `@earendil-works/pi-ai/compat`）。登录与 `resolve` 共用的地址校验写成导出的纯函数 `parseOrigin(input)`；三项配置的合并与校验写成导出的纯函数 `mergeConfig(credential, env)`（`env` 是按变量名取值的函数，返回 `undefined` 表示未设置），返回 `undefined`（未配置）或合法配置，非法时抛错。`check` 与 `resolve` 都基于它实现。
7. `src/index.ts`：`export default function (pi: ExtensionAPI) { pi.registerProvider(createPicoteraProvider()); }`。
8. 测试：
   - `catalog.test.ts`：合法文档；缺字段、类型错误、`endpoints` 引用了不存在的路径时报错。
   - `route.test.ts`：选项 id 的往返与非法 id；`listRouteOptions` 过滤掉非生成端点、`base_path` 为 `null` 的端点、没有模型的端点；`unified:auto` 取第一个生成端点；自定义端点失效时报错。
   - `models.test.ts`：同协议借用与同 ID 借用的字段范围；`openai-completions` 不做同协议借用；字段来源的优先顺序；USD、有汇率、无汇率三种价格；多档位的 `inputTokensAbove`；`input` 的映射。
   - `provider.test.ts`：`parseOrigin` 接受 origin，拒绝带路径、末尾斜杠、查询串、非 http(s) 的输入。
   - `provider.test.ts`：`mergeConfig` 只有凭据、只有环境变量、两者混合（凭据优先）时的合并结果；缺任一项返回 `undefined`；环境变量为空串或非法时抛错，错误信息带变量名；存储凭据中的非法值（手写的 `auth.json`）同样抛错，错误信息注明来自存储凭据。
9. `pnpm --dir integrations/pi test && pnpm --dir integrations/pi type-check`。

## 4. 联调

1. 用 `mise run server` 启动 picotera，配置至少一个 anthropicMessages、一个 openaiResponses 和一个 geminiStreamGenerateContent 渠道，用 `curl` 核对 `/api/unified/v1/models` 和 modelList 端点的输出与 `api.md` 一致。
2. `pi -e ./integrations/pi`，先只用三个 `PICOTERA_*` 环境变量启动并确认模型列表可以加载；再执行 `/login picotera`，依次选择 `unified:auto`、四种固定 unified 和一个自定义端点，每种各发一轮带工具调用的对话，并在 picotera 的请求列表里确认：`endpoint_path` 符合预期，`unified:auto` 下首次尝试没有经过转换，Gemini 路由的 URL 拼接正确（`/api/unified/v1beta/models/<id>:streamGenerateContent`）。

## 5. 文档

1. 新文件 `docs/pi-provider.md`，内容按 `design.md`「文档」一节。
2. 根目录 `CLAUDE.md`：
   - Unified generation routes：在路由列表后补充一段，说明 `GET /api/unified/v1/models` 与 modelList 端点共用 `serveModelCatalog` 返回的模型目录文档（每个模型的端点按候选顺序排列、`base_path` 规则、`exchange_rates`），它不是生成路由，不进 `unifiedRoutes`，也不记录 request 行。
   - Package Layout：增加 `integrations/pi/` 一条（独立 pnpm 项目、npm 包名、`docs/pi-provider.md`）。
   - Build & Run Commands：增加 `pnpm --dir integrations/pi test` 和 `pnpm --dir integrations/pi type-check`。
