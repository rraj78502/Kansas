package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SMSSender sends one text message to one Nepali mobile number (10 digits).
type SMSSender interface {
	Configured() bool
	Send(ctx context.Context, to, text string) error
}

// Sparrow sends through Sparrow SMS (docs.sparrowsms.com): a POST of token,
// from, to and text to the v2 endpoint.
type Sparrow struct {
	Token string
	From  string // the sender identity Sparrow gave the account
	// URL overrides the endpoint (tests). Default https://api.sparrowsms.com/v2/sms/
	URL    string
	Client *http.Client
}

func (s *Sparrow) Configured() bool { return s != nil && s.Token != "" && s.From != "" }

func (s *Sparrow) Send(ctx context.Context, to, text string) error {
	if !s.Configured() {
		return errors.New("SMS is not configured")
	}
	endpoint := s.URL
	if endpoint == "" {
		endpoint = "https://api.sparrowsms.com/v2/sms/"
	}
	form := url.Values{"token": {s.Token}, "from": {s.From}, "to": {to}, "text": {text}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("sms: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode/100 == 2 {
		return nil
	}
	var out struct {
		Response any `json:"response"`
	}
	if json.Unmarshal(raw, &out) == nil && out.Response != nil {
		return fmt.Errorf("sms provider: %v (HTTP %d)", out.Response, res.StatusCode)
	}
	return fmt.Errorf("sms provider: HTTP %d", res.StatusCode)
}
