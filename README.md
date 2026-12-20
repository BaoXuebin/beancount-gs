# Beanly 豆记 V2

<img src="apps/web/public/beanly.svg" width="64" alt="Beanly 豆记">

豆记是一款基于 Beancount 的协作记账工具，支持 AI 对话记账和 MCP 接入。账本以纯文本保存，用户与账本成员权限信息存储在 SQLite 中。

[品牌与界面样张](docs/brand.html) · [SVG 标志](apps/web/public/beanly.svg)

开发入口见 [AGENTS.md](AGENTS.md)，包含按任务定位代码和局部验证的命令。默认 ripgrep 搜索范围见 [.rgignore](.rgignore)。

## 仓库结构

```text
apps/
  api/        # Go 后端（gin + SQLite + bean-query 适配 + MCP）
  web/        # React + Vite + TypeScript + Tailwind + shadcn/ui
packages/
  contracts/  # OpenAPI 3.0 契约（前后端与文档的单一来源）
prototype/    # 按页面拆分的线框原型（浏览器直接打开）
docs/         # V2 重构方案
template/     # 账本初始化模板（beancount 文件结构）
lib/          # beancount 运行时（Docker 构建用）
legacy/       # v1 后端与旧前端（仅历史参考）
```

## 快速开始

**后端**（需要 Beancount 2.3.x 的 `bean-query`、`bean-check`）

```shell
cd apps/api
go run ./cmd/server
```

首次打开网页时，设置管理员账号、密码并确认密码，粘贴后端启动日志中的一次性 `setup_code`。点击「保存并登录」后，即可创建账本或导入 ZIP 备份。初始化前重启会生成新码。请限制日志访问，远程部署使用 HTTPS，设置 `public_url`。管理员在「设置 → AI 设置」选择 OpenAI、DeepSeek、Ollama 或 OpenAI 兼容服务，输入模型 ID 和 API 根地址（如 http://localhost:11434/v1）。地址由后端访问。保存后全局生效，优先于 [配置文件](apps/api/config.example.yaml)。API Key 以明文存入 SQLite，请限制数据库与备份访问。

Studio 对话使用 JSON 模式规划查询，在进程内调用当前账本的 MCP 工具 query_transactions、query_accounts 和 query_stats，无需单独创建 Key。每轮最多查询 6 组，每组展示前 50 行。模型会收到近期对话、当前草稿和用于解读的查询结果。账本编辑者可发起对话，写入仍需确认。

**升级前请备份数据库及账本目录。** 启动时自动迁移，保留旧账本路径、成员角色和已有管理员密码。没有本地管理员的旧实例，需用初始化码和原账号名启用管理员。新账本存放在 `data_root/ledgers/<id>/`。回退旧版本需恢复升级前的数据库。

- 在账本列表的「用户管理」中，管理员可创建本地用户或为旧账号首次设置密码。管理员不会自动获得其他用户的账本权限。
- 每个用户可以创建多个账本。创建者为所有者，在「账本设置 → 成员」中可以添加已启用的账号，设置只读或编辑权限，也可以移除成员。
- 登录后，只有一个账本时直接打开。有多个账本时优先打开当前浏览器中该用户上次访问的账本，找不到则显示列表。点击顶部品牌或「切换账本」返回列表。

配置文件支持的全部字段：

```yaml
port: 10000                    # 服务端口
db_path: data/beancount-gs.db  # SQLite 路径
data_root: data                # 账本文件根目录
template_dir: ../../template   # 账本模板目录
public_url: http://localhost:10000
session_cookie: bgs_session
http_proxy: ""                 # 出站代理（可选）：访问 AI 服务超时时使用，如 http://127.0.0.1:7890
ai_provider: ""                # openai | compatible | ollama | deepseek（可选）
ai_api_key: ""
ai_model: ""
ai_base_url: ""
```

DeepSeek 示例：`ai_provider: deepseek`、`ai_api_key: sk-xxx`、`ai_model: deepseek-chat`，
`ai_base_url` 可省略（默认 `https://api.deepseek.com/v1`）。

命令行参数 `-p` / `-db` / `-config` 可覆盖配置文件；`BGS_CONFIG` 环境变量可指定配置文件路径。

**前端**

```shell
cd apps/web
pnpm install
pnpm dev        # http://localhost:5173，/api 代理到后端
```

> 后端端口不是默认的 10000（例如被其他程序占用而改用了 10010）时，用环境变量指定代理目标：
> `$env:VITE_PROXY_TARGET='http://localhost:10010'`，再执行 `pnpm dev`。

**API 文档**：后端启动后 `GET /api/v2/openapi.json` 返回契约；原型中的调试页见
`prototype/pages/api-docs.html`。

**Agent 接入（MCP）**：在 Studio 顶栏「MCP 连接」创建 API Key 后，配置到 Claude Code / Cursor：

```json
{
  "mcpServers": {
    "beanly": {
      "type": "http",
      "url": "http://localhost:10000/api/v2/mcp",
      "headers": { "Authorization": "Bearer <bgsk_...>" }
    }
  }
}
```

## 查询与凭证

后端会启动一个常驻 Python 进程处理 SELECT。可将环境变量 `BEANLY_PYTHON` 设为装有 Beancount 2.3.x 的解释器路径。默认尝试用户目录下的 Beanly Windows 虚拟环境，再尝试 `python3`。进程不可用时回退至 `bean-query`。进程串行处理请求，切换账本或检测到账本文件变化后重新加载。每个进程最多缓存 64 个查询结果。PRINT 和校验仍走 CLI。

用合成的 1,000 笔交易复测重复查询、不同日期条件及四路并发，可运行以下命令。

```shell
go -C apps/api test ./internal/beancount -run '^$' -bench . -benchtime=10x -cpu=4
```

在 Studio 的 AI 对话中选择「上传账单」。识别会向已配置的 AI 服务提交账户清单以及图片或提取的文本。图片需要支持视觉输入的模型，文字版 PDF 需要服务端能运行 `pdftotext`。只处理单笔已支付凭证，扫描 PDF 可改传截图。即使开启自动记账，上传账单仍需确认。

确认后原件保存在账本的 `documents/`，月文件内使用 `document` 和交易共享的 `^receipt-…` 关联。账本成员可在交易编辑页下载原件。相同文件不能重复入账。同日、同币种、同分录绝对金额的候选交易需要人工选择，若实际为另一笔消费，请先手动记账再匹配。删除交易不会自动删除凭证。请妥善保护含原件的账本、备份及快照。

## 测试

```shell
cd apps/api && go test ./...   # 含真实 bean-query 集成测试
cd apps/web && pnpm build      # TS 严格模式 + 产物构建
```

## 相关链接

- 原型总览：[prototype/index.html](prototype/index.html)
- 重构方案：[docs/v2-refactor.md](docs/v2-refactor.md)
- API 契约：[packages/contracts/openapi.yaml](packages/contracts/openapi.yaml)
- v1 历史代码：[legacy/](legacy/)
