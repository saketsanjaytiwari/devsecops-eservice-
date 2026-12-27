package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const (
	maxChunkBytes = 10 << 20 // 10 MiB
	maxChunks     = 10000
)

var (
	db           *sql.DB
	uploadIDRE   = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,100}$`)
	chunkIndexRE = regexp.MustCompile(`^[0-9]{1,5}$`)
)

type jsonMessage struct {
	Message string `json:"message"`
}

func respond(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(jsonMessage{Message: message})
}

func cors(next http.Handler) http.Handler {
	allowedOrigin := os.Getenv("CORS_ORIGIN")
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:5500"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == allowedOrigin {
			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func safeFilename(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 255 || strings.ContainsAny(name, `/\`) {
		return "", errors.New("invalid filename")
	}
	name = filepath.Base(name)
	if name == "." || name == ".." {
		return "", errors.New("invalid filename")
	}
	return name, nil
}

func validUploadID(id string) bool {
	return uploadIDRE.MatchString(id)
}

func uploadChunk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxChunkBytes+(1<<20))
	if err := r.ParseMultipartForm(maxChunkBytes); err != nil { // #nosec G120 -- body is capped by MaxBytesReader above
		respond(w, http.StatusBadRequest, "Invalid or oversized multipart request")
		return
	}

	uploadID := r.FormValue("uploadId")
	filename, err := safeFilename(r.FormValue("filename"))
	if err != nil || !validUploadID(uploadID) {
		respond(w, http.StatusBadRequest, "Invalid upload ID or filename")
		return
	}
	chunkIndexText := r.FormValue("chunkIndex")
	if !chunkIndexRE.MatchString(chunkIndexText) {
		respond(w, http.StatusBadRequest, "Invalid chunk index")
		return
	}
	chunkIndex, _ := strconv.Atoi(chunkIndexText)
	totalChunks, err := strconv.Atoi(r.FormValue("totalChunks"))
	if err != nil || totalChunks < 1 || totalChunks > maxChunks || chunkIndex < 0 || chunkIndex >= totalChunks {
		respond(w, http.StatusBadRequest, "Invalid chunk count or index")
		return
	}

	// A completed upload is final: its ID cannot be reused to change the record.
	var status string
	err = db.QueryRow(`SELECT status FROM uploads WHERE upload_id = ?`, uploadID).Scan(&status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusInternalServerError, "Could not read upload status")
		return
	}
	if status == "completed" {
		respond(w, http.StatusConflict, "Upload is already completed")
		return
	}

	file, _, err := r.FormFile("chunk")
	if err != nil {
		respond(w, http.StatusBadRequest, "Chunk is missing")
		return
	}
	defer file.Close()

	if err := os.MkdirAll(filepath.Join("data", "chunks", uploadID), 0700); err != nil { // #nosec G703 -- path parts are validated by validUploadID and safeFilename
		respond(w, http.StatusInternalServerError, "Could not create upload directory")
		return
	}
	chunkPath := filepath.Join("data", "chunks", uploadID, fmt.Sprintf("%d.part", chunkIndex))
	tmpPath := chunkPath + ".tmp"
	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600) // #nosec G304 G703 -- path parts are validated by validUploadID and safeFilename
	if err != nil {
		respond(w, http.StatusInternalServerError, "Could not store chunk")
		return
	}
	written, copyErr := io.Copy(dst, io.LimitReader(file, maxChunkBytes+1))
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil || written > maxChunkBytes {
		_ = os.Remove(tmpPath) // #nosec G703 -- path parts are validated by validUploadID and safeFilename
		respond(w, http.StatusBadRequest, "Chunk could not be stored or exceeds 10 MiB")
		return
	}
	if err := os.Rename(tmpPath, chunkPath); err != nil { // #nosec G703 -- path parts are validated by validUploadID and safeFilename
		respond(w, http.StatusInternalServerError, "Could not finalise chunk")
		return
	}

	// Record a chunk only after its bytes have been written successfully.
	_, err = db.Exec(`INSERT INTO uploads (upload_id, filename, total_chunks, status)
		VALUES (?, ?, ?, 'uploading')
		ON DUPLICATE KEY UPDATE filename=VALUES(filename), total_chunks=VALUES(total_chunks)`,
		uploadID, filename, totalChunks)
	if err == nil {
		_, err = db.Exec(`INSERT IGNORE INTO uploaded_chunks (upload_id, chunk_index) VALUES (?, ?)`,
			uploadID, chunkIndex)
	}
	if err != nil {
		log.Printf("database write failed for upload %s: %v", uploadID, err) // #nosec G706 -- only a validated upload ID or the server port and errors are logged
		respond(w, http.StatusInternalServerError, "Could not update upload status")
		return
	}
	respond(w, http.StatusOK, "Chunk stored")
}

func uploadStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respond(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	id := r.URL.Query().Get("uploadId")
	if !validUploadID(id) {
		respond(w, http.StatusBadRequest, "Invalid upload ID")
		return
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM uploaded_chunks WHERE upload_id = ?`, id).Scan(&count); err != nil {
		respond(w, http.StatusInternalServerError, "Could not read upload status")
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = fmt.Fprint(w, count)
}

func mergeFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, "POST required")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)         // a merge request carries only short fields
	if err := r.ParseMultipartForm(10 << 20); err != nil { // #nosec G120 -- body is capped on the line above
		respond(w, http.StatusBadRequest, "Invalid form")
		return
	}

	id := r.FormValue("uploadId")
	filename, err := safeFilename(r.FormValue("filename"))
	total, parseErr := strconv.Atoi(r.FormValue("totalChunks"))

	if err != nil || !validUploadID(id) || parseErr != nil || total < 1 || total > maxChunks {
		respond(w, http.StatusBadRequest, "Invalid merge request")
		return
	}

	var storedTotal int
	if err := db.QueryRow(`SELECT total_chunks FROM uploads WHERE upload_id = ?`, id).Scan(&storedTotal); err != nil || storedTotal != total {
		respond(w, http.StatusBadRequest, "Upload metadata does not match")
		return
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM uploaded_chunks WHERE upload_id = ?`, id).Scan(&count); err != nil || count != total {
		respond(w, http.StatusConflict, "Not all chunks have been uploaded")
		return
	}

	if err := os.MkdirAll(filepath.Join("data", "uploads"), 0700); err != nil {
		respond(w, http.StatusInternalServerError, "Could not create storage directory")
		return
	}

	finalPath := filepath.Join("data", "uploads", id+"_"+filename)
	tmpPath := finalPath + ".tmp"

	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600) // #nosec G304 G703 -- path parts are validated by validUploadID and safeFilename
	if err != nil {
		respond(w, http.StatusInternalServerError, "Could not create output file")
		return
	}

	for i := 0; i < total; i++ {
		partPath := filepath.Join("data", "chunks", id, fmt.Sprintf("%d.part", i))
		part, openErr := os.Open(partPath) // #nosec G304 G703 -- path parts are validated by validUploadID and safeFilename
		if openErr != nil {
			_ = out.Close()
			_ = os.Remove(tmpPath) // #nosec G703 -- path parts are validated by validUploadID and safeFilename
			respond(w, http.StatusConflict, "A required chunk is missing")
			return
		}

		_, copyErr := io.Copy(out, part)
		_ = part.Close()
		if copyErr != nil {
			_ = out.Close()
			_ = os.Remove(tmpPath) // #nosec G703 -- path parts are validated by validUploadID and safeFilename
			respond(w, http.StatusInternalServerError, "Could not merge file")
			return
		}
	}

	if err := out.Close(); err != nil {
		_ = os.Remove(tmpPath) // #nosec G703 -- path parts are validated by validUploadID and safeFilename
		respond(w, http.StatusInternalServerError, "Could not finalise file")
		return
	}

	if err := os.Rename(tmpPath, finalPath); err != nil { // #nosec G703 -- path parts are validated by validUploadID and safeFilename
		respond(w, http.StatusInternalServerError, "Could not finalise file")
		return
	}

	_, err = db.Exec(`UPDATE uploads SET status='completed' WHERE upload_id=?`, id)
	if err != nil {
		respond(w, http.StatusInternalServerError, "File stored but status update failed")
		return
	}

	_ = os.RemoveAll(filepath.Join("data", "chunks", id)) // #nosec G703 -- path parts are validated by validUploadID and safeFilename
	respond(w, http.StatusOK, "File merged successfully")
}

func downloadFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respond(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	id := r.URL.Query().Get("uploadId")
	if !validUploadID(id) {
		respond(w, http.StatusBadRequest, "Invalid upload ID")
		return
	}
	var filename string
	if err := db.QueryRow(`SELECT filename FROM uploads WHERE upload_id=? AND status='completed'`, id).Scan(&filename); err != nil {
		respond(w, http.StatusNotFound, "Completed file not found")
		return
	}
	path := filepath.Join("data", "uploads", id+"_"+filename)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	http.ServeFile(w, r, path) // #nosec G703 -- path parts are validated by validUploadID and safeFilename
}

func main() {
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		log.Fatal("DATABASE_DSN is required; see .env.example")
	}
	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.Ping(); err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer db.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/upload-chunk", uploadChunk)
	mux.HandleFunc("/upload-status", uploadStatus)
	mux.HandleFunc("/merge-file", mergeFile)
	mux.HandleFunc("/download", downloadFile)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           cors(rateLimit(newLimiter(10, 30), mux)),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("API listening on :%s", port) // #nosec G706 -- only a validated upload ID or the server port and errors are logged
	log.Fatal(server.ListenAndServe())
}
