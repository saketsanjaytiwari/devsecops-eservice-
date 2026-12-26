package main

import (
	"bytes"
	"database/sql"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func form(t *testing.T, fields map[string]string, chunk []byte) (io.Reader, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if chunk != nil {
		part, err := w.CreateFormFile("chunk", "chunk")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, w.FormDataContentType()
}

// TestUploadFlow runs against a real MySQL database and is skipped without TEST_DSN.
func TestUploadFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if dsn == "" {
		t.Skip("TEST_DSN not set")
	}
	schema, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range strings.Split(string(schema), ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" || strings.HasPrefix(stmt, "CREATE DATABASE") || strings.HasPrefix(stmt, "USE ") {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()

	id := "it_" + time.Now().Format("20060102150405.000000")
	id = strings.ReplaceAll(id, ".", "_")

	send := func(handler http.HandlerFunc, fields map[string]string, chunk []byte) int {
		body, contentType := form(t, fields, chunk)
		req := httptest.NewRequest(http.MethodPost, "/", body)
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec.Code
	}
	chunkFields := func(index string) map[string]string {
		return map[string]string{"uploadId": id, "filename": "report.txt", "chunkIndex": index, "totalChunks": "2"}
	}
	merge := map[string]string{"uploadId": id, "filename": "report.txt", "totalChunks": "2"}

	if code := send(uploadChunk, chunkFields("0"), []byte("hello ")); code != http.StatusOK {
		t.Fatalf("first chunk: got %d", code)
	}
	if code := send(mergeFile, merge, nil); code != http.StatusConflict {
		t.Fatalf("merge with a missing chunk: got %d, want 409", code)
	}
	if code := send(uploadChunk, chunkFields("1"), []byte("world")); code != http.StatusOK {
		t.Fatalf("second chunk: got %d", code)
	}
	if code := send(mergeFile, merge, nil); code != http.StatusOK {
		t.Fatalf("merge: got %d", code)
	}

	rec := httptest.NewRecorder()
	downloadFile(rec, httptest.NewRequest(http.MethodGet, "/download?uploadId="+url.QueryEscape(id), nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "hello world" {
		t.Fatalf("download: got %d %q", rec.Code, rec.Body.String())
	}

	if code := send(uploadChunk, chunkFields("0"), []byte("changed")); code != http.StatusConflict {
		t.Fatalf("chunk after completion: got %d, want 409", code)
	}
}
