package httpapi

import (
	"github.com/beancount-gs/api/internal/agent"
	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/gin-gonic/gin"
	"strings"
)

type queryPanel struct {
	ledger.ToolCall
	Rows  [][]string `json:"rows"`
	Total int        `json:"total"`
}

func panel(call ledger.ToolCall, data any) queryPanel {
	p := queryPanel{ToolCall: call, Rows: [][]string{}}
	add := func(row ...string) {
		p.Total++
		if len(p.Rows) < 50 {
			p.Rows = append(p.Rows, row)
		}
	}
	switch v := data.(type) {
	case map[string]any:
		txns, _ := v["items"].([]ledger.Transaction)
		for _, t := range txns {
			parts := []string{}
			for _, a := range t.Postings {
				line := a.Account
				if a.Units != nil {
					line += " " + a.Units.Number + " " + a.Units.Currency
				}
				parts = append(parts, line)
			}
			add(t.Date, strings.TrimSpace(t.Payee+" "+t.Narration), strings.Join(parts, "\n"))
		}
	case []ledger.Account:
		for _, a := range v {
			add(a.Name, a.Status, a.MarketNumber)
		}
	case map[string]string:
		for _, k := range []string{"Income", "Expenses", "Assets", "Liabilities", "Equity"} {
			if n, ok := v[k]; ok {
				add(k, n)
			}
		}
	case []ledger.PayeeStat:
		for _, r := range v {
			add(r.Payee, r.Amount)
		}
	case []ledger.TrendPoint:
		for _, r := range v {
			add(r.Date, r.Amount)
		}
	}
	return p
}
func (h *AIHandlers) answerQuery(c *gin.Context, l db.Ledger, messages []ledger.ChatMessage, calls []ledger.ToolCall, task ledger.TaskState) {
	if len(calls) > 6 {
		BadRequest(c, "一次最多查询六组结果，请缩小范围")
		return
	}
	ctx := c.Request.Context()
	panels := []queryPanel{}
	for _, call := range calls {
		data, err := h.MCP.ChatQuery(ctx, *CurrentUser(c), l.ID, call)
		if err != nil {
			BadRequest(c, "查询失败，请检查时间范围与筛选条件")
			return
		}
		panels = append(panels, panel(call, data))
	}
	notes := agent.SummarizeQuery(ctx, h.Service.AI, messages[len(messages)-1].Content, l.OperatingCurrency, panels)
	c.JSON(200, gin.H{"task": task, "panels": panels, "notes": notes})
}
