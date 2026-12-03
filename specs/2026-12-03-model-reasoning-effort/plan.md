# 执行计划

设计见 `design.md`，接口见 `api.md`。工作区中未提交的 `pkg/modelmeta/models.json`（schema `1.2`）是本次改动的一部分，随代码一起提交。

## 1. 数据库

1. 新建 `db/migrations/056_model_reasoning_effort.sql`，内容见 `design.md`「数据库」。
2. `db/queries/model.sql`：`GetModelByName`、`GetModels` 的列表末尾补上 `reasoning_efforts, default_reasoning_effort`；`UpsertModel` 增加 `$9`、`$10` 并在 `DO UPDATE SET` 中覆盖。
3. `db/queries/routing.sql`：`ListAvailableModels` 的 `SELECT` 补上 `m.reasoning_efforts, m.default_reasoning_effort`。
4. `sqlc generate`，确认 `db.Model`、`UpsertModelParams`、`ListAvailableModelsRow` 带上 `ReasoningEfforts []string` 与 `DefaultReasoningEffort pgtype.Text`，且三个模型查询仍返回 `db.Model`。

## 2. Contract

1. `pkg/contract/model_metadata.go`：新增 `ReasoningEfforts` 取值切片；`ModelMetadata` 新增两个字段（tag 见 `design.md`「contract」）；`Validate` 追加两项检查，文案逐字照 `design.md`。
2. `pkg/contract/model.go`：`ToModelView` / `FromModelView` 补充两个字段的转换，新增 `sliceToPtr`、`ptrToSlice`、`textToPtr`、`ptrToText`。
3. `pkg/contract/model_metadata_test.go`：`all set` 用例带上 `ReasoningEfforts: &[]string{"none", "low", "high"}` 与默认值 `"low"`；新增用例：
   - `ReasoningEfforts` 指向空切片且无默认值 → 通过；
   - 未知档位 `"ultra"` → `reasoningEfforts[1] "ultra" is not a supported reasoning effort`；
   - 乱序 `["medium", "low"]` → `reasoningEfforts[1] "low" must come after "medium"`；
   - 重复 `["low", "low"]` → `reasoningEfforts[1] "low" must come after "low"`；
   - 默认值为未知档位 → `defaultReasoningEffort "ultra" is not a supported reasoning effort`；
   - 有默认值而列表为 nil → `defaultReasoningEffort requires reasoningEfforts`；
   - 默认值不在列表（含列表为 `[]`）→ `defaultReasoningEffort "high" is not in reasoningEfforts`。
4. 新建 `pkg/contract/model_test.go`：`ToModelView` 对 `ReasoningEfforts` 为 nil / `[]string{}` / 非空三种 `db.Model` 分别得到 nil / 指向空切片 / 指向原切片；`FromModelView` 反向三种情况得到 nil / 非 nil 空切片 / 原切片；`DefaultReasoningEffort` 与 `pgtype.Text` 往返。再加一例 `json.Marshal(ModelView)`：nil 时不含 `reasoningEfforts` 键，空切片时为 `"reasoningEfforts":[]`。

## 3. `pkg/modelmeta`

1. `source.go`：`schemaVersion` 改为 `"1.2"`。
2. `match.go`：目录模型结构新增 `ReasoningEfforts *[]string`、`DefaultReasoningEffort *string`；`convertModelMetadata` 复制两者，交给已有的 `meta.Validate()`。更新函数注释，提及推理强度非法同样是错误。
3. 测试：
   - `match_test.go` 与 `source_test.go` 中所有内联目录的 `schema_version` 改为 `"1.2"`；`source_test.go` 中拒绝旧版本的用例改为断言 `"1.1"` 被拒绝（`unsupported model metadata schema_version "1.1"`），原 `"1.0"` 用例替换为它。
   - `match_test.go` 新增 `convertModelMetadata` 用例：两字段缺失 → 均为 nil；`"reasoning_efforts": null` → nil；`[]` → 指向空切片；`["low","high"]` 加默认 `"high"` → 原样；乱序列表、默认值不在列表 → 报错。
   - `source_test.go` 的 `onlineCatalog` 带上 `reasoning_efforts` 与 `default_reasoning_effort`，断言刷新后的候选带有这两项。
   - 内嵌目录通过 `parseCatalog` 的用例保留，它会校验工作区中 1.2 版 `models.json` 的全部模型。

## 4. JS 上下文

1. `pkg/jsx/types.go`：`ModelMetadata` 新增两个字段（`design.md`「脚本上下文」）。
2. `pkg/jsx/engine_test.go`：读取 `ctx.routedModel` 元数据的用例扩展为同时返回 `reasoningEfforts`、`defaultReasoningEffort`；分别断言 `ReasoningEfforts` 为 nil 时脚本得到 `null`、为 `[]string{}` 时得到 `[]`、非空时得到原数组，默认值未设置时为 `null`。

## 5. 服务端

