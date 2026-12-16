# 执行计划：匹配元数据面板的手动匹配名

仅修改 `dashboard/src/components/ModelMetadataMatchPanel.vue`。

## 1. 脚本部分

1. `vue` 导入补上 `onBeforeUnmount`、`watch`；`@/ui` 导入补上 `Input`。
2. 在 `selectedIndex` 声明之后新增：

   ```ts
   const query = ref(props.model.name)
   // The name candidates are matched and diffed against; follows query after
   // a pause in typing, and falls back to the model's own name when query is empty.
   const matchName = ref(props.model.name)
   let matchTimer: ReturnType<typeof setTimeout> | undefined
   watch(query, (value) => {
     clearTimeout(matchTimer)
     matchTimer = setTimeout(() => {
       matchName.value = value === '' ? props.model.name : value
     }, 300)
   })
   watch(matchName, () => {
     selectedIndex.value = 0
   })
   onBeforeUnmount(() => clearTimeout(matchTimer))
   ```

3. `candidatesQuery` 改为：

   ```ts
   const candidatesQuery = useQuery({
     queryKey: computed(() => queryKeys.modelMetadataMatches.model(matchName.value)),
     queryFn: () => matchModelMetadata(matchName.value),
   })
   ```

4. `diffModelName` 中 `tokenizeModelName(props.model.name)` 改为 `tokenizeModelName(matchName.value)`。

## 2. 模板部分

1. 在 `<SidePanel>` 内、「候选」`<section>` 之前插入：

   ```vue
   <section class="flex flex-col gap-2 mb-4">
     <span class="text-xs font-medium text-ink-muted uppercase tracking-[0.03em]">匹配名称</span>
     <Input v-model="query" mono size="sm" :placeholder="model.name" />
   </section>
   ```

## 3. 验证

1. `pnpm --dir dashboard type-check`、`pnpm --dir dashboard lint`、`pnpm --dir dashboard format` 通过。
2. 在 dashboard 打开一个模型的「匹配元数据」面板：
   - 输入框预填配置的模型名，候选与改动前一致；
   - 修改输入，停止输入约 300ms 后发出一次 `POST /api/picotera/model-metadata/matches`，body 的 `targetModel` 为输入值原文；连续输入期间不发请求；
   - 新候选的差异高亮以输入值为基准，选中项回到第一个；
   - 清空输入框：placeholder 显示配置的模型名，约 300ms 后按配置的模型名匹配，候选与初始一致；
   - 选中候选后保存：写回的是配置的模型名（`PUT /models` body 的 `name` 为 `model.name`），面板关闭、列表刷新；
   - 输入一个新名字后点「在线更新」：候选按该名字重新匹配。
