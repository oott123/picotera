# 需求：pi.dev 提供商插件

为 pi.dev 设计一个提供商插件，使得它可以连接到 picotera 实例并读取相关模型列表和元数据。最好允许用户选择端点：自定义，或者某种 unified 。看看元数据里还缺什么，如果足够通用，我们能不能也补上。

## 补充说明

- 插件代码放在本仓库的子目录中，作为独立 npm 包 `pi-picotera` 发布。
- 插件配置（实例地址、API key、路由）除了 `/login` 外，也支持用环境变量提供，或手工写进 pi 的 `auth.json`。
- unified 提供五个选项：「自动」加四种固定格式（Anthropic Messages、OpenAI Responses、OpenAI Chat Completions、Gemini）。「自动」按模型首选渠道的协议选择 pi 的 api，尽量避免 llmbridge 转换。
- 本次不往 picotera 的模型元数据里加新字段（显示名、reasoning、工具调用、输出模态都不加，以后再议）。
- pi 专有的 `thinkingLevelMap`、`compat`、`promptCache` 不存进 picotera。插件按模型 ID 从 pi 内置目录借用这些字段，`reasoning` 和显示名也从内置目录兜底；上下文、输出上限、输入模态、价格以 picotera 为准。
