package main

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(end string) string {
	var pages [2]string
	for i := range pages {
		var buf strings.Builder
		cell := func(x, y int, s string) {
			fmt.Fprintf(&buf, "BT /F 8 Tf 1 0 0 1 %d %d Tm <", x, y)
			for _, r := range s {
				fmt.Fprintf(&buf, "%04X", r)
			}
			buf.WriteString("> Tj ET\n")
		}
		row := func(y int, values ...string) {
			for j, s := range values {
				cell(30+j*75, y, s)
			}
		}
		if i == 0 {
			row(800, "Счёт", strings.Repeat("1", 20))
			row(780, "Период", "01.03.2026 - 31.03.2026")
			row(750, "На начало", "0 RUB", "Поступления", "5000.00 RUB")
			row(730, "На конец", end, "Расходы", "450.25 RUB")
		}
		row(700, "Приход", "Расход")
		op := func(y int, day, amount, in, out string) { row(y, day, day, amount, in, out) }
		if i == 0 {
			op(650, "01.03.2026", "5000.00 RUB", "5000.00 RUB", "0 RUB")
			cell(400, 654, "Тестовое")
			cell(400, 646, "зачисление")
			op(610, "02.03.2026", "-450.25 RUB", "0 RUB", "-450.25 RUB")
			cell(400, 610, "Продукты")
		} else {
			op(650, "03.03.2026", "0 RUB", "0 RUB", "0 RUB")
			cell(400, 650, "Проверка карты")
		}
		if end != "" {
			pages[i] = buf.String()
		}
	}
	stream := func(s string) string { return fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(s), s) }
	page := func(i int) string {
		return fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F 5 0 R >> >> /Contents %d 0 R >>", i)
	}
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>", page(6), page(7), "<< /Type /Font /Subtype /Type0 /BaseFont /Test /Encoding /UniGB-UCS2-H >>", stream(pages[0]), stream(pages[1])}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	index := "xref\n0 8\n0000000000 65535 f \n"
	for i, o := range objects {
		index += fmt.Sprintf("%010d 00000 n \n", b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	fmt.Fprintf(&b, "%strailer\n<< /Size 8 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", index, b.Len())
	return b.String()
}
func TestWorkflow(t *testing.T) {
	dir := t.TempDir()
	a := openStore(dir)
	defer func() { a.db.Close() }()
	request := func(method, url, body string, status int, contains ...string) {
		t.Helper()
		var b bytes.Buffer
		mime := "application/json"
		if url == "imports" && method == "POST" {
			writer := multipart.NewWriter(&b)
			part, e := writer.CreateFormFile("file", "example.pdf")
			must(e)
			_, e = part.Write([]byte(body))
			must(e)
			must(writer.Close())
			mime = writer.FormDataContentType()
		} else {
			b.WriteString(body)
		}
		r := httptest.NewRequest(method, "http://localhost/api/v1/"+url, &b)
		r.Header.Set("Content-Type", mime)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body.String())
		}
		for _, str := range contains {
			if !strings.Contains(w.Body.String(), str) {
				t.Fatalf("%s missing %s: %s", url, str, w.Body.String())
			}
		}
	}
	pdf := fixture("4549.75 RUB")
	a.max = 64
	request("POST", "imports", pdf, 413, "size")
	a.max = 32 << 20
	request("POST", "imports", strings.Replace(pdf, "041F044004380445043E0434", "041004100410041004100410", 1), 422, "unsupported")
	request("POST", "imports", "broken", 422, "invalid_pdf")
	request("POST", "imports", fixture(""), 422, "no_text")
	request("GET", "imports", "", 200, `"total":0`)
	request("POST", "imports", pdf, 201, "matched", `"count":3`)
	request("POST", "imports", pdf, 409, "duplicate_import")
	request("GET", "imports/1/pdf", "", 200, pdf)
	ops := "imports/1/operations?"
	request("GET", ops+"direction=zero&category_id=uncategorized", "", 200, `"page_number":2`, `"total":1`)
	request("GET", ops+"direction=credit", "", 200, "Тестовое зачисление")
	request("POST", "categories", `{"name":"Еда"}`, 201)
	request("POST", "categories", `{"name":"ЕДА "}`, 409)
	var food int
	must(a.db.QueryRow("SELECT id FROM categories WHERE normalized='еда'").Scan(&food))
	request("GET", ops+"direction=debit", "", 200, `"automatic":true`)
	request("PUT", "operations/2/edit", fmt.Sprintf(`{"description":"Магазин","category_id":%d,"note":"Тест"}`, food), 200)
	must(a.db.Close())
	a = openStore(dir)
	request("GET", ops+"q=МАГАЗИН&direction=debit&category_id="+fmt.Sprint(food)+"&from=2026-03-02&to=2026-03-02", "", 200, "Продукты", "Тест", "-45025", `"total":1`)
	request("GET", ops+"q=450,25&direction=credit", "", 200, `"total":0`)
	request("GET", ops+"q=450,25", "", 200, `"total":1`)
	request("GET", "imports/1", "", 200, `"status":"matched"`, `"closing":454975`)
	request("PATCH", "categories/"+fmt.Sprint(food), `{"name":"Обеды"}`, 200)
	request("DELETE", "categories/"+fmt.Sprint(food), "", 204)
	request("GET", ops+"category_id=uncategorized", "", 200, `"total":3`)
	request("POST", "imports", fixture("4000 RUB"), 201, "mismatch")
	request("DELETE", "imports/2", "", 204)
	request("GET", "imports/2/pdf", "", 404)
	files, e := filepath.Glob(filepath.Join(dir, "upload-*"))
	must(e)
	if len(files) != 1 {
		t.Fatal("unexpected PDF or temporary file")
	}
	var path string
	must(a.db.QueryRow("SELECT path FROM imports WHERE id=1").Scan(&path))
	path = filepath.Join(dir, path)
	must(os.Remove(path))
	must(os.Mkdir(path, 0700))
	block := filepath.Join(path, "busy")
	must(os.WriteFile(block, nil, 0600))
	request("DELETE", "imports/1", "", 202, "cleanup_pending")
	must(os.Remove(block))
	must(a.db.Close())
	a = openStore(dir)
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("cleanup failed")
	}
	for _, table := range []string{"operations", "operation_edits", "imports", "file_deletion_queue"} {
		var n int
		must(a.db.QueryRow("SELECT count(*) FROM " + table).Scan(&n))
		if n != 0 {
			t.Fatal(table)
		}
	}
}
