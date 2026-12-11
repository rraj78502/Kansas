package api

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/content"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

// ---------- Tool figures ----------

func (s *Server) getTools(w http.ResponseWriter, r *http.Request) {
	t := content.DefaultTools()
	updated, err := s.store.GetJSONSetting(r.Context(), "tools", &t)
	if err != nil {
		s.serverError(w, "get tools", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": t, "updatedAt": updated})
}

func (s *Server) saveTools(w http.ResponseWriter, r *http.Request) {
	var t content.Tools
	if !decodeJSON(w, r, &t) {
		return
	}
	if errs := t.Validate(); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if err := s.store.SaveJSONSetting(r.Context(), "tools", t, currentUser(r).ID); err != nil {
		s.serverError(w, "save tools", err)
		return
	}
	s.revalidate()
	s.getTools(w, r)
}

// ---------- AI settings and usage ----------

func (s *Server) getAI(w http.ResponseWriter, r *http.Request) {
	settings := s.aiSettings(r.Context())
	today, err := s.store.AIUsageSince(r.Context(), kathmanduMidnight())
	if err != nil {
		s.serverError(w, "ai usage", err)
		return
	}
	month, err := s.store.AIUsageSince(r.Context(), kathmanduMidnight().AddDate(0, 0, -29))
	if err != nil {
		s.serverError(w, "ai usage", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": settings, "configured": s.cfg.AI.Configured(), "model": s.cfg.AIModel,
		"today": today, "last30Days": month,
	})
}

func (s *Server) saveAI(w http.ResponseWriter, r *http.Request) {
	var a content.AISettings
	if !decodeJSON(w, r, &a) {
		return
	}
	if errs := a.Validate(); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if err := s.store.SaveJSONSetting(r.Context(), "ai", a, currentUser(r).ID); err != nil {
		s.serverError(w, "save ai", err)
		return
	}
	s.revalidate()
	s.getAI(w, r)
}

// ---------- Question bank ----------

func (s *Server) adminQuestions(w http.ResponseWriter, r *http.Request) {
	qs, err := s.store.ListQuestions(r.Context(), r.URL.Query().Get("kind"), true)
	if err != nil {
		s.serverError(w, "list questions", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": qs, "kinds": interviewKinds})
}

func (s *Server) createQuestion(w http.ResponseWriter, r *http.Request) {
	var q store.Question
	if !decodeJSON(w, r, &q) {
		return
	}
	if errs := validQuestion(&q); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	out, err := s.store.CreateQuestion(r.Context(), q)
	if err != nil {
		s.serverError(w, "create question", err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateQuestion(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var q store.Question
	if !decodeJSON(w, r, &q) {
		return
	}
	q.ID = id
	if errs := validQuestion(&q); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	out, err := s.store.UpdateQuestion(r.Context(), q)
	if s.notFoundOr(w, err, "update question") {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if s.notFoundOr(w, s.store.DeleteQuestion(r.Context(), id), "delete question") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Student accounts ----------

func (s *Server) adminStudentAccounts(w http.ResponseWriter, r *http.Request) {
	pg, limit, offset := page(r)
	items, total, err := s.store.ListStudentAccounts(r.Context(), r.URL.Query().Get("q"), limit, offset)
	if err != nil {
		s.serverError(w, "list students", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pg, "pageSize": limit})
}

func (s *Server) adminStudentAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	a, err := s.store.GetStudentAccount(r.Context(), id)
	if s.notFoundOr(w, err, "get student") {
		return
	}
	sessions, err := s.store.ListPractice(r.Context(), id, 100)
	if err != nil {
		s.serverError(w, "list practice", err)
		return
	}
	enquiries, err := s.store.EnquiriesByEmail(r.Context(), a.Email)
	if err != nil {
		s.serverError(w, "student enquiries", err)
		return
	}
	checklist, err := s.store.ListChecklist(r.Context(), id)
	if err != nil {
		s.serverError(w, "checklist", err)
		return
	}
	academics, err := s.store.GetAcademics(r.Context(), id)
	if err != nil {
		s.serverError(w, "academics", err)
		return
	}
	impersonations, err := s.store.ListImpersonations(r.Context(), id, 10)
	if err != nil {
		s.serverError(w, "impersonations", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"student": a, "sessions": sessions, "enquiries": enquiries,
		"checklist": checklist, "kinds": interviewKinds, "academics": academics, "impersonations": impersonations})
}

func (s *Server) adminDeleteStudentAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if s.notFoundOr(w, s.store.DeleteStudentAccount(r.Context(), id), "delete student") {
		return
	}
	s.log.Info("student account deleted", "student", id, "by", currentUser(r).ID)
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Chat logs ----------

func (s *Server) adminChats(w http.ResponseWriter, r *http.Request) {
	pg, limit, offset := page(r)
	items, total, err := s.store.ListConversations(r.Context(), limit, offset)
	if err != nil {
		s.serverError(w, "list chats", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pg, "pageSize": limit})
}

func (s *Server) adminChat(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !conversationIDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	c, err := s.store.GetConversation(r.Context(), id)
	if s.notFoundOr(w, err, "get chat") {
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// ---------- Guides ----------

var (
	guideSlugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	guideTopics = map[string]string{"uk": "United Kingdom", "us": "USA", "au": "Australia", "ca": "Canada",
		"in": "India", "tests": "English tests", "interviews": "Interviews", "money": "Costs and funding", "general": "General"}
)

func validGuide(g *store.Guide) map[string]string {
	g.Title, g.Summary, g.Body = strings.TrimSpace(g.Title), strings.TrimSpace(g.Summary), strings.TrimSpace(g.Body)
	g.Sources, g.ChangeNote = strings.TrimSpace(g.Sources), strings.TrimSpace(g.ChangeNote)
	e := map[string]string{}
	if !guideSlugRe.MatchString(g.Slug) || len(g.Slug) > 80 {
		e["slug"] = "Use lowercase words separated by hyphens, e.g. uk-visa-documents."
	}
	if n := utf8.RuneCountInString(g.Title); n < 5 || n > 140 {
		e["title"] = "Write a title of 5 to 140 characters."
	}
	if utf8.RuneCountInString(g.Summary) > 300 {
		e["summary"] = "Keep the summary to 300 characters or fewer."
	}
	if guideTopics[g.Topic] == "" {
		e["topic"] = "Choose a topic."
	}
	if utf8.RuneCountInString(g.Body) > 60000 {
		e["body"] = "This guide is too long."
	}
	if g.Published && g.Body == "" {
		e["body"] = "Write the guide before publishing it."
	}
	for i, line := range splitLines(g.Sources) {
		if _, u := parseSource(line); u == "" {
			e["sources"] = "Line " + itoa(i+1) + ": use “Name | https://link”."
			break
		}
	}
	if g.VerifiedOn != nil {
		v := strings.TrimSpace(*g.VerifiedOn)
		if v == "" {
			g.VerifiedOn = nil
		} else if _, err := time.Parse("2006-01-02", v); err != nil {
			e["verifiedOn"] = "Use a date like 2026-12-09."
		} else {
			g.VerifiedOn = &v
		}
	}
	if g.Published && len(splitLines(g.Sources)) > 0 && g.VerifiedOn == nil {
		e["verifiedOn"] = "Add the date you last checked the sources."
	}
	if utf8.RuneCountInString(g.ChangeNote) > 400 {
		e["changeNote"] = "Keep this to 400 characters or fewer."
	}
	return e
}

func splitLines(s string) []string {
	out := []string{}
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// parseSource reads "Name | https://url" (or a bare URL).
func parseSource(line string) (name, url string) {
	name, url = "", strings.TrimSpace(line)
	if i := strings.LastIndex(line, "|"); i >= 0 {
		name, url = strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
	}
	if !validSourceURL(url) {
		return "", ""
	}
	if name == "" {
		name = url
	}
	return name, url
}

func validSourceURL(u string) bool {
	return strings.HasPrefix(u, "https://") && len(u) > 12 && !strings.ContainsAny(u, " <>\"")
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func (s *Server) adminGuides(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListGuides(r.Context(), false)
	if err != nil {
		s.serverError(w, "list guides", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "topics": guideTopics})
}

func (s *Server) adminGuide(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGuide(r.Context(), r.PathValue("slug"))
	if s.notFoundOr(w, err, "get guide") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"guide": g, "topics": guideTopics})
}

func (s *Server) createGuide(w http.ResponseWriter, r *http.Request) {
	var g store.Guide
	if !decodeJSONMax(w, r, &g, 256<<10) {
		return
	}
	if errs := validGuide(&g); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	out, err := s.store.CreateGuide(r.Context(), g)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"slug": "A guide with this web address already exists."})
		return
	}
	if err != nil {
		s.serverError(w, "create guide", err)
		return
	}
	s.revalidate()
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateGuide(w http.ResponseWriter, r *http.Request) {
	var g store.Guide
	if !decodeJSONMax(w, r, &g, 256<<10) {
		return
	}
	g.Slug = r.PathValue("slug")
	if errs := validGuide(&g); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	out, err := s.store.UpdateGuide(r.Context(), g)
	if s.notFoundOr(w, err, "update guide") {
		return
	}
	s.revalidate()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteGuide(w http.ResponseWriter, r *http.Request) {
	if s.notFoundOr(w, s.store.DeleteGuide(r.Context(), r.PathValue("slug")), "delete guide") {
		return
	}
	s.revalidate()
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Public guides ----------

type publicSource struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (s *Server) publicGuide(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGuide(r.Context(), r.PathValue("slug"))
	if err == nil && !g.Published {
		err = store.ErrNotFound
	}
	if s.notFoundOr(w, err, "get guide") {
		return
	}
	sources := []publicSource{}
	for _, l := range splitLines(g.Sources) {
		if n, u := parseSource(l); u != "" {
			sources = append(sources, publicSource{n, u})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"guide": g, "sources": sources, "topicName": guideTopics[g.Topic]})
}

// adminSetStudentPassword gives a student a new password so they can sign in
// with their email, and signs them out everywhere. Setting it also confirms
// their email address: the admin is vouching for the account.
func (s *Server) adminSetStudentPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	hash, ok := s.newPasswordHash(w, r)
	if !ok {
		return
	}
	_, err := s.store.SetStudentPassword(r.Context(), id, hash)
	if s.notFoundOr(w, err, "set student password") {
		return
	}
	s.log.Info("student password set by admin", "student", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// impersonationTTL is how long an admin stays signed in as a student.
const impersonationTTL = time.Hour

// adminImpersonateStudent signs the admin in as the student on this browser,
// for an hour. The student's own sessions are untouched and the start is logged.
func (s *Server) adminImpersonateStudent(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	a, err := s.store.GetStudentAccount(r.Context(), id)
	if s.notFoundOr(w, err, "get student") {
		return
	}
	// End an earlier impersonation from this browser.
	if prev, ok := s.studentFromCookie(r); ok && prev.ImpersonatedBy != "" {
		if c, err := r.Cookie(studentCookie); err == nil {
			_ = s.store.DeleteStudentSession(r.Context(), hashToken(c.Value))
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		s.serverError(w, "impersonate token", err)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	admin := currentUser(r)
	ip := s.clientIP(r)
	if err := s.store.CreateImpersonationSession(r.Context(), hashToken(token), a, admin, ip, time.Now().Add(impersonationTTL)); err != nil {
		s.serverError(w, "impersonate", err)
		return
	}
	s.setStudentCookie(w, token, int(impersonationTTL.Seconds()))
	s.log.Info("admin signed in as student", "admin", admin.ID, "student", a.ID, "ip", ip)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
