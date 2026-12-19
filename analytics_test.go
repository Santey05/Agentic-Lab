package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReport(t *testing.T) {
	a := openStore(t.TempDir())
	defer a.db.Close()
	_, e := a.db.Exec(`INSERT INTO imports(id,opening) VALUES(1,0);
 INSERT INTO operations(import_id,source_sequence,transaction_date,processed,source_description,amount_kopecks,page_number) VALUES
 (1,1,'2026-03-01','','Покупка · Магазин',-200,1),(1,2,'2026-03-02','','Кафе',-400,1),(1,3,'2026-03-02','','Зарплата',500,1),(1,4,'2026-02-28','','Тест',-150,1);`)
	must(e)
	req := func(method, url, body string) string {
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, httptest.NewRequest(method, "http://localhost/api/v1/"+url, strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		return w.Body.String()
	}
	var report struct {
		Current, Prior [3]int64
		Series         []interval
		Total, Matched int
	}
	s := req("POST", "analytics", `{"from":"2026-03-01","to":"2026-03-02","group":"party","side":1,"pick":"Магазин"}`)
	if json.Unmarshal([]byte(s), &report) != nil || report.Current != [3]int64{500, 600, -100} || report.Prior[1] != 150 || report.Series[1].Expense != 400 || report.Matched != 1 || report.Total != 600 {
		t.Fatal(s)
	}
	if !strings.Contains(req("GET", "operations?sort=4&desc=false&limit=1", ""), "Кафе") {
		t.Fatal("numeric sort")
	}
	req("PUT", "operations/2/edit", `{"description":"Обед","note":"Город"}`)
	if !strings.Contains(req("GET", "operations?q=город", ""), "Обед") {
		t.Fatal("snapshot not invalidated")
	}
}
