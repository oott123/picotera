# 执行计划

设计见 `design.md`，接口见 `api.md`。

## 1. 数据库

1. 新建 `db/migrations/055_model_metadata.sql`，内容见 `design.md`「数据库」。
2. `db/queries/model.sql`：`GetModelByName`、`GetModels` 的列表补上 `context_tokens, max_input_tokens, max_output_tokens, input_modalities`；`UpsertModel` 增加这四个参数（`$5`–`$8`）并在 `DO UPDATE SET` 中覆盖。
3. `db/queries/routing.sql`：`ListAvailableModelNames` 改名 `ListAvailableModels`，`SELECT m.name, m.context_tokens, m.max_input_tokens, m.max_output_tokens, m.input_modalities`，去掉 `DISTINCT`。
4. `sqlc generate`，确认 `db.Model` 带上四个字段（`pgtype.Int4` ×3、`[]string`）且 `GetModelByName` / `GetModels` / `UpsertModel` 仍返回 `db.Model`。

## 2. Contract

1. 删除 `pkg/contract/pricing_match.go`，新建 `pkg/contract/model_metadata.go`：
   - `InputModalities` 常量切片、`ModelMetadata` 及 `Validate`（`design.md`「contract」）。
   - `MatchModelMetadataRequest`（原 `MatchPricingRequest`）、`ModelMetadataMatchCandidate`、`MatchModelMetadataResponse`、`RefreshModelMetadataResponse`、`OperationMatchModelMetadata`（`POST /model-metadata/matches`）、`OperationRefreshModelMetadata`（`POST /model-metadata/refresh`），文案见 `api.md`。
2. `pkg/contract/model.go`：`ModelView` 以内嵌 `ModelMetadata` 替换 `Pricing` 字段；`ToModelView` / `FromModelView` 补充四个字段的转换（`pgtype.Int4{Int32, Valid}` ↔ `*int32`，`[]string` 直接赋值）。
3. 新建 `pkg/contract/model_metadata_test.go`：`Validate` 覆盖全 nil 通过、token 为 0 / 负数、模态空切片、未知模态、重复模态、非法 pricing 透传各一例。

## 3. `pkg/modelmeta`

1. `git mv pkg/pricing pkg/modelmeta`，`git mv pkg/modelmeta/pricing.json pkg/modelmeta/models.json`（带工作区中已更新的 1.1 内容）。包名改为 `modelmeta`，`//go:embed` 与读取的文件名改为 `models.json`，`DefaultURLs` 改为新路径，`schemaVersion` 改为 `"1.1"`，错误文案中的 `pricing catalog` 改为 `model metadata catalog`。
2. `match.go`：
   - 目录模型结构新增 `Limits`、`InputModalities`，新增 `limits` 类型。
   - `catalog` 新增已转换的条目切片（provider id / name、模型 id / name / aliases、`contract.ModelMetadata`）。
   - 新增 `convertModelMetadata(m model) (contract.ModelMetadata, error)`，规则见 `design.md`「解析与校验」。
   - `match` 遍历已转换的条目，不再跳过价格无法转换的模型，返回 `[]contract.ModelMetadataMatchCandidate`；打分与排序不变。
3. `source.go`：`parseCatalog` 在现有检查后为每个模型调用 `convertModelMetadata`，失败时返回 `provider %q model %q: %w`；`Match` 返回类型随之更新。
4. 测试：
   - `match_test.go`：类型名更新；价格断言改为对 `*Pricing` 解引用；新增 `convertModelMetadata` 用例——limits 全缺失、三项都有、某项为 0、某项超过 `math.MaxInt32`、`input_modalities` 为 `null` / `[]` / 含未知值；新增「价格无法转换的模型仍是候选且 `Pricing` 为 nil」。
   - `source_test.go`：`onlineCatalog` 的 `schema_version` 改为 `"1.1"` 并带上 `limits` 与 `input_modalities`，断言刷新后的候选带有这些元数据；新增「`schema_version` 为 `"1.0"` 的目录被拒绝」与「目录中一个模型的模态非法时整份目录被拒绝、当前目录保持不变」。
   - 内嵌目录通过 `parseCatalog` 的用例保留。

## 4. 配置

1. `pkg/configx/configx.go`：`PricingURL` → `ModelMetadataURL`（`mapstructure:"model_metadata_url"`），`validatePricingURL` → `validateModelMetadataURL`，错误文案见 `design.md`「配置」。

## 5. JS 上下文

