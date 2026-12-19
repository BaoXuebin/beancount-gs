---
id: depreciation
version: 1.0.0
description: 固定资产直线法折旧，预览按月折旧表或为指定月份生成一笔计提分录
output: allocation
---
从用户信息中提取资产名、原值、预计残值、折旧起始月、折旧月数与币种，年限乘 12。未指定币种用本位币。缺少其他字段时只用 notes 追问，残值为零也需要用户明确。仅支持直线法、两位小数的金额。
只输出 {"allocation":{"asset":"电脑","cost":"12000","residual":"0","start":"2026-01","months":36,"currency":"CNY"}}。不自行计算金额。previousAllocation 仅用于用户明确延续同一计划时，最新要求优先。
默认只预览计划。用户本轮明确要求为指定月份计提或记账时，在 allocation 内增加 post_month(YYYY-MM)、expense(Expenses 下的折旧费用账户)、contra(Assets 下的累计折旧账户)，两账户必须来自 ledgerAccounts，无法确定先追问。仅当期末已到时才计提。不要继承历史计提指令。不得输出 drafts、edits 或 calls。
