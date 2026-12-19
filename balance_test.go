package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestRunningBalance(t *testing.T) {
	a := openStore(t.TempDir())
	defer a.db.Close()
	_, e := a.db.Exec(`INSERT INTO imports(id,opening) VALUES(1,1000),(2,200);
 INSERT INTO operations(import_id,source_sequence,transaction_date,amount_kopecks,processed,source_description,page_number) VALUES
 (1,1,'2026-03-03',-50,'','a',1),(1,2,'2026-03-03',250,'','b',1),(1,3,'2026-03-01',-100,'','c',1),
 (2,1,'2026-03-01',100,'','d',1),(2,2,'2026-03-03',-20,'','e',1);`)
	must(e)
	for query, count := range map[string]int{"all=1": 5, "direction=debit&from=2026-03-03": 2, "limit=1&page=2": 1} {
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/api/v1/operations?"+query, nil))
		var data struct {
			Items []struct {
				ID      int
				Balance int64 `json:"running_balance"`
				Source  struct {
					Balance *int64 `json:"balance_kopecks"`
				}
			}
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data.Items) != count {
			t.Fatal(query, w.Code)
		}
		for _, o := range data.Items {
			if o.Source.Balance != nil || o.Balance != []int64{0, 1100, 1150, 900, 300, 280}[o.ID] {
				t.Fatal(o)
			}
		}
	}
}