1. `pkg/jsx/types.go`：新增 `ModelMetadata`，`ModelSummary` 内嵌它（`design.md`「脚本上下文」）。
2. `pkg/jsx/engine_test.go`：现有 `ModelSummary` 构造保持可编译；新增一例：`RoutedModel` 带 `ContextTokens` 与 `InputModalities` 时脚本读到对应值，未设置的字段读到 `null`。

## 6. 服务端

1. `pkg/server/server.go`：
   - import 改为 `picotera/pkg/modelmeta`；字段 `pricing` → `modelMeta`；`NewServer` 用 `config.ModelMetadataURL` 选择地址，失败文案 `failed to load model metadata catalog: %w`；启动时 `go server.refreshModelMetadataAtStartup(ctx)`。
   - `register()` 中注册 `OperationMatchModelMetadata`、`OperationRefreshModelMetadata`（admin），删除两个 pricing 操作；更新 admin 注释里的 pricing matching 字样。
2. 删除 `handle_pricing_match.go`、`handle_pricing_refresh.go`，新建 `handle_model_metadata.go`（`design.md`「服务端」）。
3. `handle_models.go`：`handlePutModel` 改为 `input.Body.ModelMetadata.Validate()`。
4. `annotations.go`：`fetchModelAnnotations` → `fetchModel`，返回注解与 `jsx.ModelMetadata`。
5. `gateway_flow.go`：`gatewayModelState` 新增 `Metadata`；新增 `summary()`；`resolveAndRewriteModel` 两处赋值改用 `fetchModel`；两处 `jsx.ModelSummary{...}` 构造改为 `f.model.summary()`。
6. `handle_model_list.go`：改用 `ListAvailableModels`，`modelEntry` 增加四个字段（`design.md`「modelList 端点」），由 `pgtype.Int4` 转成 `*int32`。
7. 修复其余编译错误：引用 `contract.PricingMatchCandidate`、`ListAvailableModelNames` 的位置改用新名字；以字面量 `ModelView{Pricing: ...}` 构造的位置改为 `ModelView{ModelMetadata: contract.ModelMetadata{Pricing: ...}}`（`view.Pricing` 这类字段读取经内嵌提升，无需改动）。

## 7. OpenAPI 与 TS 类型

1. `mise run openapi`，确认 `openapi.yaml` 中 `ModelView` / `ModelMetadataMatchCandidate` 的四个字段带有 `minimum`、`enum`、`minItems`、`uniqueItems`，且 `/pricing/*` 已消失。
2. `pnpm --dir dashboard generate-openapi`。

## 8. 前端

1. `api/index.ts`、`api/client.ts`、`api/queryKeys.ts`：按 `design.md`「数据层」改名并新增 `InputModality`。
2. 新建 `utils/modelMetadata.ts`：`inputModalityOptions`、`formatInputModality`、`formatTokenCount`。
3. `git mv components/ModelPricingMatchPanel.vue components/ModelMetadataMatchPanel.vue`，按 `design.md`「ModelMetadataMatchPanel.vue」修改。
4. `ModelForm.vue`：新增三个 token 输入与模态复选框，提交时按规则校验和组装请求体。
5. `ModelsView.vue`：新增「上下文」「输入模态」两列；引用改为 `ModelMetadataMatchPanel`，文案与面板 key 更新。
6. 全局搜索 `pricingMatches`、`matchPricing`、`refreshPricing`、`PricingMatchCandidate`、`ModelPricingMatchPanel`、「匹配价格」，确认没有残留。

## 9. 文档

1. 按 `design.md`「文档」更新根目录 `CLAUDE.md` 与 `docs/scripting.md`。不改 `README.md`。

## 10. 验证

1. `go build ./...`、`go test ./pkg/modelmeta/ ./pkg/contract/ ./pkg/jsx/ ./pkg/server/`。
2. `pnpm --dir dashboard type-check`、`pnpm --dir dashboard lint`、`pnpm --dir dashboard format`。
3. `docker compose up -d` 后 `mise run server`：迁移 055 执行成功，启动日志出现在线目录拉取结果（新路径尚未合入 master 时为 404 失败并继续使用内嵌目录）。
4. 在模型列表对一个模型打开「匹配元数据」，选择候选后保存：列表中出现上下文与模态，编辑表单回显四项元数据；对一个没有价格的候选保存，确认价格被清除。
5. 在编辑表单中输入 `0`、`1.5`、`abc` 均被拒绝；取消所有模态后保存，`GET /api/picotera/models/{name}` 中不再有 `inputModalities`。
6. 请求一个 modelList 端点，已配置元数据的模型带有对应字段，未配置的模型只有 `id` / `object`。
7. 写一个 `beforeMetaRequest` 脚本把 `ctx.routedModel` 记录到 `console`，发起请求后在请求详情的脚本日志中看到四个元数据字段。
