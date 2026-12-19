package ledger

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/beancount-gs/api/internal/db"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Only structured inputs come from the model. The host computes the schedule and postings.
type Allocation struct {
	Asset     string `json:"asset"`
	Cost      string `json:"cost"`
	Residual  string `json:"residual"`
	Start     string `json:"start"`
	Months    int    `json:"months"`
	Currency  string `json:"currency"`
	PostMonth string `json:"post_month,omitempty"`
	Expense   string `json:"expense,omitempty"`
	Contra    string `json:"contra,omitempty"`
}

func (a Allocation) schedule() ([][]string, error) {
	start, err := time.Parse("2006-01", a.Start)
	if err != nil || start.Year() < 1 || a.Months < 1 || a.Months > 600 || start.AddDate(0, a.Months-1, 0).Year() > 9999 {
		return nil, fmt.Errorf("请指定起始月份及 1 至 600 个月的折旧期限。")
	}
	if strings.TrimSpace(a.Asset) == "" || len([]rune(a.Asset)) > 80 || strings.ContainsAny(a.Asset, "\r\n\"") {
		return nil, fmt.Errorf("请提供简短且唯一的资产名称。")
	}
	cost, e1 := parseAmount(Amount{Number: a.Cost, Currency: a.Currency})
	residual, e2 := parseAmount(Amount{Number: a.Residual, Currency: a.Currency})
	if e1 != nil || e2 != nil || residual.IsNegative() || !cost.GreaterThan(residual) || cost.Exponent() < -2 || residual.Exponent() < -2 {
		return nil, fmt.Errorf("请核对币种、原值和残值，金额最多两位小数，残值应非负且小于原值。")
	}
	base := cost.Sub(residual)
	if base.LessThan(decimal.New(int64(a.Months), -2)) {
		return nil, fmt.Errorf("可折旧金额不足每期 0.01，请调整期限。")
	}
	monthly := base.DivRound(decimal.NewFromInt(int64(a.Months)), 2)
	// Rounding up can consume the entire balance before the final period.
	if monthly.Mul(decimal.NewFromInt(int64(a.Months - 1))).GreaterThanOrEqual(base) {
		monthly = base.Div(decimal.NewFromInt(int64(a.Months))).Truncate(2)
	}
	value := cost
	rows := make([][]string, 0, a.Months)
	for i := 1; i <= a.Months; i++ {
		amount := monthly
		if i == a.Months {
			amount = value.Sub(residual)
		}
		value = value.Sub(amount)
		rows = append(rows, []string{start.AddDate(0, i, -1).Format("2006-01-02"), amount.StringFixed(2), cost.Sub(value).StringFixed(2), value.StringFixed(2)})
	}
	return rows, nil
}

func (s *Service) allocationPlan(ctx context.Context, l db.Ledger, a Allocation, request string, old []aiTxnDraft, book accountBook, now time.Time) (ChatPlan, error) {
	if a.Currency == "" {
		a.Currency = l.OperatingCurrency
	}
	rows, err := a.schedule()
	if err != nil {
		return ChatPlan{Notes: err.Error()}, nil
	}
	plan := ChatPlan{Allocation: &a, Schedule: rows, Notes: fmt.Sprintf("%s · %d 期，每期 %s %s，末期 %s %s，预计残值 %s %s。仅预览，未入账。", a.Asset, a.Months, rows[0][1], a.Currency, rows[len(rows)-1][1], a.Currency, a.Residual, a.Currency)}
	if a.PostMonth == "" {
		return plan, nil
	}
	// A previous plan or model response alone cannot authorize an automatic posting.
	command := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(request), "/depreciation"))
	if !strings.HasPrefix(command, "计提 "+a.PostMonth) {
		plan.Notes += " 如需生成分录，请明确输入「计提 YYYY-MM」并指定费用及累计折旧账户。"
		return plan, nil
	}
	if !strings.HasPrefix(a.Expense, "Expenses:") || !strings.HasPrefix(a.Contra, "Assets:") {
		return ChatPlan{Notes: "请指定现有的折旧费用和累计折旧账户。"}, nil
	}
	for _, row := range rows {
		if row[0][:7] != a.PostMonth {
			continue
		}
		if row[0] > now.Format("2006-01-02") {
			return ChatPlan{Notes: "该折旧月份尚未结束，未生成分录。"}, nil
		}
		narration := "折旧 · " + a.Asset + " · " + a.PostMonth
		for _, d := range old {
			if d.Narration == narration {
				return ChatPlan{Notes: "该资产本期折旧已在确认区。"}, nil
			}
		}
		existing, err := s.List(ctx, l, Filters{Month: a.PostMonth})
		if err != nil {
			return ChatPlan{}, err
		}
		for _, t := range existing {
			if t.Narration == narration {
				return ChatPlan{Notes: "已找到同名资产本期折旧，未重复生成。"}, nil
			}
		}
		d := aiTxnDraft{ID: uuid.NewString(), Date: row[0], Narration: narration}
		for i, name := range []string{a.Expense, a.Contra} {
			p := aiPosting{Account: name}
			p.Units.Currency = a.Currency
			p.Units.Number = row[1]
			if i == 1 {
				p.Units.Number = "-" + row[1]
			}
			d.Postings = append(d.Postings, p)
		}
		t, ok := buildAiTransaction(l, d)
		if !ok {
			return ChatPlan{Notes: "分录不完整。"}, nil
		}
		if err := book.check(t); err != nil {
			return ChatPlan{Notes: mapPostingError(err)}, nil
		}
		plan.Schedule = nil
		plan.Drafts = append(old, d)
		plan.Task.Focus = d.ID
		plan.Notes = "已生成 " + a.PostMonth + " 折旧分录，金额 " + row[1] + " " + a.Currency + "。"
		return plan, nil
	}
	return ChatPlan{Notes: "计提月份不在当前折旧计划内。"}, nil
}
