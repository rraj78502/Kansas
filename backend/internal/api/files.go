package api

// Admin file store: any file, any size the disk allows, private to admins.
//
// Cloudflare's free plan refuses request bodies over 100 MB, so the browser
// sends a file in chunks: POST /files/uploads starts an upload, each PUT
// appends one chunk at the offset the server expects, and the file becomes
// downloadable once every byte has arrived. An interrupted upload resumes
// from the server's offset. Each file is two entries in FilesDir:
//
//	<id>       the bytes (<id>.part while uploading)
//	<id>.json  its metadata
//
// Downloads are always attachments with a generic type, so an uploaded HTML
// or SVG file can never run on the site.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Variables, not constants, so tests can use small values.
var (
	// fileChunkSize is what the browser sends per request: well under
	// Cloudflare's 100 MB request limit, and small enough to retry cheaply.
	fileChunkSize int64 = 16 << 20
	// fileReserve is disk space uploads must always leave free, so the
	// database and website keep working.
	fileReserve int64 = 5 << 30
	// staleUploadAge is when an unfinished upload is deleted.
	staleUploadAge = 72 * time.Hour
)

var fileIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

type storedFile struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	Received   int64     `json:"received"`
	Complete   bool      `json:"complete"`
	UploadedBy string    `json:"uploadedBy"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// fileLocks serialises work on one file (two tabs resuming the same upload).
var fileLocks sync.Map

func lockFile(id string) func() {
	m, _ := fileLocks.LoadOrStore(id, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Server) filesRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/files", s.need("files.manage|ielts.manage|content.manage", s.listFiles))
	mux.HandleFunc("POST /api/admin/files/uploads", s.need("files.manage", s.startFileUpload))
	mux.HandleFunc("PUT /api/admin/files/uploads/{id}", drainBody(s.need("files.manage", s.putFileChunk)))
	mux.HandleFunc("GET /api/admin/files/{id}", s.need("files.manage|ielts.manage|content.manage", s.downloadFile))
	mux.HandleFunc("DELETE /api/admin/files/{id}", s.need("files.manage", s.deleteFile))
}

// drainBody reads what's left of a chunk before the response goes out, so
// an early refusal (signed out, wrong offset) reaches the browser as itself
// instead of a dropped connection.
func drainBody(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer io.Copy(io.Discard, io.LimitReader(r.Body, fileChunkSize+1)) //nolint:errcheck
		next(w, r)
	}
}

func (s *Server) filesReady(w http.ResponseWriter) bool {
	if s.cfg.FilesDir == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "File storage isn't set up on the server."})
		return false
	}
	return true
}

func (s *Server) filePath(id, suffix string) string { return filepath.Join(s.cfg.FilesDir, id+suffix) }

func (s *Server) readFileMeta(id string) (storedFile, error) {
	var f storedFile
	b, err := os.ReadFile(s.filePath(id, ".json"))
	if err != nil {
		return f, err
	}
	err = json.Unmarshal(b, &f)
	return f, err
}

// writeFileMeta replaces the metadata atomically.
func (s *Server) writeFileMeta(f storedFile) error {
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp := s.filePath(f.ID, ".json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath(f.ID, ".json"))
}

func (s *Server) allFiles() ([]storedFile, error) {
	entries, err := os.ReadDir(s.cfg.FilesDir)
	if err != nil {
		return nil, err
	}
	files := []storedFile{}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !fileIDRe.MatchString(id) {
			continue
		}
		if f, err := s.readFileMeta(id); err == nil {
			files = append(files, f)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].CreatedAt.After(files[j].CreatedAt) })
	return files, nil
}

// reservedBytes is what unfinished uploads will still write.
func reservedBytes(files []storedFile) int64 {
	var n int64
	for _, f := range files {
		if !f.Complete {
			n += f.Size - f.Received
		}
	}
	return n
}

func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	if !s.filesReady(w) {
		return
	}
	files, err := s.allFiles()
	if err != nil {
		s.serverError(w, "list files", err)
		return
	}
	free, err := diskFree(s.cfg.FilesDir)
	if err != nil {
		s.serverError(w, "disk free", err)
		return
	}
	var used int64
	for _, f := range files {
		used += f.Received
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":     files,
		"usedBytes": used,
		"freeBytes": free,
		// Largest new file that would still leave the reserve free.
		"maxBytes":  max(0, free-fileReserve-reservedBytes(files)),
		"chunkSize": fileChunkSize,
	})
}

// cleanFileName keeps a display name safe for headers and the file list.
func cleanFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' || r == '/' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	for utf8.RuneCountInString(name) > 200 {
		ext := filepath.Ext(name)
		runes := []rune(strings.TrimSuffix(name, ext))
		if len(ext) > 20 || len(runes) == 0 {
			name = string([]rune(name)[:200])
			break
		}
		name = string(runes[:len(runes)-1]) + ext
	}
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	return name
}

func (s *Server) startFileUpload(w http.ResponseWriter, r *http.Request) {
	if !s.filesReady(w) {
		return
	}
	var req struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Size <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "That file is empty."})
		return
	}
	files, err := s.allFiles()
	if err != nil {
		s.serverError(w, "list files", err)
		return
	}
	free, err := diskFree(s.cfg.FilesDir)
	if err != nil {
		s.serverError(w, "disk free", err)
		return
	}
	if req.Size > free-fileReserve-reservedBytes(files) {
		writeJSON(w, http.StatusInsufficientStorage, map[string]string{
			"error": "Not enough space on the server for this file. Delete some files or add disk space.",
		})
		return
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		s.serverError(w, "file id", err)
		return
	}
	now := time.Now().UTC()
	f := storedFile{
		ID: hex.EncodeToString(buf), Name: cleanFileName(req.Name), Size: req.Size,
		UploadedBy: currentUser(r).Name, CreatedAt: now, UpdatedAt: now,
	}
	part, err := os.OpenFile(s.filePath(f.ID, ".part"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		s.serverError(w, "create file", err)
		return
	}
	part.Close()
	if err := s.writeFileMeta(f); err != nil {
		os.Remove(s.filePath(f.ID, ".part"))
		s.serverError(w, "save file info", err)
		return
	}
	s.log.Info("file upload started", "id", f.ID, "size", f.Size, "by", currentUser(r).ID)
	writeJSON(w, http.StatusCreated, map[string]any{"file": f, "chunkSize": fileChunkSize})
}

// putFileChunk appends the request body at ?offset=, which must equal the
// bytes already received. A mismatch returns 409 with the right offset, so
// the browser can carry on from there.
func (s *Server) putFileChunk(w http.ResponseWriter, r *http.Request) {
	if !s.filesReady(w) {
		return
	}
	id := r.PathValue("id")
	if !fileIDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing offset."})
		return
	}
	defer lockFile(id)()
	f, err := s.readFileMeta(id)
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This upload no longer exists. Start again."})
		return
	}
	if err != nil {
		s.serverError(w, "read file info", err)
		return
	}
	if f.Complete || offset != f.Received {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Upload is at a different point.", "file": f})
		return
	}
	want := min(fileChunkSize, f.Size-f.Received)
	if r.ContentLength >= 0 && r.ContentLength != want {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Wrong chunk size."})
		return
	}
	part, err := os.OpenFile(s.filePath(id, ".part"), os.O_WRONLY, 0o600)
	if err != nil {
		s.serverError(w, "open file", err)
		return
	}
	// Drop anything past the last confirmed byte (an earlier chunk that
	// failed half way), then write this chunk.
	if err := part.Truncate(f.Received); err != nil {
		part.Close()
		s.serverError(w, "truncate file", err)
		return
	}
	n, copyErr := io.Copy(io.NewOffsetWriter(part, f.Received), io.LimitReader(r.Body, want+1))
	syncErr := part.Sync()
	part.Close()
	if copyErr != nil || n != want {
		// Leave Received alone: the next attempt truncates and retries.
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "The chunk didn't arrive in full. Retrying should fix it.", "file": f})
		return
	}
	if syncErr != nil {
		s.serverError(w, "save chunk", syncErr)
		return
	}
	f.Received += n
	f.UpdatedAt = time.Now().UTC()
	if f.Received == f.Size {
		if err := os.Rename(s.filePath(id, ".part"), s.filePath(id, "")); err != nil {
			s.serverError(w, "finish file", err)
			return
		}
		f.Complete = true
		s.log.Info("file uploaded", "id", id, "size", f.Size, "by", currentUser(r).ID)
	}
	if err := s.writeFileMeta(f); err != nil {
		s.serverError(w, "save file info", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"file": f})
}

func (s *Server) downloadFile(w http.ResponseWriter, r *http.Request) {
	if !s.filesReady(w) {
		return
	}
	id := r.PathValue("id")
	if !fileIDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	f, err := s.readFileMeta(id)
	if err != nil || !f.Complete {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(s.filePath(id, ""))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, no-store")
	// ServeContent handles Range requests, so big downloads can resume.
	http.ServeContent(w, r, "", f.UpdatedAt, file)
}

func (s *Server) deleteFile(w http.ResponseWriter, r *http.Request) {
	if !s.filesReady(w) {
		return
	}
	id := r.PathValue("id")
	if !fileIDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	defer lockFile(id)()
	if _, err := s.readFileMeta(id); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found."})
		return
	}
	if err := s.removeStoredFile(id); err != nil {
		s.serverError(w, "delete file", err)
		return
	}
	s.log.Info("file deleted", "id", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) removeStoredFile(id string) error {
	for _, suffix := range []string{"", ".part"} {
		if err := os.Remove(s.filePath(id, suffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	err := os.Remove(s.filePath(id, ".json"))
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	fileLocks.Delete(id)
	return err
}

// cleanStaleUploads deletes unfinished uploads nobody has touched for staleUploadAge.
func (s *Server) cleanStaleUploads() {
	if s.cfg.FilesDir == "" {
		return
	}
	files, err := s.allFiles()
	if err != nil {
		s.log.Error("list files", "err", err)
		return
	}
	for _, f := range files {
		if f.Complete || time.Since(f.UpdatedAt) < staleUploadAge {
			continue
		}
		unlock := lockFile(f.ID)
		if err := s.removeStoredFile(f.ID); err != nil {
			s.log.Error("remove stale upload", "id", f.ID, "err", err)
		} else {
			s.log.Info("stale upload removed", "id", f.ID)
		}
		unlock()
	}
}

// RunFileJobs removes abandoned uploads every few hours until ctx ends.
func (s *Server) RunFileJobs(ctx context.Context) {
	s.cleanStaleUploads()
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.cleanStaleUploads()
		}
	}
}
