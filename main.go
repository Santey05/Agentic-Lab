package main

import (
	"agentic-lab/internal/vtb"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed schema.sql
var schema string

type app struct {
	mu       sync.Mutex
	snapshot []ledgerRow
	db       *sql.DB
	dir      string
	max      int64
}
type object = map[string]any

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func openStore(dir string) *app {
	must(os.MkdirAll(dir, 0700))
	db, e := sql.Open("sqlite", filepath.Join(dir, "statements.db"))
	must(e)
	db.SetMaxOpenConns(1)
	_, e = db.Exec(schema)
	must(e)
	a := &app{db: db, dir: dir, max: 32 << 20}
	if s := os.Getenv("MAX_PDF_BYTES"); s != "" {
		a.max, e = strconv.ParseInt(s, 10, 64)
		must(e)
		if a.max <= 0 {
			panic("MAX_PDF_BYTES")
		}
	}
	rows, e := db.Query("SELECT import_id FROM file_deletion_queue")
	must(e)
	var ids []int64
	for rows.Next() {
		var id int64
		must(rows.Scan(&id))
		ids = append(ids, id)
	}
	must(rows.Err())
	must(rows.Close())
	for _, id := range ids {
		a.cleanup(id)
	}
	seedCategories(a.db)
	a.backfill()
	return a
}
func main() {
	a := openStore("data")
	defer a.db.Close()
	a.ledger()
	addr := "127.0.0.1:8080"
	if os.Getenv("CONTAINER") == "1" {
		addr = ":8080"
	}
	srv := http.Server{Addr: addr, Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 90 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
func reply(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	if status != 204 {
		json.NewEncoder(w).Encode(v)
	}
}
func fail(w http.ResponseWriter, status int, code, msg string) {
	reply(w, status, object{"error": object{"code": code, "message": msg}})
}
func (a *app) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/profile", func(w http.ResponseWriter, r *http.Request) {
		name, _ := os.ReadFile(filepath.Join(a.dir, "profile.txt"))
		reply(w, 200, object{"name": strings.TrimSpace(string(name))})
	})
	m.HandleFunc("POST /api/v1/imports", a.upload)
	m.HandleFunc("POST /api/v1/analytics", a.analytics)
	m.HandleFunc("GET /api/v1/operations", a.operations)
	m.HandleFunc("GET /api/v1/imports", a.imports)
	m.HandleFunc("GET /api/v1/imports/{id}", a.imports)
	m.HandleFunc("GET /api/v1/imports/{id}/operations", a.operations)
	m.HandleFunc("GET /api/v1/imports/{id}/pdf", a.pdf)
	m.HandleFunc("DELETE /api/v1/imports/{id}", a.remove)
	m.HandleFunc("GET /api/v1/categories", a.categories)
	m.HandleFunc("POST /api/v1/categories", a.categories)
	m.HandleFunc("PATCH /api/v1/categories/{id}", a.categories)
	m.HandleFunc("DELETE /api/v1/categories/{id}", a.categories)
	m.HandleFunc("PUT /api/v1/operations/{id}/edit", a.edit)
	m.Handle("GET /", http.FileServer(http.Dir("web/dist")))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json")
		}
		defer func() {
			if recover() != nil {
				fail(w, 500, "storage", "Не удалось обработать запрос. Проверьте локальное хранилище.")
			}
		}()
		host := strings.Split(r.Host, ":")[0]
		if host != "localhost" && host != "127.0.0.1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			fail(w, 403, "origin", "Доступ только с этого устройства.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.URL.Path != "/api/v1/analytics" {
			defer a.invalidate()
		}
		m.ServeHTTP(w, r)
	})
}
func (a *app) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, a.max+(1<<20))
	mr, e := r.MultipartReader()
	bad := func() {
		fail(w, 422, "unsupported", "Выберите текстовую PDF-выписку ВТБ в поддерживаемом формате.")
	}
	if e != nil {
		bad()
		return
	}
	part, e := mr.NextPart()
	if e != nil || part.FormName() != "file" || !strings.EqualFold(filepath.Ext(part.FileName()), ".pdf") {
		bad()
		return
	}
	f, e := os.CreateTemp(a.dir, "upload-*")
	must(e)
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	size, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(part, a.max+1))
	if size > a.max {
		fail(w, 413, "size", fmt.Sprintf("Файл превышает лимит в %d байт.", a.max))
		return
	}
	if e != nil {
		bad()
		return
	}
	must(f.Close())
	hash := fmt.Sprintf("%x", h.Sum(nil))
	var id int64
	duplicate := func() bool {
		e := a.db.QueryRow("SELECT id FROM imports WHERE sha256=?", hash).Scan(&id)
		if e == sql.ErrNoRows {
			return false
		}
		must(e)
		reply(w, 409, object{"error": object{"code": "duplicate_import", "message": "Эта выписка уже загружена.", "import_id": id}})
		return true
	}
	if duplicate() {
		return
	}
	s, e := vtb.Parse(f.Name())
	switch e {
	case nil:
	case vtb.ErrNoText:
		fail(w, 422, "no_text", "В PDF нет текстового слоя. Сканы не поддерживаются.")
		return
	case vtb.ErrInvalidPDF:
		fail(w, 422, "invalid_pdf", "Не удалось прочитать PDF. Проверьте целостность файла.")
		return
	default:
		bad()
		return
	}
	status := "matched"
	if !s.Reconciled {
		status = "mismatch"
	}
	name := filepath.Base(f.Name()) + ".pdf"
	tx, e := a.db.Begin()
	must(e)
	defer tx.Rollback()
	result, e := tx.Exec("INSERT INTO imports(filename,path,sha256,size,parser_version,start,end,opening,closing,diff,status) VALUES(?,?,?,?,?,?,?,?,?,?,?)", part.FileName(), name, hash, size, "2", s.Period[0], s.Period[1], s.OpeningBalanceKopecks, s.ClosingBalanceKopecks, s.DiffKopecks, status)
	if e != nil {
		tx.Rollback()
		if duplicate() {
			return
		}
		must(e)
	}
	id, e = result.LastInsertId()
	must(e)
	saveAccount(tx, id, s)
	stmt, e := tx.Prepare("INSERT INTO operations(import_id,source_sequence,transaction_date,processed,source_description,amount_kopecks,balance_kopecks,page_number) VALUES(?,?,?,?,?,?,?,?)")
	must(e)
	defer stmt.Close()
	for _, o := range s.Operations {
		row, e := stmt.Exec(id, o.SourceSequence, o.Date.Format(time.DateOnly), o.Processed.Format(time.DateOnly), o.SourceDescription, o.AmountKopecks, o.BalanceKopecks, o.PageNumber)
		must(e)
		opID, e := row.LastInsertId()
		must(e)
		suggest(tx, opID, o.SourceDescription, o.AmountKopecks)
	}
	path := filepath.Join(a.dir, name)
	must(os.Rename(f.Name(), path))
	if e = tx.Commit(); e != nil {
		os.Remove(path)
		must(e)
	}
	reply(w, 201, object{"id": id, "count": len(s.Operations), "status": status, "diff": s.DiffKopecks})
}
func (a *app) pdf(w http.ResponseWriter, r *http.Request) {
	var path string
	if a.db.QueryRow("SELECT path FROM imports WHERE id=?", r.PathValue("id")).Scan(&path) != nil {
		missing(w)
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename=statement.pdf")
	w.Header().Set("Content-Type", "application/pdf")
	http.ServeFile(w, r, filepath.Join(a.dir, path))
}
func (a *app) cleanup(id int64) bool {
	var path string
	e := a.db.QueryRow("SELECT path FROM file_deletion_queue WHERE import_id=?", id).Scan(&path)
	if e == sql.ErrNoRows {
		return true
	}
	must(e)
	if e = os.Remove(filepath.Join(a.dir, path)); e != nil && !errors.Is(e, os.ErrNotExist) {
		return false
	}
	_, e = a.db.Exec("DELETE FROM file_deletion_queue WHERE import_id=?", id)
	must(e)
	return true
}
func (a *app) remove(w http.ResponseWriter, r *http.Request) {
	id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil {
		missing(w)
		return
	}
	tx, e := a.db.Begin()
	must(e)
	defer tx.Rollback()
	_, e = tx.Exec("INSERT INTO file_deletion_queue(import_id,path) SELECT id,path FROM imports WHERE id=?", id)
	must(e)
	_, e = tx.Exec("DELETE FROM imports WHERE id=?", id)
	must(e)
	must(tx.Commit())
	if !a.cleanup(id) {
		reply(w, 202, object{"cleanup_pending": true})
		return
	}
	reply(w, 204, nil)
}
