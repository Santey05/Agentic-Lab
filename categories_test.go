package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	for label, want := range map[string]string{"ОПЛАТА ПЯТЁРОЧКА №42": "Продукты", "AZS*test": "Автомобиль", "Кафе Уют": "Кафе и рестораны", "Оплата ЖКХ": "Дом и ЖКХ", "Одежда": "Одежда и обувь", "Wildberries": "Маркетплейсы", "просто перевод": "", "Кафе Аптека": "", "зарплата": ""} {
		if got := classify(label, -100); got != want {
			t.Errorf("%s: %s", label, got)
		}
	}
	if classify("Зачисление зарплаты", 100) != "Зарплата" {
		t.Fatal("salary")
	}
}

func TestSuggestionsOnUpgrade(t *testing.T) {
	dir := t.TempDir()
	a := openStore(dir)
	_, e := a.db.Exec(`DELETE FROM schema_migrations WHERE version=3;
 INSERT INTO imports(id,path,opening) VALUES(1,'old.pdf',0);
 INSERT INTO operations(id,import_id,transaction_date,processed,amount_kopecks,source_description,page_number,source_sequence)
 VALUES(1,1,'2026-03-01','2026-03-01',-100,'Аптека',1,1),(2,1,'2026-03-01','2026-03-01',-100,'Кафе',1,2);
 INSERT INTO operation_edits(operation_id,description,category_id,note) VALUES(2,'Перерыв',NULL,'');`)
	must(e)
	must(a.db.Close())
	a = openStore(dir)
	defer a.db.Close()
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/api/v1/operations?all=1", nil))
	if w.Code != 200 || strings.Count(w.Body.String(), `"automatic":true`) != 1 || !strings.Contains(w.Body.String(), `"category_id":null`) {
		t.Fatal(w.Code)
	}
}
