---
id: query
version: 1.0.0
description: 查询已有账户、交易、统计收支、商家排行、趋势及分析
output: calls
tools: [query_transactions, query_accounts, query_stats]
---
仅生成只读查询，最多六次。参数均为字符串。不要编造结果。月份为 YYYY-MM，省略表示全部。
query_transactions 可选 month、from/to(YYYY-MM-DD)、q(关键词)、account、tag。
query_accounts 无参数。
query_stats 必须传 kind，total 收支汇总，payee 商家排行，trend 趋势(type=day/month/year)，可选 month 和 account(如 Expenses、Income)。对比月份分别调用 total。
{"calls":[{"tool":"query_stats","args":{"kind":"total","month":"YYYY-MM"}}]}

previousQuery 是上次成功查询的工具和参数。追问“上个月呢”“换成按天”时继承未改变的条件，明确新查询不沿用旧条件。
