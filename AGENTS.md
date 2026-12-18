# Beanly 豆记 V2

先明确一个可验证的结果。用 `rg -n 关键词 apps packages` 定位入口，只跟进相关调用和测试。小改动直接做，跨层改动先说明数据流和风险。

## 按任务找代码

- 页面从 `apps/web/src/App.tsx` 找路由。页面在 `pages/`，弹窗与复用表单在 `components/`，请求在 `api/client.ts`。
- API 从 `apps/api/cmd/server/main.go` 找注册点。以下路径相对 `apps/api/internal/`。
- 账本操作沿 `http/handlers_*.go` → `ledger/` → `repository/` 追踪。元数据在 `db/`，查询在 `beancount/`。
- 需要编辑权限和版本头的写入复用 `http/ledger_access.go` 的 requireLedgerWrite。它只解析版本号，冲突检测要看实际写入路径。
- 接口变更核对 `packages/contracts/openapi.yaml` 和实际路由。生成物勿手改。前端类型在 apps/web 执行 `pnpm api:types`。

## 验证

在根目录执行与改动相关的命令。修 bug 先复现，补回归用例。提交前检查 diff，说明验证结果和未覆盖风险。

- 单个流程 `go -C apps/api test ./internal/http -run TestTransactionFlow`
- 后端 `go -C apps/api test ./...`
- 前端 `pnpm --dir apps/web typecheck`，界面改动再运行 dev 检查受影响页面。

默认搜索排除历史、原型、运行库和生成物。按需用 `rg --no-ignore 关键词 legacy/` 等限定目录查询。不要输出本地配置、密钥或真实账本。
