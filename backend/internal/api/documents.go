package api

// Application documents: students' uploads, staff review and the stage gate.
// See docs/plans/application-documents.md.
//
// Files live in DocsDir under random names, never under the website, and are only
// served through these handlers: always as an attachment with a generic type, never
// cached, and every opening is logged.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

const (
	maxDocBytes    = 15 << 20  // one file
	maxPersonBytes = 300 << 20 // all of one person's files
)

var docTypeKeyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,40}$`)

// sniffDocument says what a file is from its first bytes: PDF, JPEG, PNG or HEIC.
func sniffDocument(head []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(head, []byte("%PDF-")):
		return "application/pdf", true
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", true
	case bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return "image/png", true
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		switch string(head[8:12]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1":
			return "image/heic", true
		}
	}
	return "", false
}

// cleanDocName keeps a file name for display only: no folders, no control characters.
func cleanDocName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == '"' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		name = "document"
	}
	if r := []rune(name); len(r) > 120 {
		name = string(r[len(r)-120:])
	}
	return name
}

func (s *Server) docsReady(w http.ResponseWriter) bool {
	if s.cfg.DocsDir == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Document uploads aren't set up on this server yet."})
		return false
	}
	return true
}

// receiveDocument reads a multipart upload ("typeId" then "file"), checks it and
// stores it for the person. by = 0 means the student uploaded it.
func (s *Server) receiveDocument(w http.ResponseWriter, r *http.Request, personKey string, by int64) (store.PersonDocument, bool) {
	var doc store.PersonDocument
	if !s.docsReady(w) {
		return doc, false
	}
	bad := func(field, msg string) (store.PersonDocument, bool) {
		fieldErrors(w, map[string]string{field: msg})
		return doc, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDocBytes+64<<10)
	mr, err := r.MultipartReader()
	if err != nil {
		return bad("file", "Choose a file to upload.")
	}
	var typ store.DocumentType
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			return bad("file", "Choose a file to upload.")
		}
		if err != nil {
			return bad("file", "The upload didn't arrive in one piece. Please try again.")
		}
		switch part.FormName() {
		case "typeId":
			v, _ := io.ReadAll(io.LimitReader(part, 32))
			id, _ := strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
			typ, err = s.store.GetDocumentType(r.Context(), id)
			if err != nil || !typ.Active {
				return bad("typeId", "Choose which document this is.")
			}
		case "file":
			if typ.ID == 0 {
				return bad("typeId", "Choose which document this is.")
			}
			used, ofType, err := s.store.PersonDocumentUsage(r.Context(), personKey, typ.ID)
			if err != nil {
				s.serverError(w, "document usage", err)
				return doc, false
			}
			if ofType >= typ.MaxFiles {
				return bad("file", "You've already uploaded "+strconv.Itoa(typ.MaxFiles)+" files for "+typ.Name+". Remove one first.")
			}
			doc, ok := s.storeDocumentPart(w, part, maxPersonBytes-used)
			if !ok {
				return doc, false
			}
			doc.PersonKey, doc.TypeID, doc.TypeName = personKey, typ.ID, typ.Name
			if by > 0 {
				doc.StaffID = &by
			}
			if err := s.store.AddPersonDocument(r.Context(), &doc); err != nil {
				os.Remove(filepath.Join(s.cfg.DocsDir, doc.StoredName)) //nolint:errcheck
				s.serverError(w, "add document", err)
				return doc, false
			}
			return doc, true
		}
	}
}

// storeDocumentPart streams one file into DocsDir, checking its type and size.
func (s *Server) storeDocumentPart(w http.ResponseWriter, part io.Reader, room int64) (store.PersonDocument, bool) {
	var doc store.PersonDocument
	if p, ok := part.(interface{ FileName() string }); ok {
		doc.FileName = cleanDocName(p.FileName())
	}
	limit := int64(maxDocBytes)
	if room < limit {
		limit = room
	}
	if limit <= 0 {
		fieldErrors(w, map[string]string{"file": "Your documents have used all their space (300 MB). Remove old files first, or ask your counsellor."})
		return doc, false
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(part, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		fieldErrors(w, map[string]string{"file": "That file is empty."})
		return doc, false
	}
	head = head[:n]
	ctype, ok := sniffDocument(head)
	if !ok {
		fieldErrors(w, map[string]string{"file": "Upload a PDF, JPG, PNG or HEIC (iPhone photo) file."})
		return doc, false
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		s.serverError(w, "document name", err)
		return doc, false
	}
	doc.StoredName = hex.EncodeToString(buf)
	final := filepath.Join(s.cfg.DocsDir, doc.StoredName)
	tmp := final + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		s.serverError(w, "create document", err)
		return doc, false
	}
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(io.MultiReader(bytes.NewReader(head), part), limit+1))
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil || size > limit {
		os.Remove(tmp) //nolint:errcheck
		var tooBig *http.MaxBytesError
		switch {
		case size > limit && limit < maxDocBytes:
			fieldErrors(w, map[string]string{"file": "Your documents have used all their space (300 MB). Remove old files first, or ask your counsellor."})
		case size > limit || errors.As(err, &tooBig):
			fieldErrors(w, map[string]string{"file": "That file is too big. The limit is 15 MB: try a PDF or a smaller photo."})
		default:
			fieldErrors(w, map[string]string{"file": "The upload didn't finish. Please try again."})
		}
		return doc, false
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp) //nolint:errcheck
		s.serverError(w, "save document", err)
		return doc, false
	}
	if doc.FileName == "" {
		doc.FileName = "document"
	}
	doc.ContentType, doc.SizeBytes, doc.SHA256 = ctype, size, hex.EncodeToString(h.Sum(nil))
	return doc, true
}

// serveDocument sends a file as an attachment and logs who opened it.
func (s *Server) serveDocument(w http.ResponseWriter, r *http.Request, d store.PersonDocument, by int64, student bool) {
	if !s.docsReady(w) {
		return
	}
	f, err := os.Open(filepath.Join(s.cfg.DocsDir, d.StoredName))
	if err != nil {
		s.log.Error("open document", "id", d.ID, "err", err)
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	if err := s.store.LogDocumentAccess(r.Context(), d.ID, by, student); err != nil {
		s.serverError(w, "log document access", err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.FileName}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, "", d.CreatedAt, f)
}

func (s *Server) removeDocumentFile(name string) {
	if s.cfg.DocsDir == "" || name == "" {
		return
	}
	if err := os.Remove(filepath.Join(s.cfg.DocsDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Error("remove document file", "err", err)
	}
}

// ---------- Types and checklists (admin) ----------

func (s *Server) listDocumentTypes(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListDocumentTypes(r.Context())
	if err != nil {
		s.serverError(w, "list document types", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) saveDocumentType(w http.ResponseWriter, r *http.Request) {
	var t store.DocumentType
	if !decodeJSON(w, r, &t) {
		return
	}
	t.ID = 0
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		t.ID = id
	}
	t.Name, t.Help, t.Key = trimTo(t.Name, 80), trimTo(t.Help, 400), strings.ToLower(strings.TrimSpace(t.Key))
	errs := map[string]string{}
	if t.ID == 0 && !docTypeKeyRe.MatchString(t.Key) {
		errs["key"] = "Use 2–40 lowercase letters, numbers, - or _. It can't be changed later."
	}
	if len([]rune(t.Name)) < 2 {
		errs["name"] = "Give the document a name."
	}
	if t.MaxFiles < 1 || t.MaxFiles > 10 {
		errs["maxFiles"] = "Between 1 and 10 files."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	err := s.store.SaveDocumentType(r.Context(), &t)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"key": "A document type with this key already exists."})
		return
	}
	if s.notFoundOr(w, err, "save document type") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"type": t})
}

func (s *Server) listDocumentChecklists(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListDocumentChecklists(r.Context())
	if err != nil {
		s.serverError(w, "list document checklists", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "stages": store.StagePath[:9]})
}

func (s *Server) saveDocumentChecklist(w http.ResponseWriter, r *http.Request) {
	var c store.DocumentChecklist
	if !decodeJSON(w, r, &c) {
		return
	}
	c.ID = 0
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		c.ID = id
	}
	c.Country, c.Name, c.SourceURL = trimTo(c.Country, 60), trimTo(c.Name, 120), trimTo(c.SourceURL, 500)
	errs := map[string]string{}
	if c.Country == "" {
		errs["country"] = "Choose a country."
	}
	if len([]rune(c.Name)) < 3 {
		errs["name"] = "Give the checklist a name."
	}
	if c.SourceURL != "" && !strings.HasPrefix(c.SourceURL, "https://") {
		errs["sourceUrl"] = "Use the https:// link of the official page."
	}
	if c.Active && c.SourceURL == "" {
		errs["sourceUrl"] = "Add the official page this list comes from before switching it on."
	}
	if c.CheckedOn != nil && *c.CheckedOn != "" && !dayRe.MatchString(*c.CheckedOn) {
		errs["checkedOn"] = "Choose a date."
	}
	if c.ServiceID != nil && *c.ServiceID == 0 {
		c.ServiceID = nil
	}
	seen := map[int64]bool{}
	for i, it := range c.Items {
		if seen[it.TypeID] {
			errs["items"] = "Each document can be on the list once."
		}
		seen[it.TypeID] = true
		if !slices.Contains(store.StagePath[:9], it.Stage) {
			errs["items"] = "Choose a stage for every document."
		}
		c.Items[i].Note = trimTo(it.Note, 200)
		c.Items[i].Sort = i * 10
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	err := s.store.SaveDocumentChecklist(r.Context(), &c)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"country": "There's already a checklist for this country and service."})
		return
	}
	if isFKViolation(err) {
		fieldErrors(w, map[string]string{"items": "One of the documents or the service no longer exists."})
		return
	}
	if s.notFoundOr(w, err, "save document checklist") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"checklist": c})
}

func (s *Server) deleteDocumentChecklist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.notFoundOr(w, s.store.DeleteDocumentChecklist(r.Context(), id), "delete document checklist") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------- Per application (admin) ----------

func (s *Server) applicationDocuments(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	docs, err := s.store.ApplicationDocuments(r.Context(), id)
	if s.notFoundOr(w, err, "application documents") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs, "uploadsReady": s.cfg.DocsDir != ""})
}

func (s *Server) uploadApplicationDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.GetApplication(r.Context(), id)
	if s.notFoundOr(w, err, "get application") {
		return
	}
	doc, ok := s.receiveDocument(w, r, a.PersonKey, currentUser(r).ID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"document": doc})
}

func (s *Server) reviewApplicationDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	typeID, err := strconv.ParseInt(r.PathValue("type"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Reason = trimTo(req.Reason, 300)
	switch {
	case !slices.Contains(store.DocumentStatuses, req.Status):
		fieldErrors(w, map[string]string{"status": "Choose what to do with this document."})
		return
	case req.Status == "rejected" && len([]rune(req.Reason)) < 5:
		fieldErrors(w, map[string]string{"reason": "Tell the student what to fix. They will see this."})
		return
	case req.Status == "not_needed" && len([]rune(req.Reason)) < 3:
		fieldErrors(w, map[string]string{"reason": "Say why this student doesn't need it."})
		return
	}
	if req.Status == "approved" || req.Status == "missing" || req.Status == "uploaded" {
		req.Reason = ""
	}
	if s.notFoundOr(w, s.store.SetDocumentStatus(r.Context(), id, typeID, req.Status, req.Reason, currentUser(r).ID), "review document") {
		return
	}
	s.applicationDocuments(w, r)
}

func (s *Server) downloadDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := s.store.GetPersonDocument(r.Context(), id)
	if s.notFoundOr(w, err, "get document") {
		return
	}
	s.serveDocument(w, r, d, currentUser(r).ID, false)
}

func (s *Server) deleteDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	name, err := s.store.DeletePersonDocument(r.Context(), id, currentUser(r).ID)
	if s.notFoundOr(w, err, "delete document") {
		return
	}
	s.removeDocumentFile(name)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) documentsToReview(w http.ResponseWriter, r *http.Request) {
	owner := int64(0)
	if r.URL.Query().Get("owner") == "me" {
		owner = currentUser(r).ID
	}
	n, err := s.store.DocumentsToReview(r.Context(), owner)
	if err != nil {
		s.serverError(w, "documents to review", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"toReview": n})
}

// ---------- The student's own documents ----------

type studentDoc struct {
	TypeID   int64            `json:"typeId"`
	Name     string           `json:"name"`
	Help     string           `json:"help"`
	MaxFiles int              `json:"maxFiles"`
	Stage    string           `json:"stage"`
	Required bool             `json:"required"`
	Note     string           `json:"note"`
	Status   string           `json:"status"`
	Reason   string           `json:"reason"` // only when a new copy is needed or it isn't needed
	Files    []studentDocFile `json:"files"`
}

type studentDocFile struct {
	ID        int64     `json:"id"`
	FileName  string    `json:"fileName"`
	SizeBytes int64     `json:"sizeBytes"`
	CreatedAt time.Time `json:"createdAt"`
	ByStaff   bool      `json:"byStaff"`
	Locked    bool      `json:"locked"` // approved somewhere: only staff can remove it
}

type studentDocApp struct {
	ID         int64        `json:"id"`
	Service    string       `json:"service"`
	Country    string       `json:"country"`
	University string       `json:"university"`
	Stage      string       `json:"stage"`
	StageKey   string       `json:"stageKey"`
	Checklist  bool         `json:"checklist"`
	Items      []studentDoc `json:"items"`
	// Open requests from the visa office, with their deadline.
	Requests []studentVisaRequest `json:"requests"`
}

func (s *Server) studentDocuments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key, err := s.studentPersonKey(r)
	if err != nil {
		s.serverError(w, "student person key", err)
		return
	}
	apps := []studentDocApp{}
	types, err := s.store.ListDocumentTypes(ctx)
	if err != nil {
		s.serverError(w, "document types", err)
		return
	}
	activeTypes := []store.DocumentType{}
	for _, t := range types {
		if t.Active {
			activeTypes = append(activeTypes, t)
		}
	}
	if key == "" {
		writeJSON(w, http.StatusOK, map[string]any{"applications": apps, "types": activeTypes, "uploadsReady": s.cfg.DocsDir != ""})
		return
	}
	list, err := s.store.ApplicationsByPerson(ctx, key)
	if err != nil {
		s.serverError(w, "student applications", err)
		return
	}
	approved := map[int64]bool{} // file types approved on any application
	for _, a := range list {
		if a.Stage == "withdrawn" || a.Stage == "visa_refused" {
			continue
		}
		docs, err := s.store.ApplicationDocuments(ctx, a.ID)
		if err != nil {
			s.serverError(w, "application documents", err)
			return
		}
		sa := studentDocApp{ID: a.ID, Service: a.ServiceName, Country: a.Country, University: a.University, Stage: planStage[a.Stage],
			StageKey: a.Stage, Checklist: docs.ChecklistID != nil, Items: []studentDoc{}, Requests: []studentVisaRequest{}}
		if v, err := s.store.VisaForApplication(ctx, a.ID); err == nil {
			for _, rq := range v.Requests {
				if rq.Status == "open" {
					sa.Requests = append(sa.Requests, studentVisaRequest{rq.ID, rq.DueOn, rq.StudentText, rq.TypeNames, rq.TypeIDs})
				}
			}
		} else if !errors.Is(err, store.ErrNotFound) {
			s.serverError(w, "visa requests", err)
			return
		}
		for _, d := range docs.Items {
			if d.Status == "approved" {
				approved[d.TypeID] = true
			}
		}
		for _, d := range docs.Items {
			sd := studentDoc{TypeID: d.TypeID, Name: d.Name, Help: d.Help, MaxFiles: d.MaxFiles, Stage: d.Stage, Required: d.Required, Note: d.Note,
				Status: d.Status, Files: []studentDocFile{}}
			if d.Status == "rejected" || d.Status == "not_needed" {
				sd.Reason = d.Reason
			}
			for _, f := range d.Files {
				sd.Files = append(sd.Files, studentDocFile{ID: f.ID, FileName: f.FileName, SizeBytes: f.SizeBytes, CreatedAt: f.CreatedAt, ByStaff: f.StaffID != nil})
			}
			sa.Items = append(sa.Items, sd)
		}
		apps = append(apps, sa)
	}
	for i := range apps {
		for j := range apps[i].Items {
			for k := range apps[i].Items[j].Files {
				apps[i].Items[j].Files[k].Locked = approved[apps[i].Items[j].TypeID]
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"applications": apps, "types": activeTypes, "uploadsReady": s.cfg.DocsDir != ""})
}

func (s *Server) studentUploadDocument(w http.ResponseWriter, r *http.Request) {
	key, err := s.studentPersonKey(r)
	if err != nil {
		s.serverError(w, "student person key", err)
		return
	}
	open := false
	if key != "" {
		apps, err := s.store.ApplicationsByPerson(r.Context(), key)
		if err != nil {
			s.serverError(w, "student applications", err)
			return
		}
		for _, a := range apps {
			open = open || (a.Stage != "withdrawn" && a.Stage != "visa_refused")
		}
	}
	if !open {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Your counsellor needs to start an application for you before you can upload documents."})
		return
	}
	if !s.docUploadLimiter.allow(key, time.Now()) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "That's a lot of uploads in one go. Please try again in an hour."})
		return
	}
	doc, ok := s.receiveDocument(w, r, key, 0)
	if !ok {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"document": studentDocFile{ID: doc.ID, FileName: doc.FileName, SizeBytes: doc.SizeBytes, CreatedAt: doc.CreatedAt}})
}

// ownDocument loads a file and checks it belongs to the signed-in student.
func (s *Server) ownDocument(w http.ResponseWriter, r *http.Request) (store.PersonDocument, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return store.PersonDocument{}, false
	}
	key, err := s.studentPersonKey(r)
	if err != nil {
		s.serverError(w, "student person key", err)
		return store.PersonDocument{}, false
	}
	d, err := s.store.GetPersonDocument(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && (key == "" || d.PersonKey != key)) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found."})
		return d, false
	}
	if err != nil {
		s.serverError(w, "get document", err)
		return d, false
	}
	return d, true
}

func (s *Server) studentDownloadDocument(w http.ResponseWriter, r *http.Request) {
	d, ok := s.ownDocument(w, r)
	if !ok {
		return
	}
	s.serveDocument(w, r, d, 0, true)
}

func (s *Server) studentDeleteDocument(w http.ResponseWriter, r *http.Request) {
	d, ok := s.ownDocument(w, r)
	if !ok {
		return
	}
	apps, err := s.store.ApplicationsByPerson(r.Context(), d.PersonKey)
	if err != nil {
		s.serverError(w, "student applications", err)
		return
	}
	for _, a := range apps {
		docs, err := s.store.ApplicationDocuments(r.Context(), a.ID)
		if err != nil {
			s.serverError(w, "application documents", err)
			return
		}
		for _, it := range docs.Items {
			if it.TypeID == d.TypeID && it.Status == "approved" {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "This document has been approved, so only your counsellor can remove it."})
				return
			}
		}
	}
	name, err := s.store.DeletePersonDocument(r.Context(), d.ID, 0)
	if s.notFoundOr(w, err, "student delete document") {
		return
	}
	s.removeDocumentFile(name)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------- Reminders ----------

// documentReminders emails students about missing or sent-back documents (at most every
// 3 days per application) and, once a day in the Nepal morning, sends each counsellor the
// documents waiting for their review. Does nothing until email is set up.
func (s *Server) documentReminders(ctx context.Context, now time.Time) {
	if err := s.store.PurgeDocumentAccessLog(ctx, now.AddDate(-1, 0, 0)); err != nil {
		s.log.Error("purge document access log", "err", err)
	}
	if s.mailer == nil || !s.mailer.Configured() {
		return
	}
	link := strings.TrimRight(s.cfg.PublicURL, "/") + "/account/documents"
	due, err := s.store.DueDocumentReminders(ctx, 72*time.Hour)
	if err != nil {
		s.log.Error("document reminders", "err", err)
		return
	}
	for _, d := range due {
		var b strings.Builder
		first := strings.Fields(d.Name)
		name := "there"
		if len(first) > 0 {
			name = first[0]
		}
		where := d.Country
		if d.University != "" {
			where = d.University + ", " + d.Country
		}
		fmt.Fprintf(&b, "Hi %s,\n\nFor your application (%s) we still need:\n\n", name, where)
		for _, m := range d.Missing {
			fmt.Fprintf(&b, "- %s\n", m)
		}
		for _, m := range d.Rejected {
			fmt.Fprintf(&b, "- %s (please send a new copy; your account says why)\n", m)
		}
		fmt.Fprintf(&b, "\nYou can upload them from your phone here:\n%s\n\nIf you have already sent them, thank you; we will check them soon.\n\nKansas Study Consulting\n", link)
		if err := s.mailer.Send(ctx, notify.Message{To: []string{d.Email}, Subject: "Documents we still need for your application", Body: b.String()}); err != nil {
			s.log.Error("send document reminder", "application", d.ApplicationID, "err", err)
			continue
		}
		if err := s.store.MarkDocumentsReminded(ctx, d.ApplicationID); err != nil {
			s.log.Error("mark documents reminded", "err", err)
		}
	}
	if h := now.In(nepal).Hour(); h < 8 || h >= 14 {
		return
	}
	digests, err := s.store.ReviewDigests(ctx)
	if err != nil {
		s.log.Error("document review digests", "err", err)
		return
	}
	admin := strings.TrimRight(s.cfg.PublicURL, "/") + "/admin/applications?docs=review"
	for _, d := range digests {
		body := fmt.Sprintf("Hi %s,\n\nThese documents are waiting for your review:\n\n- %s\n\nOpen them: %s\n", d.Name, strings.Join(d.Items, "\n- "), admin)
		if err := s.mailer.Send(ctx, notify.Message{To: []string{d.Email}, Subject: fmt.Sprintf("%d documents to review", len(d.Items)), Body: body}); err != nil {
			s.log.Error("send review digest", "err", err)
		}
	}
}
