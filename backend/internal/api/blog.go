package api

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

var blogTagRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func validBlogPost(b *store.BlogPost) map[string]string {
	b.Slug, b.Title, b.Summary = strings.TrimSpace(b.Slug), strings.TrimSpace(b.Title), strings.TrimSpace(b.Summary)
	b.MetaDescription, b.Body = strings.TrimSpace(b.MetaDescription), strings.TrimSpace(b.Body)
	b.Image, b.ImageAlt = strings.TrimSpace(b.Image), strings.TrimSpace(b.ImageAlt)
	e := map[string]string{}
	if !guideSlugRe.MatchString(b.Slug) || len(b.Slug) > 80 {
		e["slug"] = "Use lowercase words separated by hyphens, e.g. study-in-uk-from-nepal."
	}
	if n := utf8.RuneCountInString(b.Title); n < 5 || n > 140 {
		e["title"] = "Write a title of 5 to 140 characters."
	}
	if utf8.RuneCountInString(b.Summary) > 300 {
		e["summary"] = "Keep the summary to 300 characters or fewer."
	}
	if utf8.RuneCountInString(b.MetaDescription) > 170 {
		e["metaDescription"] = "Keep this to 170 characters or fewer; Google shows about 155."
	}
	if utf8.RuneCountInString(b.Body) > 80000 {
		e["body"] = "This post is too long."
	}
	if b.Published && utf8.RuneCountInString(b.Body) < 100 {
		e["body"] = "Write the post before publishing it."
	}
	if b.Image != "" && !(strings.HasPrefix(b.Image, uploadPrefix) && uploadNameRe.MatchString(strings.TrimPrefix(b.Image, uploadPrefix))) {
		e["image"] = "Upload the image again."
	}
	if b.Image != "" && b.ImageAlt == "" {
		e["imageAlt"] = "Describe the image for people who can't see it."
	}
	if utf8.RuneCountInString(b.ImageAlt) > 200 {
		e["imageAlt"] = "Keep this to 200 characters or fewer."
	}
	tags := []string{}
	for _, t := range b.Tags {
		t = strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(t)), "-"))
		if t == "" || slices.Contains(tags, t) {
			continue
		}
		if !blogTagRe.MatchString(t) || len(t) > 30 {
			e["tags"] = "Tags use letters, numbers and hyphens, up to 30 characters."
		}
		tags = append(tags, t)
	}
	if len(tags) > 8 {
		e["tags"] = "Use at most 8 tags."
	}
	b.Tags = tags
	return e
}

func (s *Server) adminBlogPosts(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListBlogPosts(r.Context(), false, "", 0)
	if err != nil {
		s.serverError(w, "list posts", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) adminBlogPost(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	b, err := s.store.GetBlogPostByID(r.Context(), id)
	if s.notFoundOr(w, err, "get post") {
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) saveBlogPost(w http.ResponseWriter, r *http.Request) {
	var b store.BlogPost
	if !decodeJSONMax(w, r, &b, 512<<10) {
		return
	}
	var old store.BlogPost
	b.ID = 0
	if r.PathValue("id") != "" {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var err error
		if old, err = s.store.GetBlogPostByID(r.Context(), id); s.notFoundOr(w, err, "get post") {
			return
		}
		b.ID = id
	}
	if errs := validBlogPost(&b); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	out, err := s.store.SaveBlogPost(r.Context(), b)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"slug": "Another post already uses this web address."})
		return
	}
	if s.notFoundOr(w, err, "save post") {
		return
	}
	if old.Image != "" && old.Image != out.Image {
		s.removeUploadIfUnused(old.Image)
	}
	s.revalidate()
	status := http.StatusOK
	if old.ID == 0 {
		status = http.StatusCreated
	}
	writeJSON(w, status, out)
}

func (s *Server) deleteBlogPost(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetBlogPostByID(r.Context(), id)
	if s.notFoundOr(w, err, "get post") {
		return
	}
	if s.notFoundOr(w, s.store.DeleteBlogPost(r.Context(), id), "delete post") {
		return
	}
	s.removeUploadIfUnused(old.Image)
	s.revalidate()
	w.WriteHeader(http.StatusNoContent)
}

// publicBlogPosts lists published posts, without their bodies.
func (s *Server) publicBlogPosts(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListBlogPosts(r.Context(), true, strings.TrimSpace(r.URL.Query().Get("tag")), 0)
	if err != nil {
		s.serverError(w, "list posts", err)
		return
	}
	for i := range items {
		items[i].Body = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) publicBlogPost(w http.ResponseWriter, r *http.Request) {
	b, err := s.store.GetBlogPost(r.Context(), r.PathValue("slug"))
	if err == nil && !b.Published {
		err = store.ErrNotFound
	}
	if s.notFoundOr(w, err, "get post") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"post": b, "minutes": readingMinutes(b.Body)})
}
