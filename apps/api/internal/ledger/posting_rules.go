package ledger

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/beancount-gs/api/internal/repository"
)

var ErrPosting = errors.New("分录无效")
var commodity = regexp.MustCompile(`^[A-Z]([A-Z0-9._'-]*[A-Z0-9])?$`)
var component = regexp.MustCompile(`^[\p{Lu}\p{Nd}][\p{L}\p{Nd}-]*$`)
var legacyLabel = regexp.MustCompile(`^\p{Han}[\p{L}\p{Nd}-]*$`)

func validCurrencies(list string) bool {
	if list == "" {
		return true
	}
	for _, c := range strings.Split(list, ",") {
		if !commodity.MatchString(strings.TrimSpace(c)) {
			return false
		}
	}
	return true
}

type accountBook map[string][]repository.AccountDirective

func readBook(path string) (accountBook, error) {
	rows, err := repository.ReadAccountFiles(path)
	if err != nil {
		return nil, err
	}
	book := make(accountBook)
	for _, r := range rows {
		book[r.Account] = append(book[r.Account], r)
	}
	return book, nil
}

// Never infer an account from a parent, a pending opening or an earlier chat turn.
func (book accountBook) check(t Transaction) error {
	if err := Validate(t); err != nil {
		return err
	}
	for _, p := range t.Postings {
		if err := book.available(p.Account, t.Date, p.Units.Currency); err != nil {
			return err
		}
	}
	return nil
}

func (book accountBook) context() map[string][]string {
	out := make(map[string][]string, len(book))
	for name, rows := range book {
		for _, r := range rows {
			out[name] = append(out[name], strings.TrimSpace(r.Date+" "+r.Kind+" "+r.Currency))
		}
	}
	return out
}

func mapPostingError(err error) string {
	switch err {
	case ErrNotBalanced:
		return "交易按币种计算后借贷不平衡"
	case ErrInvalidDate:
		return "交易日期无效"
	default:
		return err.Error()
	}
}

func (book accountBook) available(name, date, currency string) error {
	rows := book[name]
	if len(rows) == 0 {
		return fmt.Errorf("%w：账户 %s 不存在，请选择已有账户或先开户", ErrPosting, name)
	}
	var open repository.AccountDirective
	closed := ""
	for _, r := range rows {
		if r.Date > date {
			continue
		}
		if r.Kind == "open" && r.Date >= open.Date {
			open = r
		}
		if r.Kind == "close" && r.Date > closed {
			closed = r.Date
		}
	}
	if open.Date == "" {
		return fmt.Errorf("%w：%s 在 %s 尚未开户", ErrPosting, name, date)
	}
	// Beancount orders close directives after transactions on the same day.
	if closed > open.Date && closed < date {
		return fmt.Errorf("%w：%s 在 %s 已关闭", ErrPosting, name, date)
	}
	if open.Currency != "" && currency != "" && !strings.Contains(","+strings.ReplaceAll(open.Currency, " ", "")+",", ","+currency+",") {
		return fmt.Errorf("%w：%s 仅允许 %s，收到 %s", ErrPosting, name, open.Currency, currency)
	}
	return nil
}

// Resolve only exact names or a unique, active account path suffix.
// A misspelled fully qualified account must never fall back to another root.
func (book accountBook) resolve(raw, date, currency string) (string, error) {
	raw = strings.TrimSpace(raw)
	if _, ok := book[raw]; ok {
		return raw, book.available(raw, date, currency)
	}
	matches := []string{}
	key := strings.ToLower(raw)
	for name := range book {
		full := strings.ToLower(name)
		if (full == key || strings.HasSuffix(full, ":"+key)) && book.available(name, date, currency) == nil {
			matches = append(matches, name)
		}
	}
	switch len(matches) {
	case 0:
		return "", book.available(raw, date, currency)
	case 1:
		return matches[0], nil
	}
	sort.Strings(matches)
	return "", fmt.Errorf("“%s”匹配多个可用账户，请指定完整名称：%s", raw, strings.Join(matches[:min(6, len(matches))], "、"))
}
