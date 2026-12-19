package mcp

import (
	"context"
	"errors"
	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"strings"
	"time"
)

// Chat uses the same handlers as MCP, with the authenticated session and ledger pinned by the server.
func (s *Server) ChatQuery(ctx context.Context, user db.User, id string, call ledger.ToolCall) (any, error) {
	args := map[string]any{"ledger_id": id}
	for k, v := range call.Args {
		if v == "" {
			continue
		}
		switch k {
		case "month", "from", "to":
			layout := "2006-01-02"
			if k == "month" {
				layout = "2006-01"
			}
			if _, err := time.Parse(layout, v); err != nil {
				return nil, errors.New("日期格式不正确")
			}
		case "account", "tag", "q", "kind", "type":
			if len(v) > 256 || strings.ContainsAny(v, "\r\n") {
				return nil, errors.New("查询条件无效")
			}
		default:
			return nil, errors.New("不支持的查询参数")
		}
		args[k] = v
	}
	ctx = WithAuthUser(ctx, user, "read")
	switch call.Tool {
	case "query_transactions":
		return s.queryTransactions(ctx, args)
	case "query_accounts":
		return s.queryAccounts(ctx, args)
	case "query_stats":
		switch args["kind"] {
		case "total", "payee", "trend":
		default:
			return nil, errors.New("不支持的统计类型")
		}
		if args["kind"] == "trend" && args["type"] == nil {
			args["type"] = "month"
		}
		return s.queryStats(ctx, args)
	default:
		return nil, errors.New("对话仅支持查询流水、账户与统计")
	}
}
