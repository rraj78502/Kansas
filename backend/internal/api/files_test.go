package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestFileStore(t *testing.T) {
	st := testDB(t)
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(context.Background(), "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	oldChunk, oldReserve := fileChunkSize, fileReserve
	fileChunkSize, fileReserve = 4, 0
	defer func() { fileChunkSize, fileReserve = oldChunk, oldReserve }()

	dir := t.TempDir()
	s := New(st, Config{FilesDir: dir}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}

	put := func(id string, offset int, body []byte, headers bool) (int, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest("PUT", srv.URL+"/api/admin/files/uploads/"+id+"?offset="+strconv.Itoa(offset), bytes.NewReader(body))
		if headers {
			req.Header.Set("Content-Type", "application/octet-stream")
			req.Header.Set("X-Requested-With", "kansas-admin")
		}
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		json.NewDecoder(res.Body).Decode(&out) //nolint:errcheck
		return res.StatusCode, out
	}

	if code, _ := c.call("GET", "/api/admin/files", ""); code != 401 {
		t.Fatalf("list without login: %d", code)
	}
	if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatal("login")
	}

	// Start: a 10-byte file with a name that tries to escape the folder
	if code, _ := c.call("POST", "/api/admin/files/uploads", `{"name":"x","size":0}`); code != 400 {
		t.Fatalf("empty file: %d", code)
	}
	code, out := c.call("POST", "/api/admin/files/uploads", `{"name":"../../etc/<b>notes</b>.jsonl","size":10}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, out)
	}
	f := out["file"].(map[string]any)
	id := f["id"].(string)
	// Only the last path part survives, with no slashes left in it.
	if name := f["name"].(string); name != "b>.jsonl" {
		t.Fatalf("name not cleaned: %q", name)
	}

	// A chunk without the custom header is refused (cross-site protection)
	if code, _ := put(id, 0, []byte("0123"), false); code != 415 {
		t.Fatalf("chunk without header: %d", code)
	}
	if code, _ := put(id, 0, []byte("0123"), true); code != 200 {
		t.Fatalf("chunk 1: %d", code)
	}
	// Repeating a chunk (lost response) is a conflict that reports the offset
	code, out = put(id, 0, []byte("0123"), true)
	if code != 409 || out["file"].(map[string]any)["received"].(float64) != 4 {
		t.Fatalf("repeat chunk: %d %v", code, out)
	}
	if code, _ := put(id, 4, []byte("45"), true); code != 400 {
		t.Fatalf("short chunk: %d", code)
	}
	if code, _ := c.call("GET", "/api/admin/files/"+id, ""); code != 404 {
		t.Fatalf("download before complete: %d", code)
	}
	if code, _ := put(id, 4, []byte("4567"), true); code != 200 {
		t.Fatalf("chunk 2: %d", code)
	}
	code, out = put(id, 8, []byte("89"), true)
	if code != 200 || out["file"].(map[string]any)["complete"] != true {
		t.Fatalf("last chunk: %d %v", code, out)
	}

	// Download: exact bytes, as an attachment, with a resumable range
	req, _ := http.NewRequest("GET", srv.URL+"/api/admin/files/"+id, nil)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || string(body) != "0123456789" || res.Header.Get("Content-Type") != "application/octet-stream" ||
		res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Content-Disposition")[:11] != "attachment;" {
		t.Fatalf("download: %d %q %v", res.StatusCode, body, res.Header)
	}
	req.Header.Set("Range", "bytes=5-")
	res, _ = c.http.Do(req)
	body, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 206 || string(body) != "56789" {
		t.Fatalf("range: %d %q", res.StatusCode, body)
	}

	// Listing
	code, out = c.call("GET", "/api/admin/files", "")
	if code != 200 || len(out["items"].([]any)) != 1 || out["usedBytes"].(float64) != 10 {
		t.Fatalf("list: %d %v", code, out)
	}

	// Not enough space
	fileReserve = 1 << 62
	if code, _ := c.call("POST", "/api/admin/files/uploads", `{"name":"big.bin","size":5}`); code != 507 {
		t.Fatalf("no space: %d", code)
	}
	fileReserve = 0

	// Stale unfinished uploads are cleaned up; finished files stay
	code, out = c.call("POST", "/api/admin/files/uploads", `{"name":"half.bin","size":8}`)
	half := out["file"].(map[string]any)["id"].(string)
	put(half, 0, []byte("abcd"), true)
	meta, _ := s.readFileMeta(half)
	meta.UpdatedAt = time.Now().Add(-100 * time.Hour)
	if err := s.writeFileMeta(meta); err != nil {
		t.Fatal(err)
	}
	s.cleanStaleUploads()
	if _, err := os.Stat(filepath.Join(dir, half+".part")); !os.IsNotExist(err) {
		t.Fatalf("stale upload kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, id)); err != nil {
		t.Fatalf("finished file removed: %v", err)
	}

	// Delete
	if code, _ := c.call("DELETE", "/api/admin/files/"+id, ""); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("files left after delete: %v", entries)
	}
	if code, _ := c.call("DELETE", "/api/admin/files/"+id, ""); code != 404 {
		t.Fatalf("delete twice: %d", code)
	}
	if code, _ := c.call("GET", "/api/admin/files/..%2f..%2fetc%2fpasswd", ""); code != 404 {
		t.Fatalf("path traversal: %d", code)
	}
}
