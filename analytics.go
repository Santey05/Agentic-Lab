package main

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

type reportFilter struct {
	Import                                int64
	Account, From, To, Group, Pick, Focus string
	Internal, Expand                      bool
	Side, Limit                           int
}
type interval struct {
	Start   string `json:"start"`
	End     string `json:"end"`
	Income  int64  `json:"income"`
	Expense int64  `json:"expense"`
}

func addTotal(t *[3]int64, amount int64) {
	if amount > 0 {
		t[0] += amount
	} else {
		t[1] -= amount
	}
	t[2] += amount
}
func (a *app) analytics(w http.ResponseWriter, r *http.Request) {
	var q reportFilter
	if !decode(r, &q) {
		invalid(w)
		return
	}
	start, e1 := time.Parse(time.DateOnly, q.From)
	end, e2 := time.Parse(time.DateOnly, q.To)
	if e1 != nil || e2 != nil || start.After(end) || q.Side < 0 || q.Side > 1 {
		invalid(w)
		return
	}
	days := int((end.Unix()-start.Unix())/86400) + 1
	step := 1
	if days > 98 {
		step = (days + 11) / 12
	} else if days > 16 {
		step = 7
	}
	series := []interval{}
	for n := 0; n < days; n += step {
		series = append(series, interval{Start: start.AddDate(0, 0, n).Format(time.DateOnly), End: start.AddDate(0, 0, min(days-1, n+step-1)).Format(time.DateOnly)})
	}
	prev := start.AddDate(0, 0, -days).Format(time.DateOnly)
	var current, prior [3]int64
	var counts [2]int
	var transfers, previous, matched int
	var total int64
	groups := map[string]int64{}
	entries := []object{}
	data := a.ledger()
	for i := range data {
		v := &data[i]
		if !v.inScope(q.Import, q.Account) || v.date < prev || v.date > q.To {
			continue
		}
		if v.peer != nil {
			if v.date >= q.From {
				transfers++
			}
			if !q.Internal {
				continue
			}
		}
		if v.date < q.From {
			addTotal(&prior, v.amount)
			previous++
			continue
		}
		addTotal(&current, v.amount)
		index := sort.Search(len(series), func(i int) bool { return series[i].End >= v.date })
		b := &series[index]
		if v.amount > 0 {
			b.Income += v.amount
			counts[0]++
		} else if v.amount < 0 {
			b.Expense -= v.amount
			counts[1]++
		}
		if q.Focus != "" && q.Focus != b.Start || q.Side == 0 && v.amount <= 0 || q.Side == 1 && v.amount >= 0 {
			continue
		}
		key := v.category
		if q.Group == "party" {
			_, party, _ := strings.Cut(v.src, " · ")
			key = party
			if key == "" {
				key = v.label
			}
		}
		n := v.amount
		if n < 0 {
			n = -n
		}
		total += n
		groups[key] += n
		if q.Pick != "" && key != q.Pick {
			continue
		}
		matched++
		if matched <= max(10, q.Limit) {
			entries = append(entries, v.json())
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if groups[keys[i]] == groups[keys[j]] {
			return keys[i] < keys[j]
		}
		return groups[keys[i]] > groups[keys[j]]
	})
	sorted := [][2]any{}
	for i, k := range keys {
		if !q.Expand && i >= 7 {
			break
		}
		sorted = append(sorted, [2]any{k, groups[k]})
	}
	reply(w, 200, object{"current": current, "prior": prior, "previous": previous, "counts": counts, "series": series, "nTransfers": transfers, "total": total, "sorted": sorted, "groups": len(keys), "entries": entries, "matched": matched})
}
