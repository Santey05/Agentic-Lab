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
var dateRE = regexp.MustCompile("[0-9]{2}[.][0-9]{2}[.][0-9]{4}")

func money(s string) (int64, error) {
	m := amountRE.FindStringSubmatch(strings.TrimSpace(s))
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
	desc  string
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
				if t.X > 385 && t.X < 520 {
					l.desc += " " + s
				}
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
	var groups [][]line
	var header, opening, closing bool
	for _, l := range lines {
		c := l.cells
		if !header {
			key := strings.ToLower(c[0])
			if n == 1 && len(c) == 2 && strings.Contains(key, "период") {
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
		if len(c) >= 5 || len(c[0]) == 10 && dateRE.MatchString(c[0]) && len(c) > 1 {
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
		// Wrapped lines are 8–9 points apart. Adjacent transactions have a wider gap.
		if l.desc != "" {
			i := len(groups) - 1
			if i < 0 || groups[i][len(groups[i])-1].y-l.y > 10 {
				groups = append(groups, nil)
				i++
			}
			groups[i] = append(groups[i], l)
		}
	}
	if n == 1 && (!opening || !closing || s.Period[0] == "") || len(ops) == 0 || len(groups) != len(ops) {
		return ErrUnsupportedFormat
	}
	for i, g := range groups {
		offset := g[0].y + g[len(g)-1].y - 2*centers[i]
		if offset < -4 || offset > 4 {
			return ErrUnsupportedFormat
		}
		var parts []string
		for _, l := range g {
			parts = append(parts, strings.TrimSpace(l.desc))
		}
		ops[i].SourceDescription = strings.Join(parts, " ")
	}
	s.Operations = append(s.Operations, ops...)
	return nil
}
