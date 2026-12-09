package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

var pushTokenRe = regexp.MustCompile(`^[A-Za-z0-9_:\-]+$`)

func validPushToken(t string) bool {
	return len(t) >= 20 && len(t) <= 4096 && pushTokenRe.MatchString(t)
}

func (s *Server) pushConfigured() bool { return s.cfg.Pusher != nil && s.cfg.Pusher.Configured() }

func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !validPushToken(req.Token) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid token."})
		return
	}
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	if err := s.store.SavePushToken(r.Context(), req.Token, ua); err != nil {
		s.serverError(w, "save push token", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if validPushToken(req.Token) {
		if err := s.store.DeletePushTokens(r.Context(), req.Token); err != nil {
			s.serverError(w, "delete push token", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminPush(w http.ResponseWriter, r *http.Request) {
	n, err := s.store.CountPushTokens(r.Context())
	if err != nil {
		s.serverError(w, "count push tokens", err)
		return
	}
	items, err := s.store.ListPushNotifications(r.Context(), 50)
	if err != nil {
		s.serverError(w, "list push", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": s.pushConfigured(), "subscribers": n, "items": items})
}

// pushLink turns the admin's link into an absolute https URL on the site, or
// any https URL. Empty means the notification opens the homepage.
func (s *Server) pushLink(link string) (stored, absolute string, ok bool) {
	link = strings.TrimSpace(link)
	base := strings.TrimRight(s.cfg.PublicURL, "/")
	switch {
	case link == "":
		return "", base + "/", true
	case strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//"):
		return link, base + link, true
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", "", false
	}
	return link, link, true
}

func (s *Server) sendPush(w http.ResponseWriter, r *http.Request) {
	if !s.pushConfigured() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Push notifications aren't set up on the server yet."})
		return
	}
	var req struct {
		Title string `json:"title"`
		Body  string `json:"body"`
		Link  string `json:"link"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Title, req.Body = strings.TrimSpace(req.Title), strings.TrimSpace(req.Body)
	fields := map[string]string{}
	if req.Title == "" {
		fields["title"] = "Enter a title."
	} else if utf8.RuneCountInString(req.Title) > 65 {
		fields["title"] = "Keep the title to 65 characters or fewer."
	}
	if req.Body == "" {
		fields["body"] = "Enter a message."
	} else if utf8.RuneCountInString(req.Body) > 240 {
		fields["body"] = "Keep the message to 240 characters or fewer."
	}
	link, abs, ok := s.pushLink(req.Link)
	if !ok {
		fields["link"] = "Use a page on this site (like /visa) or a full link starting with https://"
	}
	if len(fields) > 0 {
		fieldErrors(w, fields)
		return
	}
	tokens, err := s.store.ListPushTokens(r.Context())
	if err != nil {
		s.serverError(w, "list push tokens", err)
		return
	}
	if len(tokens) == 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Nobody has turned on notifications yet."})
		return
	}
	n, err := s.store.CreatePushNotification(r.Context(), store.PushNotification{
		Title: req.Title, Body: req.Body, Link: link, Recipients: len(tokens),
	}, currentUser(r).ID)
	if err != nil {
		s.serverError(w, "create push", err)
		return
	}
	icon := ""
	if strings.HasPrefix(s.cfg.PublicURL, "https://") {
		icon = strings.TrimRight(s.cfg.PublicURL, "/") + "/notification-icon.png"
	}
	go s.deliver(n.ID, tokens, notify.Push{Title: req.Title, Body: req.Body, Link: abs, Icon: icon})
	s.log.Info("push sending", "id", n.ID, "recipients", len(tokens), "user", currentUser(r).ID)
	writeJSON(w, http.StatusAccepted, n)
}

// deliver sends to every token with a few workers, removes dead tokens and
// records the result.
func (s *Server) deliver(id int64, tokens []string, p notify.Push) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var (
		mu        sync.Mutex
		delivered int
		failed    int
		gone      []string
		lastErr   error
		wg        sync.WaitGroup
	)
	jobs := make(chan string)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range jobs {
				err := s.cfg.Pusher.Send(ctx, t, p)
				mu.Lock()
				switch {
				case err == nil:
					delivered++
				case errors.Is(err, notify.ErrTokenGone):
					failed++
					gone = append(gone, t)
				default:
					failed++
					lastErr = err
				}
				mu.Unlock()
			}
		}()
	}
	for _, t := range tokens {
		jobs <- t
	}
	close(jobs)
	wg.Wait()

	if err := s.store.DeletePushTokens(ctx, gone...); err != nil {
		s.log.Error("delete dead push tokens", "err", err)
	}
	status := "sent"
	if delivered == 0 {
		status = "failed"
	}
	if lastErr != nil {
		s.log.Warn("push errors", "id", id, "err", lastErr)
	}
	if err := s.store.FinishPushNotification(ctx, id, delivered, failed, status); err != nil {
		s.log.Error("finish push", "err", err)
	}
	s.log.Info("push sent", "id", id, "delivered", delivered, "failed", failed, "removed", len(gone))
}
