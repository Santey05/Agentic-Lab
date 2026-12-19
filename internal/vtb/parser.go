package vtb

import (
	"errors"
	"github.com/ledongthuc/pdf"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ErrNoText = errors.New("vtb: no text")
var amountRE = regexp.MustCompile("^(-?)([0-9]{1,14})(?:[.,]([0-9]{2}))? RUB$")
var grouped = regexp.MustCompile(`^-?[0-9]{1,3}( [0-9]{3})+([.,][0-9]{2})?$`)
var accountRE = regexp.MustCompile(`(?:^|[^0-9])([0-9]{20})(?:[^0-9]|$)`)
var dateRE = regexp.MustCompile("[0-9]{2}[.][0-9]{2}[.][0-9]{4}")

func money(s string) (int64, error) {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.NewReplacer("−", "-", "₽", "RUB").Replace(s)
	if strings.HasSuffix(s, "RUB") {
		digits := strings.TrimSpace(strings.TrimSuffix(s, "RUB"))
		if grouped.MatchString(digits) {
			digits = strings.ReplaceAll(digits, " ", "")
		}
		s = digits + " RUB"
	}
	m := amountRE.FindStringSubmatch(s)
	if m == nil {
		return 0, ErrUnsupportedFormat
	}
	if m[3] == "" {
		m[3] = "00"
	}
	n, e := strconv.ParseInt(m[1]+m[2]+m[3], 10, 64)
	return n, e
}

type line struct {
	y     int
	cells []string
	xs    []float64
}

func Parse(path string) (out Statement, err error) {
	defer func() {
		if recover() != nil {
			out = Statement{}
			err = ErrInvalidPDF
		}
	}()
	f, e := os.Open(path)
	if e != nil {
		return out, ErrInvalidPDF
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return out, ErrInvalidPDF
	}
	doc, e := pdf.NewReader(f, info.Size())
	if e != nil || doc.NumPage() < 1 || doc.NumPage() > 1000 {
		return out, ErrInvalidPDF
	}
	for n := 1; n <= doc.NumPage(); n++ {
		rows, e := doc.Page(n).GetTextByRow()
		if e != nil {
			return Statement{}, ErrInvalidPDF
		}
		var lines []line
		for _, r := range rows {
			sort.SliceStable(r.Content, func(i, j int) bool { return r.Content[i].X < r.Content[j].X })
			l := line{y: int(r.Position)}
			for _, t := range r.Content {
				s := strings.TrimSpace(t.S)
				if s == "" {
					continue
				}
				l.cells = append(l.cells, s)
				l.xs = append(l.xs, t.X)
			}
			if len(l.cells) > 0 {
				lines = append(lines, l)
			}
		}
		sort.SliceStable(lines, func(i, j int) bool { return lines[i].y > lines[j].y })
		if len(lines) == 0 {
			return Statement{}, ErrNoText
		}
		if e = out.page(n, lines); e != nil {
			return Statement{}, e
		}
	}
	out.DiffKopecks = out.OpeningBalanceKopecks + out.IncomeKopecks - out.ExpenseKopecks - out.ClosingBalanceKopecks
	out.Reconciled = out.DiffKopecks == 0 && out.IncomeKopecks == out.DeclaredIncome && out.ExpenseKopecks == out.DeclaredExpense
	return out, nil
}
func (s *Statement) page(n int, lines []line) error {
	var ops []Operation
	var centers []int
	var descriptions, parties []fragment
	left, right := 385.0, 500.0
	var header, opening, closing bool
	for _, l := range lines {
		c := l.cells
		if !header {
			key := strings.ToLower(c[0])
			if n == 1 && strings.Contains(strings.ReplaceAll(key, "ё", "е"), "счет") {
				if m := accountRE.FindStringSubmatch(strings.Join(strings.Fields(strings.Join(c, "")), "")); len(m) > 0 {
					if s.Account != "" && s.Account != m[1] {
						return ErrUnsupportedFormat
					}
					s.Account = m[1]
				}
			}
			// Locate text columns from the repeated table headings on each page.
			for i, cell := range c {
				label := strings.ToLower(cell)
				if strings.Contains(label, "описан") {
					left = l.xs[i] - 24
				}
				if strings.Contains(label, "получател") || strings.Contains(label, "отправител") {
					right = l.xs[i] - 14
				}
			}
			if n == 1 && len(c) >= 2 && strings.Contains(key, "период") && dateRE.MatchString(strings.Join(c, " ")) {
				dates := dateRE.FindAllString(strings.Join(c, " "), -1)
				if len(dates) != 2 {
					return ErrUnsupportedFormat
				}
				for i, d := range dates {
					v, e := parseDate(d)
					if e != nil {
						return e
					}
					s.Period[i] = v.Format(time.DateOnly)
				}
			}
			if n == 1 && len(c) == 2 && strings.Contains(key, "комиссий") {
				if amount, err := money(c[1]); err == nil {
					if amount < 0 {
						amount = -amount
					}
					s.Fees = amount
				}
			}
			if n == 1 && len(c) == 4 {
				var a, b *int64
				switch {
				case strings.Contains(key, "начал") && strings.Contains(strings.ToLower(c[2]), "поступ"):
					a, b = &s.OpeningBalanceKopecks, &s.DeclaredIncome
					opening = true
				case strings.Contains(key, "конец") && strings.Contains(strings.ToLower(c[2]), "расход"):
					a, b = &s.ClosingBalanceKopecks, &s.DeclaredExpense
					closing = true
				}
				if a != nil {
					var e error
					*a, e = money(c[1])
					if e != nil {
						return e
					}
					*b, e = money(c[3])
					if e != nil {
						return e
					}
					if *b < 0 {
						*b = -*b
					}
				}
			}
			header = len(c) >= 2 && strings.Contains(key, "приход") && strings.Contains(strings.ToLower(c[1]), "расход")
			continue
		}
		first := 0
		if len(c) >= 5 || len(c[0]) == 10 && dateRE.MatchString(c[0]) && l.xs[0] < left {
			first = 5
			if len(c) < 5 {
				return ErrUnsupportedFormat
			}
			d, e := parseDate(c[0])
			if e != nil {
				return e
			}
			processed, e := parseDate(c[1])
			if e != nil {
				return e
			}
			var v [3]int64
			for i := range v {
				v[i], e = money(c[i+2])
				if e != nil {
					return e
				}
			}
			if v[1] < 0 || v[2] > 0 || v[1] != 0 && v[2] != 0 || v[0] != v[1]+v[2] {
				return ErrUnsupportedFormat
			}
			s.IncomeKopecks += v[1]
			s.ExpenseKopecks -= v[2]
			if s.IncomeKopecks < 0 || s.ExpenseKopecks < 0 {
				return ErrUnsupportedFormat
			}
			ops = append(ops, Operation{SourceSequence: len(s.Operations) + len(ops) + 1, Date: d, Processed: processed, AmountKopecks: v[0], PageNumber: n})
			centers = append(centers, l.y)
		}
		// A page number in the bottom margin is not a counterparty.
		if len(c) == 1 && l.y < 55 && l.xs[0] >= right {
			if _, err := strconv.Atoi(c[0]); err == nil {
				continue
			}
		}
		for i := first; i < len(c); i++ {
			switch {
			case l.xs[i] >= right:
				parties = append(parties, fragment{l.y, c[i]})
			case l.xs[i] >= left:
				descriptions = append(descriptions, fragment{l.y, c[i]})
			}
		}
	}
	if n == 1 && (!opening || !closing || s.Period[0] == "") || len(ops) == 0 || left >= right {
		return ErrUnsupportedFormat
	}
	desc, ok := align(centers, descriptions, true)
	if !ok {
		return ErrUnsupportedFormat
	}
	party, ok := align(centers, parties, false)
	if !ok {
		return ErrUnsupportedFormat
	}
	for i := range ops {
		ops[i].SourceDescription = desc[i]
		if party[i] != "" {
			ops[i].SourceDescription += " · " + party[i]
		}
	}
	s.Operations = append(s.Operations, ops...)
	return nil
}

type fragment struct {
	y    int
	text string
}

// A wrapped cell is vertically centered on its amount. Match the top and
// bottom around that anchor independently for each column. Adjacent rows
// need no whitespace separator. Never move a fragment past another anchor.
func align(centers []int, parts []fragment, required bool) ([]string, bool) {
	cells := make([]string, len(centers))
	for i, y := range centers {
		if len(parts) == 0 || parts[0].y < y-2 {
			if required {
				return nil, false
			}
			continue
		}
		if i+1 < len(centers) && parts[0].y <= centers[i+1]+2 {
			if required {
				return nil, false
			}
			continue
		}
		end := -1
		for j, p := range parts {
			if i+1 < len(centers) && p.y <= centers[i+1]+2 {
				break
			}
			delta := parts[0].y + p.y - 2*y
			if delta < -5 {
				break
			}
			// A trailing blank wrap can shift a multiline cell by half a line.
			if delta <= 5 || (required && j >= 2 && p.y < y && delta <= 10) {
				end = j
			}
		}
		if end < 0 {
			if required {
				return nil, false
			}
			continue
		}
		var words []string
		for _, p := range parts[:end+1] {
			words = append(words, p.text)
		}
		cells[i] = strings.Join(words, " ")
		parts = parts[end+1:]
	}
	return cells, len(parts) == 0
}
