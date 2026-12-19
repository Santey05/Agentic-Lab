package main

import (
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestSpeed22(t *testing.T) {
	a := openStore(t.TempDir())
	defer a.db.Close()
	_, e := a.db.Exec(`INSERT INTO imports(id,opening) VALUES(1,0);
 WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<10000)
 INSERT INTO operations(import_id,source_sequence,transaction_date,processed,source_description,amount_kopecks,page_number)
 SELECT 1,i,date('2026-01-01','+'||(i%180)||' days'),'2026-06-30','Тестовая покупка в магазине номер '||i,CASE WHEN i%5=0 THEN 50000 ELSE -1000 END,1 FROM n`)
	must(e)
	for _, url := range []string{"operations?limit=50", "operations?sort=4&limit=50", "operations?sort=1&limit=50", "operations?sort=2&limit=50", "analytics"} {
		var times []int
		for i := 0; i < 6; i++ {
			req := httptest.NewRequest("GET", "http://localhost/api/v1/"+url, nil)
			if url == "analytics" {
				req = httptest.NewRequest("POST", "http://localhost/api/v1/analytics", strings.NewReader(`{"from":"2026-01-01","to":"2026-06-30","side":1}`))
			}
			w := httptest.NewRecorder()
			now := time.Now()
			a.handler().ServeHTTP(w, req)
			elapsed := int(time.Since(now).Microseconds())
			if w.Code != 200 {
				t.Fatal(w.Code)
			}
			if i == 0 {
				t.Log(url, "first us", elapsed, "bytes", w.Body.Len())
			} else {
				times = append(times, elapsed)
			}
		}
		sort.Ints(times)
		t.Log("median us", times[2])
	}
}
