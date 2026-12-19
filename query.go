package main

import (
	"bytes"
	"cmp"
	"database/sql"
	"encoding/json"
	"fmt"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
	"net/http"
	"slices"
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

type ledgerRow struct {
	labelOrder, categoryOrder                                                      []byte
	id, importID, amount, number, seq, running                                     int64
	balance, cat                                                                   *int64
	date, processed, src, note, label, account, key, category, kind, search, price string
	automatic, edited                                                              bool
	peer                                                                           object
}

func (v *ledgerRow) json() object {
	effective := object{"description": v.label, "category_id": v.cat, "note": v.note}
	var edit object
	if v.edited {
		edit = effective
	}
	return object{"automatic": v.automatic, "running_balance": v.running, "account": v.account, "import_id": v.importID, "peer": v.peer, "id": v.id, "transaction_date": v.date,
		"source": object{"description": v.src, "amount_kopecks": v.amount, "balance_kopecks": v.balance, "page_number": v.number, "processed": v.processed, "sequence": v.seq}, "edit": edit, "effective": effective}
}
func (v *ledgerRow) shownBalance() int64 {
	if v.balance != nil {
		return *v.balance
	}
	return v.running
}
func (v *ledgerRow) inScope(id int64, account string) bool {
	return (id == 0 || id == v.importID) && (account == "" || account == v.key)
}

// Build a read-only snapshot for the local single-user app. A request only
// allocates JSON objects for its own page. Writers invalidate after commit.
func (a *app) ledger() []ledgerRow {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.snapshot != nil {
		return a.snapshot
	}
	peers := a.transfers()
	names := map[int64]string{}
	cats, e := a.db.Query("SELECT id,name FROM categories")
	must(e)
	defer cats.Close()
	for cats.Next() {
		var id int64
		var name string
		must(cats.Scan(&id, &name))
		names[id] = name
	}
	must(cats.Err())
	must(cats.Close())
	// Determine the PDF direction per statement, then calculate before any
	// date, text, amount or category filter. Never update the original balance.
	rows, e := a.db.Query(`WITH selected AS (
SELECT i.id,coalesce(a.account_key,'') account_key,coalesce(i.opening,0) opening,coalesce(a.label,'Счёт не определён') label,
 CASE WHEN (SELECT transaction_date FROM operations WHERE import_id=i.id ORDER BY source_sequence LIMIT 1)
          < (SELECT transaction_date FROM operations WHERE import_id=i.id ORDER BY source_sequence DESC LIMIT 1)
      THEN 1 ELSE -1 END AS step
 FROM imports i LEFT JOIN import_accounts a ON a.import_id=i.id

), ledger AS (
 SELECT o.*,s.account_key,s.label,s.opening+SUM(o.amount_kopecks) OVER (
 PARTITION BY o.import_id ORDER BY o.transaction_date,o.source_sequence*s.step
 ROWS UNBOUNDED PRECEDING) AS running
 FROM operations o JOIN selected s ON s.id=o.import_id
)
SELECT o.import_id,o.label,o.id,transaction_date,processed,source_description,amount_kopecks,balance_kopecks,page_number,source_sequence,
 e.description,e.category_id,coalesce(e.note,''),running,s.category_id,o.account_key FROM ledger o LEFT JOIN operation_edits e ON o.id=e.operation_id
 LEFT JOIN suggestions s ON s.operation_id=o.id
 ORDER BY transaction_date DESC,source_sequence DESC,o.id DESC`)
	must(e)
	defer rows.Close()
	items := []ledgerRow{}
	compare := collate.New(language.Russian, collate.IgnoreCase, collate.Numeric)
	var keys collate.Buffer
	categoryKeys := map[string][]byte{}
	for rows.Next() {
		var v ledgerRow
		var desc *string
		var auto *int64
		must(rows.Scan(&v.importID, &v.account, &v.id, &v.date, &v.processed, &v.src, &v.amount, &v.balance, &v.number, &v.seq, &desc, &v.cat, &v.note, &v.running, &auto, &v.key))
		v.peer = peers[v.id]
		v.automatic = desc == nil && auto != nil && v.peer == nil
		if v.automatic {
			v.cat = auto
		}
		v.edited = desc != nil
		v.label = v.src
		if v.edited {
			v.label = *desc
		}
		v.category = "Без категории"
		if v.cat != nil {
			v.category = names[*v.cat]
		} else if v.peer != nil {
			v.category = "Между счетами"
		}
		v.kind = "zero"
		sign := ""
		n := v.amount
		if n > 0 {
			v.kind = "credit"
			sign = "+"
		} else if n < 0 {
			v.kind = "debit"
			sign = "-"
			n = -n
		}
		v.price = fmt.Sprintf("%s%d,%02d", sign, n/100, n%100)
		v.search = strings.ToLower(strings.Join([]string{v.label, v.note, v.account, v.category}, " "))
		keys.Reset()
		v.labelOrder = bytes.Clone(compare.KeyFromString(&keys, v.label))
		if _, ok := categoryKeys[v.category]; !ok {
			keys.Reset()
			categoryKeys[v.category] = bytes.Clone(compare.KeyFromString(&keys, v.category))
		}
		v.categoryOrder = categoryKeys[v.category]
		items = append(items, v)
	}
	must(rows.Err())
	a.snapshot = items
	return items
}
func (a *app) invalidate() {
	a.mu.Lock()
	a.snapshot = nil
	a.mu.Unlock()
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
	price := compact(search)
	account := q.Get("account_id")
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if r.PathValue("id") != "" && id <= 0 {
		missing(w)
		return
	}
	cat, _ := strconv.ParseInt(category, 10, 64)
	data := a.ledger()
	list := make([]*ledgerRow, 0, len(data))
	for i := range data {
		v := &data[i]
		if !v.inScope(id, account) || v.date < from || to != "" && v.date > to {
			continue
		}
		if category == "uncategorized" && v.cat != nil || category != "" && category != "uncategorized" && (v.cat == nil || *v.cat != cat) {
			continue
		}
		if direction == "transfer" && v.peer == nil || direction != "" && direction != "transfer" && direction != v.kind {
			continue
		}
		if search != "" && !strings.Contains(v.search, search) && (price == "" || !strings.Contains(v.price, price)) {
			continue
		}
		list = append(list, v)
	}
	column, _ := strconv.Atoi(q.Get("sort"))
	desc := q.Get("desc") != "false"
	if column != 0 || !desc {

		slices.SortStableFunc(list, func(x, y *ledgerRow) int {
			if desc {
				x, y = y, x
			}
			switch column {
			case 1:
				return bytes.Compare(x.labelOrder, y.labelOrder)
			case 2:
				return bytes.Compare(x.categoryOrder, y.categoryOrder)
			case 3:
				return strings.Compare(x.kind, y.kind)
			case 4:
				return cmp.Compare(x.amount, y.amount)
			case 5:
				return cmp.Compare(x.shownBalance(), y.shownBalance())
			default:
				return strings.Compare(x.date, y.date)
			}
		})
	}
	p, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 500 {
		limit = 50
	}
	if p < 1 {
		p = 1
	}
	if q.Get("all") == "1" {
		limit = max(1, len(list))
		p = 1
	}
	start := len(list)
	if p <= len(list)/limit+1 {
		start = (p - 1) * limit
	}
	items := []object{}
	for _, v := range list[start:min(start+limit, len(list))] {
		items = append(items, v.json())
	}
	reply(w, 200, object{"items": items, "total": len(list), "page": p, "limit": limit})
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
