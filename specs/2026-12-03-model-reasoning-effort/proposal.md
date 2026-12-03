# 模型推理强度（reasoning effort）

给 model meta 增加 reasoning effort 功能，可以设置默认推理强度和可用推理强度。档位列表是 none, instant, minimal, low, medium, high, xhigh, max 。顺便给 pi 插件也看下能不能增加这个功能。

## 补充说明

- 数据来源：工作区中的 `pkg/modelmeta/models.json` 已升到 schema `1.2`，每个模型带有 `reasoning_efforts`（数组或 `null`）和 `default_reasoning_effort`（字符串或 `null`）。
- 可用推理强度区分三种状态：未知、不支持（空列表）、支持（非空列表），与目录一致。
- 默认推理强度只是元数据：存储、编辑、匹配面板写入、暴露给脚本（`ctx.routedModel`）和模型目录接口；网关不改写请求。
- 模型列表表格不显示推理强度，只在编辑表单和匹配面板中显示。
- pi 插件中，`instant` 映射到 pi 的 `minimal` 档位。
- 模型编辑表单中，推理强度的「未知」「不支持」与八个档位同为复选框：勾选「未知」或「不支持」会清除其余所有框，勾选任一档位会清除「未知」「不支持」；所有框都未勾选时自动勾上「未知」。
