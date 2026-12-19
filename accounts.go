package main

import (
	"agentic-lab/internal/vtb"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

type executor interface {
	Exec(string, ...any) (sql.Result, error)
}

func saveAccount(db executor, id int64, s vtb.Statement) {
	key, label := "", "Счёт не определён"
	if len(s.Account) == 20 {
		key = fmt.Sprintf("%x", sha256.Sum256([]byte(s.Account)))
		label = "•• " + s.Account[16:]
	}
	fee := s.Fees > 0 && s.IncomeKopecks-s.DeclaredIncome == s.Fees && s.ExpenseKopecks-s.DeclaredExpense == s.Fees
	_, e := db.Exec("INSERT INTO import_accounts(import_id,account_key,label,fee_difference) VALUES(?,?,?,?)", id, key, label, fee)
	must(e)
}

// Read only missing metadata. Original operations and edits stay untouched.
func (a *app) backfill() {
	rows, e := a.db.Query("SELECT id,path FROM imports WHERE id NOT IN (SELECT import_id FROM import_accounts)")
	must(e)
	paths := map[int64]string{}
	for rows.Next() {
		var id int64
		var path string
		must(rows.Scan(&id, &path))
		paths[id] = path
	}
	must(rows.Err())
	must(rows.Close())
	for id, path := range paths {
		s, e := vtb.Parse(filepath.Join(a.dir, path))
		if e == nil {
			saveAccount(a.db, id, s)
		}
	}
}

type leg struct {
	id, importID int64
	label        string
}
type route struct {
	from, to, date string
	amount         int64
}
type sides struct{ debits, credits []leg }

var fromNumber = regexp.MustCompile("сосчета[^0-9]{0,15}([0-9]{20})(?:[^0-9]|$)")
var toNumber = regexp.MustCompile("насчет[^0-9]{0,15}([0-9]{20})(?:[^0-9]|$)")

func accountRef(re *regexp.Regexp, text string) string {
	matches := re.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return ""
	}
	for _, m := range matches[1:] {
		if m[1] != matches[0][1] {
			return ""
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(matches[0][1])))
}
func transferRoute(description, date string, amount int64, account string) (route, bool) {
	text := strings.Join(strings.Fields(strings.ReplaceAll(strings.ToLower(description), "ё", "е")), "")
	from, to := accountRef(fromNumber, text), accountRef(toNumber, text)
	if from == "" || to == "" || from == to || amount == 0 || amount < 0 && account != from || amount > 0 && account != to {
		return route{}, false
	}
	if amount < 0 {
		amount = -amount
	}
	return route{from, to, date, amount}, true
}
func (a *app) transfers() map[int64]object {
	rows, e := a.db.Query("SELECT o.id,o.import_id,account_key,label,transaction_date,amount_kopecks,source_description FROM operations o JOIN import_accounts a ON a.import_id=o.import_id WHERE account_key<>'' AND amount_kopecks<>0")
	must(e)
	defer rows.Close()
	groups := map[route]*sides{}
	for rows.Next() {
		var v leg
		var account, date, description string
		var amount int64
		must(rows.Scan(&v.id, &v.importID, &account, &v.label, &date, &amount, &description))
		k, ok := transferRoute(description, date, amount, account)
		if !ok {
			continue
		}
		if groups[k] == nil {
			groups[k] = &sides{}
		}
		g := groups[k]
		if amount < 0 {
			g.debits = append(g.debits, v)
		} else {
			g.credits = append(g.credits, v)
		}
	}
	must(rows.Err())
	result := map[int64]object{}
	for k, g := range groups {
		// Repeated equal transfers are confirmed as a set, never paired by guess.
		if len(g.debits) != len(g.credits) || !oneImport(g.debits) || !oneImport(g.credits) {
			continue
		}
		link := func(source, other []leg, value int64) {
			for _, v := range source {
				peer := object{"account": other[0].label, "date": k.date, "amount": value, "count": len(other)}
				if len(other) == 1 {
					peer["id"] = other[0].id
				}
				result[v.id] = peer
			}
		}
		link(g.debits, g.credits, k.amount)
		link(g.credits, g.debits, -k.amount)
	}
	return result
}
func oneImport(side []leg) bool {
	for _, v := range side {
		if v.importID != side[0].importID {
			return false
		}
	}
	return len(side) > 0
}
