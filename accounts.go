package main

import (
	"agentic-lab/internal/vtb"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"path/filepath"
	"time"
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
	id                   int64
	account, label, date string
	amount               int64
	day                  int64
}
type bucket struct{ amount, day int64 }
type candidates struct {
	count int
	one   leg
}

func (a *app) transfers() map[int64]object {
	rows, e := a.db.Query(`SELECT o.id,account_key,label,transaction_date,amount_kopecks FROM operations o JOIN import_accounts a ON a.import_id=o.import_id WHERE account_key<>'' AND amount_kopecks<>0`)
	must(e)
	defer rows.Close()
	var legs []leg
	all := map[bucket][]leg{}
	for rows.Next() {
		var v leg
		must(rows.Scan(&v.id, &v.account, &v.label, &v.date, &v.amount))
		d, e := time.Parse(time.DateOnly, v.date)
		must(e)
		v.day = d.Unix() / 86400
		legs = append(legs, v)
		k := bucket{v.amount, v.day}
		all[k] = append(all[k], v)
	}
	must(rows.Err())
	// Match across all imports before applying filters. Both legs must be unique.
	choices := map[int64]candidates{}
	for _, v := range legs {
		var c candidates
	days:
		for day := v.day - 1; day <= v.day+1; day++ {
			for _, other := range all[bucket{-v.amount, day}] {
				if other.account == v.account {
					continue
				}
				c.count++
				c.one = other
				if c.count > 1 {
					break days
				}
			}
		}
		choices[v.id] = c
	}
	result := map[int64]object{}
	for id, c := range choices {
		if c.count == 1 && choices[c.one.id].count == 1 {
			result[id] = object{"id": c.one.id, "account": c.one.label, "date": c.one.date, "amount": c.one.amount}
		}
	}
	return result
}
