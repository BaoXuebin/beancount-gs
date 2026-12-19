package ledger

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/beancount-gs/api/internal/ai"
	"github.com/beancount-gs/api/internal/db"
)

type Insight struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// aiTxnDraft AI 生成交易草稿的原始结构（单条与批量共用）。
type aiTxnDraft struct {
	ID        string      `json:"-"`
	Tags      []string    `json:"tags,omitempty"`
	Date      string      `json:"date"`
	Payee     string      `json:"payee"`
	Narration string      `json:"narration"`
	Postings  []aiPosting `json:"postings"`
}
type aiPosting struct {
	Account string `json:"account"`
	Units   struct {
		Number   string `json:"number"`
		Currency string `json:"currency"`
	} `json:"units"`
}

// buildAiTransaction 把 AI 草稿转换为内部交易；分录不足 2 条时返回 ok=false。
func buildAiTransaction(l db.Ledger, d aiTxnDraft) (Transaction, bool) {
	date := d.Date
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	txn := Transaction{ID: d.ID, Tags: d.Tags, Date: date, Payee: d.Payee, Narration: d.Narration}
	for _, p := range d.Postings {
		if strings.TrimSpace(p.Account) == "" || p.Units.Number == "" {
			return Transaction{}, false
		}
		currency := p.Units.Currency
		if currency == "" {
			currency = l.OperatingCurrency
		}
		txn.Postings = append(txn.Postings, Posting{
			Account: p.Account,
			Units:   &Amount{Number: p.Units.Number, Currency: currency},
		})
	}
	return txn, len(txn.Postings) >= 2
}

type AccountSuggestion struct {
	Account  string `json:"account"`
	Currency string `json:"currency,omitempty"`
}

func filterSuggestions(rows []AccountSuggestion, existing []string) []AccountSuggestion {
	seen := make(map[string]bool, len(existing))
	for _, name := range existing {
		seen[name] = true
	}
	filtered := make([]AccountSuggestion, 0, len(rows))
	for _, row := range rows {
		row.Account = strings.TrimSpace(row.Account)
		row.Currency = strings.TrimSpace(row.Currency)
		if row.Account == "" || seen[row.Account] {
			continue
		}
		seen[row.Account] = true
		filtered = append(filtered, row)
	}
	return filtered
}

// AiSummarize 生成月度财务总结。
func (s *Service) AiSummarize(ctx context.Context, l db.Ledger, month string) (string, error) {
	if s.AI == nil || !s.AI.Enabled() {
		return "", ai.ErrNotConfigured
	}
	total, _ := s.StatsTotal(ctx, l, month, "")
	trend, _ := s.StatsTrend(ctx, l, month, "", "month")
	prompt := fmt.Sprintf("账本数据：\n总览：%v\n月度趋势：%v\n请用中文生成一段简明财务总结（收入、支出、结余、主要变化）。", total, trend)
	var out struct {
		Summary string `json:"summary"`
	}
	if err := s.AI.ChatJSON(ctx, "你是财务分析助手，只输出 JSON {\"summary\": \"...\"}", prompt, &out); err != nil {
		return "", err
	}
	return out.Summary, nil
}

// AiInsights 规则式洞察：同日同收款方同金额的重复扣款检测（无需 LLM）。
func (s *Service) AiInsights(ctx context.Context, l db.Ledger, month string) ([]Insight, error) {
	txns, err := s.List(ctx, l, Filters{Month: month})
	if err != nil {
		return nil, err
	}
	// 按日期+收款方+金额+币种聚合；不同日期的同额消费属正常重复消费，不算重复扣款
	type dupKey struct {
		date, payee, number, currency string
	}
	counts := make(map[dupKey][]string) // key -> 去重后的交易 id
	for _, t := range txns {
		for _, p := range t.Postings {
			if p.Units == nil || !strings.HasPrefix(p.Units.Number, "-") {
				continue // 只看支出腿
			}
			k := dupKey{t.Date, t.Payee, p.Units.Number, p.Units.Currency}
			ids := counts[k]
			if len(ids) == 0 || ids[len(ids)-1] != t.ID {
				found := false
				for _, id := range ids {
					if id == t.ID {
						found = true
						break
					}
				}
				if !found {
					counts[k] = append(ids, t.ID)
				}
			}
		}
	}
	insights := make([]Insight, 0)
	for k, ids := range counts {
		if len(ids) < 2 {
			continue
		}
		insights = append(insights, Insight{
			Type: "duplicate",
			Message: fmt.Sprintf("%s 有 %d 笔「%s」金额 %s %s，疑似重复扣款",
				k.date, len(ids), k.payee, k.number, k.currency),
		})
	}
	sort.Slice(insights, func(i, j int) bool { return insights[i].Message < insights[j].Message })
	return insights, nil
}

type ChatPlan struct {
	Allocation *Allocation
	Schedule   [][]string `json:"-"`
	Edits      []taskEdit
	Task       TaskState `json:"-"`
	Accounts   []AccountSuggestion
	Drafts     []aiTxnDraft
	Notes      string
	Calls      []ToolCall
}
type ToolCall struct {
	Tool string            `json:"tool"`
	Args map[string]string `json:"args"`
}

func (p ChatPlan) Transactions(l db.Ledger) []Transaction {
	var result []Transaction
	for _, d := range p.Drafts {
		if txn, ok := buildAiTransaction(l, d); ok {
			result = append(result, txn)
		}
	}
	return result
}
