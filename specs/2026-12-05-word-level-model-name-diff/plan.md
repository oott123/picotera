# 执行计划：按整词渲染模型名差异

## 1. 改写 `diffModelName`

文件：`dashboard/src/components/ModelMetadataMatchPanel.vue`

1. 在 `diffModelName` 上方新增：

   ```ts
   // Letters, digits and each separator are separate tokens, so a diff never
   // marks half a word.
   const MODEL_NAME_TOKEN = /\p{L}+|\p{N}+|[^\p{L}\p{N}]/gu

   function tokenizeModelName(name: string): string[] {
     return name.match(MODEL_NAME_TOKEN) ?? []
   }
   ```

2. `diffModelName` 中把
   `const from = Array.from(props.model.name)` / `const to = Array.from(candidateName)`
   换成 `tokenizeModelName(props.model.name)` / `tokenizeModelName(candidateName)`。
3. 回溯里的变量 `fromChar` / `toChar` 重命名为 `fromToken` / `toToken`；DP 填表、回溯条件、`pushDiff` 调用和 `pushDiff` 本身保持原逻辑（`pushDiff` 的字符串前置拼接对多字符词元同样成立）。
4. 候选表格的模板不改。

## 2. 新增「已选」section

同一文件的 `<template>` 中，在「候选」`</section>` 与「价格对比」`<section v-if="selected" ...>` 之间插入：

```vue
<section v-if="selected" class="flex flex-col gap-2 mt-4">
  <span class="text-xs font-medium text-ink-muted uppercase tracking-[0.03em]">已选</span>
  <DataTable>
    <thead>
      <tr>
        <Th>模型</Th>
        <Th>供应商</Th>
      </tr>
    </thead>
    <tbody>
      <tr>
        <Td>
          <div class="font-mono text-xs text-ink whitespace-normal break-all leading-[1.55]">
            {{ selected.modelId }}
          </div>
        </Td>
        <Td>
          <span class="font-medium">{{ selected.providerName }}</span>
        </Td>
      </tr>
    </tbody>
  </DataTable>
</section>
```

## 3. 验证

1. 用 node 临时脚本（不提交）复制分词 + DP + 回溯逻辑，确认：
   - `claude-haiku-4-5-20251001` → `claude-haiku-4-5`：`same "claude-haiku-4-5"`、`delete "-20251001"`；
   - `qwen3-coder` → `qwen2.5-coder`：`same "qwen"`、`delete "3"`、`insert "2.5"`、`same "-coder"`；
   - 相同名字只产生一个 `same` 片段；空串对任意名字只产生一个 `insert` 片段；
   - 每个用例里 `same + delete` 拼回当前模型名、`same + insert` 拼回候选名。
2. `pnpm --dir dashboard type-check`
3. `pnpm --dir dashboard lint`
4. `pnpm --dir dashboard format`
5. 在 dashboard 打开一个模型的「匹配元数据」面板，确认「已选」表格显示当前选中候选的纯文本 `modelId` 和供应商名，点选其他候选时随之更新；候选为空时不显示该 section。
