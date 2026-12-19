package main

import (
	"agentic-lab/internal/vtb"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccounts(t *testing.T) {
	dir := t.TempDir()
	a := openStore(dir)
	defer a.db.Close()
	add := func(id int, day string, amount int, account string) {
		_, e := a.db.Exec("INSERT INTO imports(id,path) VALUES(?,?)", id, account+day+strings.Repeat("x", id))
		must(e)
		saveAccount(a.db, int64(id), vtb.Statement{Account: account})
		_, e = a.db.Exec("INSERT INTO operations(id,import_id,transaction_date,processed,amount_kopecks,source_description,page_number,source_sequence) VALUES(?,?,?,?,?,'Тест',1,1)", id, id, day, day, amount)
		must(e)
	}
	one, two := strings.Repeat("1", 20), strings.Repeat("2", 20)
	add(1, "2026-03-01", -500, one)
	add(2, "2026-03-02", 500, one)
	add(3, "2026-03-04", 500, two)
	add(4, "2026-03-01", 500, "")
	if len(a.transfers()) != 0 {
		t.Fatal("unrelated legs")
	}
	add(5, "2026-03-01", 500, two)
	if len(a.transfers()) != 0 {
		t.Fatal("amount and date alone are insufficient")
	}
	text := "Перечисление со счёта № " + one + " на счет " + two
	_, e := a.db.Exec("UPDATE operations SET source_description=? WHERE id IN (1,5)", text)
	must(e)
	if len(a.transfers()) != 2 {
		t.Fatal("unique match")
	}
	var key string
	must(a.db.QueryRow("SELECT account_key FROM import_accounts WHERE import_id=1").Scan(&key))
	for url, want := range map[string]string{"?direction=transfer": "2", "?account_id=" + key: "2", "?account_id=" + key + "&direction=transfer": "1", "?direction=debit": "1"} {
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/api/v1/operations"+url, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"total":`+want) {
			t.Fatal(url, w.Code)
		}
	}
	add(6, "2026-03-01", 500, two)
	_, e = a.db.Exec("UPDATE operations SET source_description=? WHERE id=6", text)
	must(e)
	if len(a.transfers()) != 0 {
		t.Fatal("ambiguous candidates")
	}
}
func TestBackfill(t *testing.T) {
	dir := t.TempDir()
	a := openStore(dir)
	must(os.WriteFile(filepath.Join(dir, "old.pdf"), []byte(fixture("4549.75 RUB")), 0600))
	_, e := a.db.Exec("INSERT INTO imports(id,path) VALUES(1,'old.pdf')")
	must(e)
	must(a.db.Close())
	a = openStore(dir)
	defer a.db.Close()
	var label string
	must(a.db.QueryRow("SELECT label FROM import_accounts WHERE import_id=1").Scan(&label))
	if label != "•• 1111" {
		t.Fatal("missing account")
	}
}
