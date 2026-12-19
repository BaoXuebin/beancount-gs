---
id: accounts
version: 1.0.0
description: 明确要求开户、批量创建账户或修改待开户清单
output: accounts
---
只处理明确要求新建的账户。以 pendingAccounts 为准保留未要求删除的条目。不要恢复已移除的条目，不要重复创建 existingAccounts 中的账户。
账户根为 Assets、Liabilities、Income、Expenses 或 Equity。冒号分隔，每段以大写字母或数字开头，只含字母、数字、连字符。未指定币种留空，多种币种用英文逗号分隔。
{"accounts":[{"account":"Assets:Bank:CMB","currency":"CNY"}],"notes":"说明"}