1. `pkg/server/gateway_helpers.go`：在 `pgInt4ToPtr` 旁新增 `pgTextToPtr(v pgtype.Text) *string`。
2. `pkg/server/annotations.go`：`fetchModel` 构造 `jsx.ModelMetadata` 时补上 `ReasoningEfforts: row.ReasoningEfforts`、`DefaultReasoningEffort: pgTextToPtr(row.DefaultReasoningEffort)`。
3. `pkg/server/model_catalog.go`：`modelCatalogEntry` 新增两个字段（`design.md`「模型目录接口」）。把 `buildModelCatalog` 循环里构造条目（不含价格）的部分提取为 `newModelCatalogEntry(m db.ListAvailableModelsRow, paths []string) modelCatalogEntry`：`m.ReasoningEfforts` 非 nil 时取其地址，默认值经 `pgTextToPtr`；价格仍在循环中解码并赋值。
4. `pkg/server/model_catalog_test.go` 新增 `TestNewModelCatalogEntry`：`ReasoningEfforts` 为 nil、`[]string{}`、非空且带默认值三行，断言 `json.Marshal` 结果分别不含 `reasoning_efforts` 键、为 `"reasoning_efforts":[]`、为原数组并带 `default_reasoning_effort`。
5. `go build ./... && go test ./pkg/...`。

## 6. OpenAPI 与 TS 类型

1. `mise run openapi`，确认 `openapi.yaml` 中 `ModelView` 与 `ModelMetadataMatchCandidate` 的 `reasoningEfforts` 为数组、`items.enum` 为八个档位且 `uniqueItems: true`，`defaultReasoningEffort` 为带同一 `enum` 的字符串。
2. `pnpm --dir dashboard generate-openapi`。

## 7. 前端

1. `dashboard/src/api/index.ts`：导出 `ReasoningEffort`。
2. `dashboard/src/utils/modelMetadata.ts`：新增 `reasoningEffortOptions`、`formatReasoningEfforts`（`design.md`「数据层」）。
3. `dashboard/src/components/ModelForm.vue`：按 `design.md`「ModelForm.vue」实现推理强度三态、档位复选框、默认推理强度下拉与提交校验；`SegmentedControl`、`Select` 从 `@/ui` 引入。
4. `dashboard/src/components/ModelMetadataMatchPanel.vue`：元数据对比表追加两行，`hasCurrentMetadata` 与 `save()` 补上两个字段（`design.md`「ModelMetadataMatchPanel.vue」）。
5. `pnpm --dir dashboard lint`、`pnpm --dir dashboard type-check`、`pnpm --dir dashboard format`。

## 8. pi 插件

1. `integrations/pi/src/catalog.ts`：`CatalogModel` 新增 `reasoning_efforts?: string[]`；`parseModel` 在字段存在时以 `array` + `nonEmptyString` 解析，允许空数组。
2. `integrations/pi/src/models.ts`：新增 `toPiThinking`，按 `design.md`「映射」实现；`toPiModel` 据其结果设置 `reasoning` 与 `thinkingLevelMap`，返回 `undefined` 时保持现有借用逻辑。
3. `integrations/pi/src/catalog.test.ts`：新增用例——`reasoning_efforts` 为 `[]` 被接受；非数组、含空字符串、含非字符串各报错（`invalid model catalog: catalog.data[0].reasoning_efforts ...`）。
4. `integrations/pi/src/models.test.ts`：新增用例：
   - Anthropic Messages，`["low","medium","high","xhigh","max"]`，同协议内置模型无 `off` 键：`reasoning` 为 `true`，`thinkingLevelMap` 为 `{ minimal: null, low: "low", medium: "medium", high: "high", xhigh: "xhigh", max: "max" }`，不含 `off`；内置模型的 `thinkingLevelMap` 不再被借用。
   - 同上但内置模型 `thinkingLevelMap.off` 为 `null`：结果的 `off` 为 `null`。
   - OpenAI Responses，`["none","low","medium","high","xhigh"]`：`off` 为 `"none"`，`minimal`、`max` 为 `null`。
   - OpenAI Responses，`["minimal","low","medium","high"]`：`off` 为 `null`。
   - Gemini，`["low","medium","high","max"]`：`max` 为 `null`。
   - Gemini，`["instant","low"]`：`minimal` 为 `null`，`low` 为 `"low"`。
   - `[]`、字段缺失、`["none"]`：都保持借用行为（`reasoning` 与 `thinkingLevelMap` 来自内置模型；无内置模型时 `reasoning` 为 `false`）。
   - OpenAI Responses，`["instant","low","medium","high"]`：`reasoning` 为 `true`，`minimal` 为 `"instant"`，`low`、`medium`、`high` 为同名字符串。
   - `["instant","minimal","low"]`：`minimal` 为 `"minimal"`。
5. `integrations/pi/CHANGELOG.md`：顶部新增 `## [Unreleased]` 一条（`design.md`「发布」）。
6. `pnpm --dir integrations/pi test`、`pnpm --dir integrations/pi type-check`。

## 9. 文档

1. 根目录 `CLAUDE.md`：按 `design.md`「文档」更新 `pkg/modelmeta/` 条目、Database Schema 中 `model` 的元数据列说明、Model catalog 段。
2. `docs/scripting.md`：`routedModel` 一行补充两个字段。
3. `docs/pi-provider.md`：「模型字段」一节补充 `reasoning` / `thinkingLevelMap` 的来源与映射规则，并说明默认推理强度不使用；「模型目录接口」的 JSON 示例加上 `reasoning_efforts`、`default_reasoning_effort`，字段说明列表补充这两项。

## 10. 收尾检查

1. `go test ./pkg/...`、`pnpm --dir dashboard build`、`pnpm --dir integrations/pi test`。
2. `nix build .#picotera-core`：`models.json` 是内嵌文件，不参与 `vendorHash`，构建直接通过。
