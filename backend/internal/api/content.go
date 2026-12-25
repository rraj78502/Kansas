package api

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // register decoders for upload validation
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/content"
	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

var (
	uploadNameRe  = regexp.MustCompile(`^[a-f0-9]{32}\.(jpg|png)$`)
	staticPhotoRe = regexp.MustCompile(`^/students/[a-z0-9-]+\.(jpg|jpeg|png|webp)$`)
)

const uploadPrefix = "/api/uploads/"

// ---------- Public content ----------

type publicPage struct {
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Section   string    `json:"section"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// publicContent is everything the website needs to render its pages.
func (s *Server) publicContent(w http.ResponseWriter, r *http.Request) {
	settings, settingsUpdated, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.serverError(w, "get settings", err)
		return
	}
	settings.Notifications = content.Notifications{} // never public
	students, err := s.store.ListStudents(r.Context(), true)
	if err != nil {
		s.serverError(w, "list students", err)
		return
	}
	pages, err := s.store.ListPages(r.Context(), true)
	if err != nil {
		s.serverError(w, "list pages", err)
		return
	}
	links := make([]publicPage, 0, len(pages))
	for _, p := range pages {
		links = append(links, publicPage{Slug: p.Slug, Title: p.Title, Section: p.Section, UpdatedAt: p.UpdatedAt})
	}
	guides, err := s.store.ListGuides(r.Context(), true)
	if err != nil {
		s.serverError(w, "list guides", err)
		return
	}
	type guideLink struct {
		Slug       string    `json:"slug"`
		Title      string    `json:"title"`
		Summary    string    `json:"summary"`
		Topic      string    `json:"topic"`
		VerifiedOn *string   `json:"verifiedOn"`
		UpdatedAt  time.Time `json:"updatedAt"`
		Minutes    int       `json:"minutes"`
	}
	gl := make([]guideLink, 0, len(guides))
	for _, g := range guides {
		gl = append(gl, guideLink{g.Slug, g.Title, g.Summary, g.Topic, g.VerifiedOn, g.UpdatedAt, readingMinutes(g.Body)})
	}
	posts, err := s.store.ListBlogPosts(r.Context(), true, "", 3)
	if err != nil {
		s.serverError(w, "list posts", err)
		return
	}
	for i := range posts {
		posts[i].Body = ""
	}
	ai := s.aiSettings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"recentPosts": posts,
		"settings":    settings, "settingsUpdatedAt": settingsUpdated, "students": students, "pages": links,
		"tools": s.toolsSettings(r.Context()), "guides": gl, "guideTopics": guideTopics,
		"services": s.publicServiceNames(r.Context()),
		"features": map[string]bool{
			"chat":     ai.ChatEnabled && s.cfg.AI.Configured(),
			"practice": ai.PracticeEnabled && s.cfg.AI.Configured(),
			// Email-and-password accounts need confirmation emails.
			"emailSignup": s.emailSignupEnabled(),
			"push":        s.pushConfigured(),
		},
	})
}

func (s *Server) publicPage(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetPage(r.Context(), r.PathValue("slug"))
	if err == nil && !p.Published {
		err = store.ErrNotFound
	}
	if s.notFoundOr(w, err, "get page") {
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if s.cfg.UploadDir == "" || !uploadNameRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // names are random and never reused
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, filepath.Join(s.cfg.UploadDir, name))
}

// ---------- Admin: settings ----------

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	settings, updated, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.serverError(w, "get settings", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":        settings,
		"updatedAt":       updated,
		"emailConfigured": s.mailer != nil && s.mailer.Configured(),
		"paymentOptions":  content.PaymentOptions,
	})
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	var settings content.Settings
	if !decodeJSONMax(w, r, &settings, 64<<10) {
		return
	}
	settings.Normalise()
	if errs := settings.Validate(); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if err := s.store.SaveSettings(r.Context(), settings, currentUser(r).ID); err != nil {
		s.serverError(w, "save settings", err)
		return
	}
	s.log.Info("settings saved", "by", currentUser(r).ID)
	s.revalidate()
	s.getSettings(w, r)
}

func (s *Server) testEmail(w http.ResponseWriter, r *http.Request) {
	if s.mailer == nil || !s.mailer.Configured() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Email sending isn't set up on the server yet."})
		return
	}
	settings, _, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.serverError(w, "get settings", err)
		return
	}
	to := content.SplitEmails(settings.Notifications.EnquiryEmails)
	if len(to) == 0 {
		to = []string{currentUser(r).Email}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	err = s.mailer.Send(ctx, notify.Message{
		To:      to,
		Subject: "Test email from the " + settings.Company.ShortName + " admin panel",
		Body:    "This is a test. New website enquiries will be emailed to these addresses:\n\n" + strings.Join(to, "\n"),
	})
	if err != nil {
		s.log.Error("test email", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Sending failed: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "to": to})
}

// ---------- Admin: students ----------

func (s *Server) listStudents(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListStudents(r.Context(), false)
	if err != nil {
		s.serverError(w, "list students", err)
		return
	}
	countries := make([]map[string]string, 0, len(content.Countries))
	for _, code := range []string{"au", "gb", "ca", "us", "in"} {
		countries = append(countries, map[string]string{"code": code, "name": content.Countries[code]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "countries": countries})
}

type studentRequest struct {
	Name      string `json:"name"`
	Country   string `json:"country"`
	Course    string `json:"course"`
	Photo     string `json:"photo"`
	Quote     string `json:"quote"`
	Published bool   `json:"published"`
}

func (req *studentRequest) validate() map[string]string {
	req.Name, req.Course, req.Photo, req.Quote = strings.TrimSpace(req.Name), strings.TrimSpace(req.Course), strings.TrimSpace(req.Photo), strings.TrimSpace(req.Quote)
	errs := map[string]string{}
	if n := utf8.RuneCountInString(req.Name); n < 2 || n > 120 {
		errs["name"] = "Enter the student's name."
	}
	if _, ok := content.Countries[req.Country]; !ok {
		errs["country"] = "Choose a country."
	}
	if utf8.RuneCountInString(req.Course) > 200 {
		errs["course"] = "Course name is too long."
	}
	if utf8.RuneCountInString(req.Quote) > 600 {
		errs["quote"] = "Keep the quote under 600 characters."
	}
	if req.Photo != "" && !staticPhotoRe.MatchString(req.Photo) &&
		!(strings.HasPrefix(req.Photo, uploadPrefix) && uploadNameRe.MatchString(strings.TrimPrefix(req.Photo, uploadPrefix))) {
		errs["photo"] = "Upload the photo again."
	}
	return errs
}

func (s *Server) createStudent(w http.ResponseWriter, r *http.Request) {
	var req studentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if errs := req.validate(); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	st, err := s.store.CreateStudent(r.Context(), store.Student{Name: req.Name, Country: req.Country, Course: req.Course, Photo: req.Photo, Quote: req.Quote, Published: req.Published})
	if err != nil {
		s.serverError(w, "create student", err)
		return
	}
	s.revalidate()
	writeJSON(w, http.StatusCreated, st)
}

func (s *Server) updateStudent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req studentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if errs := req.validate(); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	old, err := s.store.GetStudent(r.Context(), id)
	if s.notFoundOr(w, err, "get student") {
		return
	}
	st, err := s.store.UpdateStudent(r.Context(), store.Student{ID: id, Name: req.Name, Country: req.Country, Course: req.Course, Photo: req.Photo, Quote: req.Quote, Published: req.Published})
	if s.notFoundOr(w, err, "update student") {
		return
	}
	if old.Photo != st.Photo {
		s.removeUploadIfUnused(old.Photo)
	}
	s.revalidate()
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) deleteStudent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetStudent(r.Context(), id)
	if s.notFoundOr(w, err, "get student") {
		return
	}
	if s.notFoundOr(w, s.store.DeleteStudent(r.Context(), id), "delete student") {
		return
	}
	s.removeUploadIfUnused(old.Photo)
	s.revalidate()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) reorderStudents(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 500 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Nothing to reorder."})
		return
	}
	if err := s.store.ReorderStudents(r.Context(), req.IDs); err != nil {
		s.serverError(w, "reorder students", err)
		return
	}
	s.revalidate()
	s.listStudents(w, r)
}

// removeUploadIfUnused deletes an uploaded photo once no student uses it.
func (s *Server) removeUploadIfUnused(photo string) {
	name := strings.TrimPrefix(photo, uploadPrefix)
	if s.cfg.UploadDir == "" || !strings.HasPrefix(photo, uploadPrefix) || !uploadNameRe.MatchString(name) {
		return
	}
	used, err := s.store.PhotoInUse(context.Background(), photo)
	if err != nil || used {
		return
	}
	if err := os.Remove(filepath.Join(s.cfg.UploadDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Warn("remove upload", "err", err)
	}
}

// ---------- Admin: uploads ----------

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if s.cfg.UploadDir == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Uploads aren't set up on the server."})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Choose an image under 5 MB."})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Choose an image under 5 MB."})
		return
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Upload a JPEG or PNG image."})
		return
	}
	if cfg.Width < 100 || cfg.Height < 100 || cfg.Width > 4000 || cfg.Height > 4000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Images must be between 100 and 4000 pixels on each side."})
		return
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		s.serverError(w, "upload name", err)
		return
	}
	ext := map[string]string{"jpeg": "jpg", "png": "png"}[format]
	name := hex.EncodeToString(buf) + "." + ext
	if err := os.WriteFile(filepath.Join(s.cfg.UploadDir, name), data, 0o644); err != nil {
		s.serverError(w, "save upload", err)
		return
	}
	s.log.Info("image uploaded", "name", name, "by", currentUser(r).ID)
	writeJSON(w, http.StatusCreated, map[string]string{"url": uploadPrefix + name})
}

// ---------- Admin: pages ----------

func (s *Server) listPages(w http.ResponseWriter, r *http.Request) {
	pages, err := s.store.ListPages(r.Context(), false)
	if err != nil {
		s.serverError(w, "list pages", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": pages})
}

func (s *Server) getPage(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetPage(r.Context(), r.PathValue("slug"))
	if s.notFoundOr(w, err, "get page") {
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) updatePage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title     string `json:"title"`
		Body      string `json:"body"`
		Published bool   `json:"published"`
	}
	if !decodeJSONMax(w, r, &req, 128<<10) {
		return
	}
	req.Title, req.Body = strings.TrimSpace(req.Title), strings.TrimSpace(req.Body)
	errs := map[string]string{}
	if n := utf8.RuneCountInString(req.Title); n < 2 || n > 120 {
		errs["title"] = "Enter a title."
	}
	if utf8.RuneCountInString(req.Body) > 50000 {
		errs["body"] = "The page is too long."
	}
	if req.Published && req.Body == "" {
		errs["body"] = "Write some content before publishing."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	p, err := s.store.UpdatePage(r.Context(), store.Page{Slug: r.PathValue("slug"), Title: req.Title, Body: req.Body, Published: req.Published})
	if s.notFoundOr(w, err, "update page") {
		return
	}
	s.log.Info("page saved", "slug", p.Slug, "published", p.Published, "by", currentUser(r).ID)
	s.revalidate()
	writeJSON(w, http.StatusOK, p)
}

// ---------- Website cache refresh & notifications ----------

// revalidate asks the Next.js site to re-render pages that show editable content.
func (s *Server) revalidate() {
	if s.cfg.RevalidateURL == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.RevalidateURL, nil)
		req.Header.Set("X-Revalidate-Secret", s.cfg.RevalidateSecret)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			s.log.Warn("revalidate website", "err", err)
			return
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			s.log.Warn("revalidate website", "status", res.StatusCode)
		}
	}()
}

// RefreshWebsiteOnStart keeps asking the website to refresh its content until
// it answers, so pages built while the API was unreachable catch up quickly.
func (s *Server) RefreshWebsiteOnStart(ctx context.Context) {
	if s.cfg.RevalidateURL == "" {
		return
	}
	go func() {
		for attempt := 0; attempt < 24; attempt++ {
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.RevalidateURL, nil)
			req.Header.Set("X-Revalidate-Secret", s.cfg.RevalidateSecret)
			res, err := http.DefaultClient.Do(req)
			if err == nil {
				res.Body.Close()
				if res.StatusCode == http.StatusOK {
					s.log.Info("website refreshed")
					return
				}
			}
		}
		s.log.Warn("could not reach the website to refresh it", "url", s.cfg.RevalidateURL)
	}()
}

// notifyEnquiry emails the configured recipients about a new enquiry.
func (s *Server) notifyEnquiry(e store.Enquiry) {
	if s.mailer == nil || !s.mailer.Configured() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		settings, _, err := s.store.GetSettings(ctx)
		if err != nil {
			s.log.Error("notify: settings", "err", err)
			return
		}
		to := content.SplitEmails(settings.Notifications.EnquiryEmails)
		if len(to) == 0 {
			return
		}
		form := map[string]string{"visa": "Free visa enquiry", "visa-check": "Free visa eligibility check", "popup": "Free assessment popup"}[e.Source]
		if form == "" {
			form = "Contact form"
		}
		heading := strings.ToLower(form)
		if e.FormName != "" {
			form = e.FormName
			heading = "lead from the form \"" + e.FormName + "\""
		}
		var b strings.Builder
		fmt.Fprintf(&b, "New %s from the website.\n\n", heading)
		for _, row := range [][2]string{
			{"Name", e.Name}, {"Email", e.Email}, {"Phone", e.Phone}, {"Country", e.Country},
			{"Course", e.Course}, {"Visa type", e.VisaType},
		} {
			if row[1] != "" {
				fmt.Fprintf(&b, "%-10s %s\n", row[0]+":", row[1])
			}
		}
		if len(e.Details) > 0 {
			b.WriteString("\n")
			for _, d := range e.Details {
				fmt.Fprintf(&b, "%s: %s\n", d.Label, d.Value)
			}
		}
		if e.Message != "" {
			fmt.Fprintf(&b, "\nMessage:\n%s\n", e.Message)
		}
		if src := cmp.Or(e.Campaign, e.UTMSource, e.ReferrerHost); src != "" {
			fmt.Fprintf(&b, "\nSource: %s\n", src)
		}
		if s.cfg.PublicURL != "" {
			fmt.Fprintf(&b, "\nOpen in the admin panel: %s/admin/enquiries/%d\n", strings.TrimRight(s.cfg.PublicURL, "/"), e.ID)
		}
		b.WriteString("\nReply to this email to answer the student directly.\n")
		err = s.mailer.Send(ctx, notify.Message{
			To: to, ReplyTo: e.Email,
			Subject: fmt.Sprintf("New enquiry: %s (%s)", cmp.Or(e.Name, e.Email), form),
			Body:    b.String(),
		})
		if err != nil {
			s.log.Error("notify: send", "err", err, "enquiry", e.ID)
			return
		}
		s.log.Info("enquiry emailed", "enquiry", e.ID, "recipients", len(to))
	}()
}

// readingMinutes estimates reading time at about 200 words a minute.
func readingMinutes(body string) int {
	return max(1, (len(strings.Fields(body))+199)/200)
}
