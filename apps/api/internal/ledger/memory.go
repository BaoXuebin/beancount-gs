package ledger

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/beancount-gs/api/internal/db"
)

type LearnedRule struct {
	db.MemoryRule
	Currency string `json:"currency"`
	Kind     string `json:"kind"`
	Count    int    `json:"count"`
}
type Memory struct {
	db.Preferences
	Learned  []LearnedRule `json:"learned"`
	Accounts []string      `json:"accounts"`
}

func paymentAccount(name string) bool {
	return strings.HasPrefix(name, "Assets:") || strings.HasPrefix(name, "Liabilities:")
}

func expenseExample(t Transaction) *db.Example {
	if len(t.Postings) != 2 {
		return nil
	}
	var sample db.Example
	for _, p := range t.Postings {
		if p.Price != nil || p.Cost != nil || p.Units == nil {
			return nil
		}
		n, err := parseAmount(*p.Units)
		if err != nil || sample.Currency != "" && sample.Currency != p.Units.Currency {
			return nil
		}
		sample.Currency = p.Units.Currency
		switch {
		case n.IsNegative() && paymentAccount(p.Account):
			sample.Payment = p.Account
		case n.IsPositive() && strings.HasPrefix(p.Account, "Expenses:"):
			sample.Category = p.Account
		default:
			return nil
		}
	}
	if sample.Payment == "" || sample.Category == "" {
		return nil
	}
	merchant := strings.Join(strings.Fields(t.Payee), " ")
	if len([]rune(merchant)) <= 48 {
		sample.Merchant = merchant
	}
	for _, word := range []string{"早餐", "午餐", "晚餐", "咖啡", "买菜", "外卖", "打车", "地铁", "公交", "加油", "停车", "房租", "水费", "电费", "话费", "电影", "快递", "健身", "看病", "买药"} {
		if strings.Contains(t.Narration, word) {
			sample.Habit = word
			break
		}
	}
	return &sample
}

// Learning is best effort. A memory failure must not make a posted transaction retryable.
func (s *Service) learn(ctx context.Context, l db.Ledger, actor Actor, oldID string, t Transaction) {
	if s.Store == nil || actor.UserID == "" {
		return
	}
	sample := expenseExample(t)
	if oldID == "" && (sample == nil || t.ID == "") {
		return
	}
	if err := s.Store.UpdateExample(ctx, l.ID, actor.UserID, oldID, t.ID, sample); err != nil {
		slog.Warn("could not update bookkeeping memory", "err", err)
	}
}

func (s *Service) SaveMemory(ctx context.Context, l db.Ledger, user string, p db.Preferences, clear bool) error {
	book, err := readBook(l.DataPath)
	if err != nil {
		return err
	}
	today := time.Now().Format("2006-01-02")
	valid := func(name string) bool {
		return name == "" || paymentAccount(name) && book.available(name, today, "") == nil
	}
	p.Payment = strings.TrimSpace(p.Payment)
	if !valid(p.Payment) {
		return errors.New("请选择有效的资产或负债账户")
	}
	if len(p.Rules) > 50 {
		return errors.New("最多保存 50 条手动规则")
	}
	if p.Rules == nil {
		p.Rules = []db.MemoryRule{}
	}
	seen := map[string]bool{}
	for i := range p.Rules {
		r := &p.Rules[i]
		r.Keyword = strings.Join(strings.Fields(r.Keyword), " ")
		r.Category = strings.TrimSpace(r.Category)
		r.Payment = strings.TrimSpace(r.Payment)
		key := strings.ToLower(r.Keyword)
		if key == "" || len([]rune(key)) > 48 || seen[key] {
			return errors.New("请填写不重复的商户或关键词，最长 48 个字符")
		}
		seen[key] = true
		if !valid(r.Payment) || r.Category != "" && (!strings.HasPrefix(r.Category, "Expenses:") || book.available(r.Category, today, "") != nil) || r.Payment == "" && r.Category == "" {
			return errors.New("每条规则需至少选择一个有效的付款账户或支出科目")
		}
	}
	return s.Store.SavePreferences(ctx, l.ID, user, p, clear)
}

