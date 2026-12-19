package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"golang.org/x/text/unicode/norm"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func missing(w http.ResponseWriter) { fail(w, 404, "missing", "Запись не найдена.") }
func invalid(w http.ResponseWriter) {
	fail(w, 400, "invalid", "Проверьте введённые данные.")
}
func page(w http.ResponseWriter, r *http.Request, items []object) {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if p < 1 {
		p = 1
	}
	if limit < 1 || limit > 500 {
		limit = 50
	}
	start := len(items)
	if p <= len(items)/limit+1 {
		start = (p - 1) * limit
	}
	reply(w, 200, object{"items": items[start:min(start+limit, len(items))], "total": len(items), "page": p, "limit": limit})
}
func (a *app) imports(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rows, e := a.db.Query(`SELECT i.id,filename,start,end,opening,closing,diff,status,created_at,
 coalesce(a.account_key,''),coalesce(a.label,'Счёт не определён'),coalesce(a.fee_difference,0),count(o.id),sum(max(amount_kopecks,0)),sum(max(-amount_kopecks,0))
 FROM imports i JOIN operations o ON i.id=o.import_id LEFT JOIN import_accounts a ON a.import_id=i.id
 WHERE ?='' OR i.id=? GROUP BY i.id ORDER BY i.id DESC`, id, id)
	must(e)
	defer rows.Close()
	items := []object{}
	for rows.Next() {
		var key, opening, closing, diff, count, in, out int64
		var account, label string
		var fee bool
		var file, start, end, status, created string
		must(rows.Scan(&key, &file, &start, &end, &opening, &closing, &diff, &status, &created, &account, &label, &fee, &count, &in, &out))
		items = append(items, object{"account_id": account, "account": label, "fee_difference": fee, "id": key, "filename": file, "start": start, "end": end, "opening": opening, "closing": closing, "diff": diff, "status": status, "created_at": created, "count": count, "income": in, "expense": out})
	}
	must(rows.Err())
	if id == "" {
		page(w, r, items)
		return
	}
	if len(items) == 0 {
		missing(w)
		return
	}
	reply(w, 200, items[0])
}
func compact(s string) string {
	return strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", ".", ",", "−", "-", "₽", "").Replace(strings.ToLower(s))
}
func (a *app) operations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to, category, direction := q.Get("from"), q.Get("to"), q.Get("category_id"), q.Get("direction")
	for _, d := range []string{from, to} {
		if d != "" {
			if _, e := time.Parse(time.DateOnly, d); e != nil {
				invalid(w)
				return
			}
		}
	}
	if from > to && to != "" {
		invalid(w)
		return
	}
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))
	peers := a.transfers()

	account := q.Get("account_id")
	idFilter := r.PathValue("id")
	// Determine the PDF direction per statement, then calculate before any
	// date, text, amount or category filter. Never update the original balance.
	rows, e := a.db.QueryContext(r.Context(), `WITH selected AS (
SELECT i.id,coalesce(i.opening,0) opening,coalesce(a.label,'Счёт не определён') label,
 CASE WHEN (SELECT transaction_date FROM operations WHERE import_id=i.id ORDER BY source_sequence LIMIT 1)
          < (SELECT transaction_date FROM operations WHERE import_id=i.id ORDER BY source_sequence DESC LIMIT 1)
      THEN 1 ELSE -1 END AS step
 FROM imports i LEFT JOIN import_accounts a ON a.import_id=i.id
 WHERE (?='' OR i.id=?) AND (?='' OR a.account_key=?)
), ledger AS (
 SELECT o.*,s.label,s.opening+SUM(o.amount_kopecks) OVER (
 PARTITION BY o.import_id ORDER BY o.transaction_date,o.source_sequence*s.step
 ROWS UNBOUNDED PRECEDING) AS running
 FROM operations o JOIN selected s ON s.id=o.import_id
)
SELECT o.import_id,o.label,o.id,transaction_date,processed,source_description,amount_kopecks,balance_kopecks,page_number,source_sequence,
 e.description,e.category_id,coalesce(e.note,''),running,s.category_id FROM ledger o LEFT JOIN operation_edits e ON o.id=e.operation_id
 LEFT JOIN suggestions s ON s.operation_id=o.id WHERE transaction_date>=? AND (?='' OR transaction_date<=?)
 ORDER BY transaction_date DESC,source_sequence DESC,o.id DESC`, idFilter, idFilter, account, account, from, to, to)
	must(e)
	defer rows.Close()
	items := []object{}
	for rows.Next() {
		var accountLabel string
		var importID, running int64
		var id, amount, number, seq int64
		var balance, cat, auto *int64
		var date, processed, src, note string
		var desc *string
		must(rows.Scan(&importID, &accountLabel, &id, &date, &processed, &src, &amount, &balance, &number, &seq, &desc, &cat, &note, &running, &auto))
		automatic := desc == nil && auto != nil && peers[id] == nil
		if automatic {
			cat = auto
		}
		kind := "zero"
		if amount > 0 {
			kind = "credit"
		} else if amount < 0 {
			kind = "debit"
		}
		key := "uncategorized"
		if cat != nil {
			key = strconv.FormatInt(*cat, 10)
		}
		if category != "" && category != key || direction == "transfer" && peers[id] == nil || direction != "" && direction != "transfer" && direction != kind {
			continue
		}
		label := src
		if desc != nil {
			label = *desc
		}
		if search != "" && !strings.Contains(strings.ToLower(label), search) {
			cents := amount
			sign := "+"
			if cents < 0 {
				sign = "-"
				cents = -cents
			}
			if !strings.Contains(fmt.Sprintf("%s%d,%02d", sign, cents/100, cents%100), compact(search)) {
				continue
			}
		}
		effective := object{"description": label, "category_id": cat, "note": note}
		var edit object
		if desc != nil {
			edit = effective
		}
		items = append(items, object{"automatic": automatic, "running_balance": running, "account": accountLabel, "import_id": importID, "peer": peers[id], "id": id, "transaction_date": date, "source": object{"description": src, "amount_kopecks": amount, "balance_kopecks": balance, "page_number": number, "processed": processed, "sequence": seq}, "edit": edit, "effective": effective})
	}
	must(rows.Err())
	if q.Get("all") == "1" {
		reply(w, 200, object{"items": items, "total": len(items)})
		return
	}
	page(w, r, items)
}
func decode(r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 65536))
	d.DisallowUnknownFields()
	return d.Decode(v) == nil
}
func (a *app) categories(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	switch r.Method {
	case "GET":
		rows, e := a.db.Query("SELECT id,name FROM categories ORDER BY normalized")
		must(e)
		defer rows.Close()
		items := []object{}
		for rows.Next() {
			var key int
			var name string
			must(rows.Scan(&key, &name))
			items = append(items, object{"id": key, "name": name})
		}
		must(rows.Err())
		reply(w, 200, items)
		return
	case "DELETE":
		_, e := a.db.Exec("DELETE FROM categories WHERE id=?", id)
		must(e)
		reply(w, 204, nil)
		return
	}
	var c struct{ Name string }
	if !decode(r, &c) {
		invalid(w)
		return
	}
	name := strings.TrimSpace(c.Name)
	key := strings.ToLower(norm.NFKC.String(name))
	if key == "" || len(name) > 300 {
		invalid(w)
		return
	}
	var result sql.Result
	var e error
	status := 200
	if id == "" {
		status = 201
		result, e = a.db.Exec("INSERT INTO categories(name,normalized) VALUES(?,?)", name, key)
	} else {
		result, e = a.db.Exec("UPDATE categories SET name=?,normalized=? WHERE id=?", name, key, id)
	}
	if e != nil && strings.Contains(e.Error(), "UNIQUE") {
		fail(w, 409, "duplicate_category", "Такая категория уже есть.")
		return
	}
	must(e)
	count, e := result.RowsAffected()
	must(e)
	if count == 0 {
		missing(w)
		return
	}
	number, _ := strconv.Atoi(id)
	if status == 201 {
		v, e := result.LastInsertId()
		must(e)
		number = int(v)
	}
	reply(w, status, object{"id": number, "name": name})
}
func (a *app) edit(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Description string `json:"description"`
		Category    *int64 `json:"category_id"`
		Note        string `json:"note"`
	}
	if !decode(r, &v) || strings.TrimSpace(v.Description) == "" {
		invalid(w)
		return
	}
	_, e := a.db.Exec(`INSERT INTO operation_edits(operation_id,description,category_id,note) VALUES(?,?,?,?)
 ON CONFLICT(operation_id) DO UPDATE SET description=excluded.description,category_id=excluded.category_id,note=excluded.note,updated_at=CURRENT_TIMESTAMP`, r.PathValue("id"), v.Description, v.Category, v.Note)
	if e != nil && strings.Contains(e.Error(), "FOREIGN KEY") {
		missing(w)
		return
	}
	must(e)
	reply(w, 200, v)
}
