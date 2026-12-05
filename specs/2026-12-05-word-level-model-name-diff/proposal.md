# 匹配元数据：按整词渲染模型名差异

匹配元数据的时候，改进编辑距离算法，使其能按整个单词编辑，比如 claude-haiku-4-5-20251001 -> claude-haiku-4-5 的时候，不要渲染成 claude-haiku-4-<del>5-202</del>5<del>1001</del> 这样了，看不清楚。容许编辑距离被算得更大。

## 补充说明

- 只改前端 `ModelMetadataMatchPanel` 的差异高亮渲染；后端 `pkg/modelmeta/match.go` 的字符级 Levenshtein 打分和候选排序保持不变。
- 顺便在「候选」和「价格对比」中间加一个被选中的模型名字，这样用户能更好地阅读。用表格的形式显示，列为模型、供应商。
