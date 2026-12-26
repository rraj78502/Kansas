package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSniffDocument(t *testing.T) {
	for _, c := range []struct {
		head string
		want string
	}{
		{"%PDF-1.7\n", "application/pdf"},
		{"\xFF\xD8\xFF\xE0", "image/jpeg"},
		{"\x89PNG\r\n\x1a\n", "image/png"},
		{"\x00\x00\x00\x18ftypheic", "image/heic"},
		{"<html><script>", ""},
		{"PK\x03\x04", ""},
	} {
		got, _ := sniffDocument([]byte(c.head))
		if got != c.want {
			t.Errorf("sniff %q = %q, want %q", c.head, got, c.want)
		}
	}
	if n := cleanDocName(`..\..\etc/passwd`); n != "passwd" {
		t.Errorf("cleanDocName = %q", n)
	}
}

// upload sends a multipart document upload.
func (c *client) upload(path, header string, typeID int64, name string, data []byte) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("typeId", fmt.Sprint(typeID)) //nolint:errcheck
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data) //nolint:errcheck
	mw.Close()
	req, _ := http.NewRequest("POST", c.base+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if header != "" {
		req.Header.Set("X-Requested-With", header)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	json.Unmarshal(raw, &out) //nolint:errcheck
	return res.StatusCode, out
}

func TestApplicationDocuments(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"Receptionist", "Counsellor", "Manager"} {
		r, err := st.GetRoleByName(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.CreateUser(ctx, strings.ToLower(role)+"@kansas.test", "Ram "+role, hash, r.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	docs := t.TempDir()
	mailer := &fakeMailer{}
	srv := httptest.NewServer(New(st, Config{UploadDir: t.TempDir(), DocsDir: docs, Mailer: mailer, PublicURL: "https://kansas.test"},
		slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	login := func(email string) *client {
		jar, _ := cookiejar.New(nil)
		c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
		if email != "" {
			if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"`+email+`","password":"correct horse battery"}`); code != 200 {
				t.Fatalf("login %s: %d", email, code)
			}
		}
		return c
	}
	pub, ac, rc, cc, mc := login(""), login("admin@kansas.test"), login("receptionist@kansas.test"), login("counsellor@kansas.test"), login("manager@kansas.test")

	pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000","country":"UK","course":"IT","visaType":"Student Visa","source":"contact"}`)
	_, list := ac.call("GET", "/api/admin/interests", "")
	iid := int64(list["items"].([]any)[0].(map[string]any)["id"].(float64))
	_, out := cc.call("POST", fmt.Sprintf("/api/admin/interests/%d/convert", iid), "{}")
	appID := int64(out["application"].(map[string]any)["id"].(float64))
	appPath := fmt.Sprintf("/api/admin/applications/%d", appID)

	// Checklists start switched off: nothing blocks.
	if code, out := cc.call("PATCH", appPath, `{"stage":"applied"}`); code != 200 {
		t.Fatalf("stage without checklist: %d %v", code, out)
	}
	cc.call("PATCH", appPath, `{"stage":"documents"}`)

	// Switch on the UK checklist (needs a source).
	_, cl := ac.call("GET", "/api/admin/document-checklists", "")
	var uk map[string]any
	for _, c := range cl["items"].([]any) {
		if c.(map[string]any)["country"] == "United Kingdom" {
			uk = c.(map[string]any)
		}
	}
	if uk == nil || len(uk["items"].([]any)) < 10 {
		t.Fatalf("seeded UK checklist: %v", uk)
	}
	uk["active"] = true
	body, _ := json.Marshal(uk)
	if code, out := cc.call("PUT", fmt.Sprintf("/api/admin/document-checklists/%d", int64(uk["id"].(float64))), string(body)); code != 403 {
		t.Fatalf("counsellor edits checklist: %d %v", code, out)
	}
	if code, out := ac.call("PUT", fmt.Sprintf("/api/admin/document-checklists/%d", int64(uk["id"].(float64))), string(body)); code != 200 {
		t.Fatalf("switch on: %d %v", code, out)
	}

	// Now the gate holds.
	code, out := cc.call("PATCH", appPath, `{"stage":"applied"}`)
	if code != 409 || len(out["missing"].([]any)) != 3 || out["canOverride"] != false {
		t.Fatalf("gate: %d %v", code, out)
	}
	if code, _ := cc.call("PATCH", appPath, `{"stage":"applied","override":true,"overrideReason":"Because"}`); code != 403 {
		t.Fatalf("counsellor override: %d", code)
	}
	if code, out := cc.call("PATCH", appPath, `{"stage":"withdrawn"}`); code != 200 {
		t.Fatalf("withdraw is never blocked: %d %v", code, out)
	}
	cc.call("PATCH", appPath, `{"stage":"documents"}`)

	// The panel lists the checklist.
	_, out = cc.call("GET", appPath+"/documents", "")
	items := out["documents"].(map[string]any)["items"].([]any)
	typeOf := map[string]int64{}
	for _, x := range items {
		m := x.(map[string]any)
		typeOf[m["key"].(string)] = int64(m["typeId"].(float64))
	}
	if typeOf["passport"] == 0 || typeOf["cas_coe"] == 0 {
		t.Fatalf("panel: %v", items)
	}

	// The student uploads.
	acct, _ := st.CreateStudentPassword(ctx, "sita@example.com", "Sita Rai", "+9779841000000", "x")
	st.CreateStudentSession(ctx, hashToken("tok-sita"), acct.ID, time.Now().Add(time.Hour)) //nolint:errcheck
	u, _ := url.Parse(srv.URL + "/api")
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(u, []*http.Cookie{{Name: studentCookie, Value: "tok-sita", Path: "/api"}})
	stu := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}

	pdf := []byte("%PDF-1.4\n" + strings.Repeat("x", 2000))
	if code, _ := stu.upload("/api/student/documents", "", typeOf["passport"], "passport.pdf", pdf); code != 415 {
		t.Fatalf("upload without header: %d", code)
	}
	if code, out := stu.upload("/api/student/documents", "kansas-student", typeOf["passport"], "evil.pdf", []byte("<html><script>alert(1)</script>")); code != 400 {
		t.Fatalf("html renamed to pdf: %d %v", code, out)
	}
	if code, out := stu.upload("/api/student/documents", "kansas-student", typeOf["passport"], "big.pdf", append([]byte("%PDF-"), make([]byte, maxDocBytes)...)); code != 400 {
		t.Fatalf("too big: %d %v", code, out)
	}
	code, out = stu.upload("/api/student/documents", "kansas-student", typeOf["passport"], `../../passport scan.pdf`, pdf)
	if code != 201 {
		t.Fatalf("upload: %d %v", code, out)
	}
	passID := int64(out["document"].(map[string]any)["id"].(float64))
	if out["document"].(map[string]any)["fileName"] != "passport scan.pdf" {
		t.Fatalf("file name: %v", out)
	}
	entries, _ := os.ReadDir(docs)
	if len(entries) != 1 || strings.Contains(entries[0].Name(), "passport") {
		t.Fatalf("stored files: %v", entries)
	}
	stu.upload("/api/student/documents", "kansas-student", typeOf["academics"], "transcript.jpg", []byte("\xFF\xD8\xFF\xE0rest"))

	// Staff see it waiting for review; the board counts it.
	_, out = cc.call("GET", "/api/admin/applications?board=1", "")
	dc := out["docs"].(map[string]any)[fmt.Sprint(appID)].(map[string]any)
	if dc["toReview"] != 2.0 || dc["done"] != 0.0 {
		t.Fatalf("doc counts: %v", dc)
	}
	if _, out := cc.call("GET", "/api/admin/applications?docs=review", ""); out["total"] != 1.0 {
		t.Fatalf("review filter: %v", out)
	}

	// Download: staff with documents.view, logged; receptionist refused.
	res, err := cc.http.Get(srv.URL + fmt.Sprintf("/api/admin/documents/%d", passID))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !bytes.Equal(got, pdf) || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") ||
		res.Header.Get("Content-Type") != "application/octet-stream" || res.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("download: %d %v", res.StatusCode, res.Header)
	}
	if code, _ := rc.call("GET", fmt.Sprintf("/api/admin/documents/%d", passID), ""); code != 403 {
		t.Fatalf("receptionist download: %d", code)
	}

	// Review: approve the passport, send the transcript back (reason required).
	if code, _ := cc.call("PUT", fmt.Sprintf("%s/documents/%d", appPath, typeOf["academics"]), `{"status":"rejected"}`); code != 400 {
		t.Fatalf("reject without reason: %d", code)
	}
	cc.call("PUT", fmt.Sprintf("%s/documents/%d", appPath, typeOf["passport"]), `{"status":"approved"}`)
	cc.call("PUT", fmt.Sprintf("%s/documents/%d", appPath, typeOf["academics"]), `{"status":"rejected","reason":"The +2 transcript is missing its second page."}`)

	// The student sees the reason and can't delete the approved passport.
	_, out = stu.call("GET", "/api/student/documents", "")
	sapp := out["applications"].([]any)[0].(map[string]any)
	for _, x := range sapp["items"].([]any) {
		m := x.(map[string]any)
		if m["typeId"] == float64(typeOf["academics"]) && (m["status"] != "rejected" || !strings.Contains(m["reason"].(string), "second page")) {
			t.Fatalf("student sees: %v", m)
		}
		if _, ok := m["reviewedBy"]; ok {
			t.Fatal("student sees reviewer")
		}
	}
	if code, _ := stu.call("DELETE", fmt.Sprintf("/api/student/documents/%d", passID), ""); code != 409 {
		t.Fatalf("delete approved: %d", code)
	}

	// Another student can't read it.
	other, _ := st.CreateStudentPassword(ctx, "hari@example.com", "Hari KC", "+9779800000001", "x")
	st.CreateStudentSession(ctx, hashToken("tok-hari"), other.ID, time.Now().Add(time.Hour)) //nolint:errcheck
	jar2, _ := cookiejar.New(nil)
	jar2.SetCookies(u, []*http.Cookie{{Name: studentCookie, Value: "tok-hari", Path: "/api"}})
	hari := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar2}}
	if code, _ := hari.call("GET", fmt.Sprintf("/api/student/documents/%d", passID), ""); code != 404 {
		t.Fatalf("other student download: %d", code)
	}
	if code, _ := hari.upload("/api/student/documents", "kansas-student", typeOf["passport"], "p.pdf", pdf); code != 409 {
		t.Fatalf("upload with no application: %d", code)
	}

	// Gate: English test still missing. Mark it not needed (reason required), then it moves on.
	if code, out := cc.call("PATCH", appPath, `{"stage":"applied"}`); code != 409 || len(out["missing"].([]any)) != 2 {
		t.Fatalf("gate after review: %d %v", code, out)
	}
	cc.call("PUT", fmt.Sprintf("%s/documents/%d", appPath, typeOf["english_test"]), `{"status":"not_needed","reason":"Medium of instruction letter accepted"}`)
	cc.call("PUT", fmt.Sprintf("%s/documents/%d", appPath, typeOf["academics"]), `{"status":"approved"}`)
	if code, out := cc.call("PATCH", appPath, `{"stage":"applied"}`); code != 200 {
		t.Fatalf("stage after documents: %d %v", code, out)
	}

	// Manager override, with a reason, is logged.
	code, out = mc.call("PATCH", appPath, `{"stage":"cas_coe"}`)
	if code != 409 || out["canOverride"] != true {
		t.Fatalf("manager gate: %d %v", code, out)
	}
	if code, _ := mc.call("PATCH", appPath, `{"stage":"cas_coe","override":true}`); code != 400 {
		t.Fatalf("override without reason: %d", code)
	}
	if code, out := mc.call("PATCH", appPath, `{"stage":"cas_coe","override":true,"overrideReason":"University confirmed by email; offer letter follows"}`); code != 200 {
		t.Fatalf("override: %d %v", code, out)
	}
	_, out = cc.call("GET", appPath, "")
	fields := []string{}
	for _, e := range out["events"].([]any) {
		fields = append(fields, e.(map[string]any)["field"].(string))
	}
	j := strings.Join(fields, "|")
	for _, f := range []string{"moved on without documents", "document: Passport", "document: Academic certificates and transcripts"} {
		if !strings.Contains(j, f) {
			t.Errorf("history lacks %q: %s", f, j)
		}
	}

	// Reminder email lists what's missing; the same day it isn't sent twice.
	s := New(st, Config{DocsDir: docs, Mailer: mailer, PublicURL: "https://kansas.test"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	before := mailer.count()
	s.documentReminders(ctx, time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)) // 09:45 in Nepal
	if mailer.count() <= before {
		t.Fatal("no reminder sent")
	}
	mailer.mu.Lock()
	var toStudent bool
	for _, m := range mailer.sent[before:] {
		if m.To[0] == "sita@example.com" && strings.Contains(m.Body, "CAS / CoE") && strings.Contains(m.Body, "/account/documents") {
			toStudent = true
		}
	}
	mailer.mu.Unlock()
	if !toStudent {
		t.Fatal("student reminder missing")
	}
	n := mailer.count()
	s.documentReminders(ctx, time.Date(2026, 12, 26, 20, 0, 0, 0, time.UTC))
	if mailer.count() != n {
		t.Fatal("reminded twice")
	}

	// The student deletes a file staff haven't approved; delete person removes the rest from disk.
	cc.call("PUT", fmt.Sprintf("%s/documents/%d", appPath, typeOf["academics"]), `{"status":"uploaded"}`)
	_, out = stu.call("GET", "/api/student/documents", "")
	var transcriptID int64
	for _, x := range out["applications"].([]any)[0].(map[string]any)["items"].([]any) {
		m := x.(map[string]any)
		if m["typeId"] == float64(typeOf["academics"]) {
			transcriptID = int64(m["files"].([]any)[0].(map[string]any)["id"].(float64))
		}
	}
	if code, _ := stu.call("DELETE", fmt.Sprintf("/api/student/documents/%d", transcriptID), ""); code != 200 {
		t.Fatalf("student delete: %d", code)
	}
	if entries, _ := os.ReadDir(docs); len(entries) != 1 {
		t.Fatalf("after student delete: %d files", len(entries))
	}
	_, enq := ac.call("GET", "/api/admin/enquiries", "")
	eid := int64(enq["items"].([]any)[0].(map[string]any)["id"].(float64))
	if code, _ := ac.call("DELETE", fmt.Sprintf("/api/admin/enquiries/%d/person", eid), ""); code != 200 {
		t.Fatalf("delete person: %d", code)
	}
	if entries, _ := os.ReadDir(docs); len(entries) != 0 {
		t.Fatalf("files left after delete person: %v", entries)
	}
	_ = filepath.Join
}