func (s *Service) Memory(ctx context.Context, l db.Ledger, user string) (Memory, error) {
	book, err := readBook(l.DataPath)
	if err != nil {
		return Memory{}, err
	}
	today := time.Now().Format("2006-01-02")
	m, err := s.memory(ctx, l.ID, user, book, today)
	if err != nil {
		return m, err
	}
	m.Accounts = []string{}
	for name := range book {
		if (paymentAccount(name) || strings.HasPrefix(name, "Expenses:")) && book.available(name, today, "") == nil {
			m.Accounts = append(m.Accounts, name)
		}
	}
	sort.Strings(m.Accounts)
	return m, nil
}

func (s *Service) memory(ctx context.Context, ledger, user string, book accountBook, date string) (Memory, error) {
	p, examples, err := s.Store.Preferences(ctx, ledger, user)
	m := Memory{Preferences: p, Learned: []LearnedRule{}}
	if err != nil {
		return m, err
	}
	type key struct{ kind, word, currency string }
	type votes struct {
		payment, category map[string]int
		total             int
	}
	groups := map[key]*votes{}
	for _, e := range examples {
		if book.available(e.Payment, date, e.Currency) != nil || book.available(e.Category, date, e.Currency) != nil {
			continue
		}
		for _, k := range []key{{"payment", "", e.Currency}, {"merchant", e.Merchant, e.Currency}, {"habit", e.Habit, e.Currency}} {
			if k.word == "" && k.kind != "payment" {
				continue
			}
			k.word = strings.ToLower(k.word)
			if groups[k] == nil {
				groups[k] = &votes{payment: map[string]int{}, category: map[string]int{}}
			}
			g := groups[k]
			g.total++
			g.payment[e.Payment]++
			g.category[e.Category]++
		}
	}
	for k, g := range groups {
		if g.total < 2 {
			continue
		}
		dominant := func(v map[string]int) string {
			for name, count := range v {
				if count*3 >= g.total*2 {
					return name
				}
			}
			return ""
		}
		r := LearnedRule{Kind: k.kind, Currency: k.currency, Count: g.total}
		r.Keyword = k.word
		r.Payment = dominant(g.payment)
		if k.kind != "payment" {
			r.Category = dominant(g.category)
		}
		if r.Payment != "" || r.Category != "" {
			m.Learned = append(m.Learned, r)
		}
	}
	sort.Slice(m.Learned, func(i, j int) bool {
		a, b := m.Learned[i], m.Learned[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Currency != b.Currency {
			return a.Currency < b.Currency
		}
		return a.Keyword < b.Keyword
	})
	return m, nil
}

// Only send matching preferences to the bookkeeping model. Never send examples.
func (m Memory) hints(book accountBook, date, text string) map[string]any {
	text = strings.ToLower(text)
	hints := map[string]any{}
	if m.Payment != "" && book.available(m.Payment, date, "") == nil {
		hints["defaultPayment"] = m.Payment
	}
	var rules []db.MemoryRule
	for _, r := range m.Rules {
		if !strings.Contains(text, strings.ToLower(r.Keyword)) {
			continue
		}
		if r.Payment != "" && book.available(r.Payment, date, "") != nil {
			r.Payment = ""
		}
		if r.Category != "" && book.available(r.Category, date, "") != nil {
			r.Category = ""
		}
		if r.Payment != "" || r.Category != "" {
			rules = append(rules, r)
		}
	}
	if len(rules) > 0 {
		hints["rules"] = rules
	}
	var learned []LearnedRule
	if m.Learning {
		for _, r := range m.Learned {
			if r.Keyword == "" || strings.Contains(text, r.Keyword) {
				learned = append(learned, r)
			}
			if len(learned) == 12 {
				break
			}
		}
	}
	if len(learned) > 0 {
		hints["learned"] = learned
	}
	return hints
}
