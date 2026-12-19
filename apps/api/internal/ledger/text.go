package ledger

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

var (
	ErrNotBalanced      = errors.New("transaction not balanced")
	ErrInvalidDate      = errors.New("invalid transaction date")
	ErrNoPostings       = errors.New("transaction requires at least two postings")
	ErrDuplicateAccount = errors.New("account already exists")
	ErrAccountNotClosed = errors.New("account is not closed")
)

// Validate 校验交易结构：日期、分录数量、借贷平衡。
func Validate(t Transaction) error {
	if _, err := time.Parse("2006-01-02", t.Date); err != nil {
		return ErrInvalidDate
	}
	if len(t.Postings) < 2 {
		return ErrNoPostings
	}
	sums := map[string]decimal.Decimal{}
	for _, p := range t.Postings {
		if err := validateAccountName(p.Account); err != nil {
			return fmt.Errorf("%w：%s，%v", ErrPosting, p.Account, err)
		}
		if p.Units == nil {
			return fmt.Errorf("%w：%s 缺少金额", ErrPosting, p.Account)
		}
		n, err := parseAmount(*p.Units)
		if err != nil {
			return err
		}
		currency := p.Units.Currency
		rate := p.Price
		if p.Cost != nil {
			if p.Cost.Date != "" {
				if _, e := time.Parse("2006-01-02", p.Cost.Date); e != nil {
					return ErrInvalidDate
				}
			}
			rate = &Amount{Number: p.Cost.Number, Currency: p.Cost.Currency}
		}
		if rate != nil {
			v, e := parseAmount(*rate)
			if e != nil || v.IsNegative() {
				return fmt.Errorf("%w：价格或成本无效", ErrPosting)
			}
			n = n.Mul(v)
			currency = rate.Currency
		}
		sums[currency] = sums[currency].Add(n)
	}
	for _, v := range sums {
		if !v.IsZero() {
			return ErrNotBalanced
		}
	}
	return nil
}

var numeric = regexp.MustCompile("^[+-]?([0-9]+|[0-9]{1,3}(,[0-9]{3})+)([.][0-9]+)?$")

func parseAmount(a Amount) (decimal.Decimal, error) {
	if !numeric.MatchString(a.Number) || !commodity.MatchString(a.Currency) {
		return decimal.Zero, fmt.Errorf("%w：金额或币种格式错误", ErrPosting)
	}
	return decimal.NewFromString(strings.ReplaceAll(a.Number, ",", ""))
}

// BuildBeanText 生成交易块文本，并返回需要写入 price 文件的指令行。
func BuildBeanText(t Transaction, operatingCurrency string) (string, []string, error) {
	if err := Validate(t); err != nil {
		return "", nil, err
	}
	flag := t.Flag
	if flag == "" {
		flag = "*"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s", t.Date, flag)
	if t.Payee != "" || t.Narration != "" {
		fmt.Fprintf(&b, " %q %q", cleanString(t.Payee), cleanString(t.Narration))
	}
	for _, tag := range t.Tags {
		if tag = strings.TrimSpace(tag); tag != "" {
			b.WriteString(" #" + tag)
		}
	}
	for _, link := range t.Links {
		if link = strings.TrimSpace(link); link != "" {
			b.WriteString(" ^" + link)
		}
	}
	for _, p := range t.Postings {
		b.WriteString("\n  " + p.Account)
		if p.Units != nil && p.Units.Number != "" {
			b.WriteString("  " + formatNumber(p.Units.Number) + " " + p.Units.Currency)
		}
		if p.Cost != nil && p.Cost.Number != "" {
			b.WriteString(" {" + formatNumber(p.Cost.Number) + " " + p.Cost.Currency)
			if p.Cost.Date != "" {
				b.WriteString(", " + p.Cost.Date)
			}
			b.WriteString("}")
		} else if p.Price != nil && p.Price.Number != "" {
			b.WriteString(" @ " + formatNumber(p.Price.Number) + " " + p.Price.Currency)
		}
	}

	priceLines := make([]string, 0)
	for _, p := range t.Postings {
		if p.Units != nil && p.Price != nil && p.Price.Number != "" &&
			p.Units.Currency != "" && p.Units.Currency != operatingCurrency {
			priceLines = append(priceLines, fmt.Sprintf("%s price %s %s %s",
				t.Date, p.Units.Currency, formatNumber(p.Price.Number), p.Price.Currency))
		}
	}
	return b.String(), priceLines, nil
}

func cleanString(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), `"`, "")
}

func formatNumber(s string) string {
	d, err := decimal.NewFromString(strings.ReplaceAll(s, ",", ""))
	if err != nil {
		return s
	}
	if d.Exponent() < -2 {
		return d.StringFixed(-d.Exponent())
	}
	return d.StringFixed(2)
}
