package notify

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Push is a notification shown by the browser.
type Push struct {
	Title string
	Body  string
	Link  string // absolute https URL opened on click; optional
	Icon  string // absolute URL; optional
}

// Pusher delivers a push notification to one browser.
type Pusher interface {
	Configured() bool
	Send(ctx context.Context, token string, p Push) error
}

// ErrTokenGone means the browser unsubscribed or the token expired; delete it.
var ErrTokenGone = errors.New("push token no longer valid")

// FCM sends notifications with the Firebase Cloud Messaging HTTP v1 API,
// authenticating as a service account.
type FCM struct {
	ProjectID   string
	ClientEmail string
	TokenURI    string
	key         *rsa.PrivateKey
	// Endpoint overrides https://fcm.googleapis.com (tests).
	Endpoint string
	Client   *http.Client

	mu      sync.Mutex
	access  string
	expires time.Time
}

// LoadFCM reads a Firebase service account JSON file
// (Firebase console → Project settings → Service accounts → Generate new private key).
func LoadFCM(path string) (*FCM, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sa struct {
		Type        string `json:"type"`
		ProjectID   string `json:"project_id"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal(raw, &sa); err != nil {
		return nil, fmt.Errorf("service account file: %w", err)
	}
	if sa.Type != "service_account" || sa.ProjectID == "" || sa.ClientEmail == "" || sa.PrivateKey == "" {
		return nil, errors.New("service account file: not a service account key")
	}
	key, err := parseRSAKey(sa.PrivateKey)
	if err != nil {
		return nil, err
	}
	if sa.TokenURI == "" {
		sa.TokenURI = "https://oauth2.googleapis.com/token"
	}
	return &FCM{ProjectID: sa.ProjectID, ClientEmail: sa.ClientEmail, TokenURI: sa.TokenURI, key: key}, nil
}

// NewFCMWithKey builds a sender from parts (tests).
func NewFCMWithKey(projectID, clientEmail, tokenURI string, key *rsa.PrivateKey) *FCM {
	return &FCM{ProjectID: projectID, ClientEmail: clientEmail, TokenURI: tokenURI, key: key}
}

func parseRSAKey(p string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(p))
	if block == nil {
		return nil, errors.New("service account file: private_key is not PEM")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("service account file: private_key is not RSA")
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

func (f *FCM) Configured() bool { return f != nil && f.key != nil }

func (f *FCM) client() *http.Client {
	if f.Client != nil {
		return f.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// token returns a cached OAuth access token, fetching a new one when needed.
func (f *FCM) token(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.access != "" && time.Until(f.expires) > 2*time.Minute {
		return f.access, nil
	}
	now := time.Now()
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{
		"iss":   f.ClientEmail,
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud":   f.TokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	unsigned := header + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {unsigned + "." + enc.EncodeToString(sig)},
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, f.TokenURI, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := f.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("fcm auth: %w", err)
	}
	defer res.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error_description"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out)
	if res.StatusCode != http.StatusOK || out.AccessToken == "" {
		return "", fmt.Errorf("fcm auth: %s %s", res.Status, out.Error)
	}
	f.access = out.AccessToken
	f.expires = now.Add(time.Duration(out.ExpiresIn) * time.Second)
	return f.access, nil
}

// Send delivers p to one browser token. It returns ErrTokenGone when the
// token should be deleted.
func (f *FCM) Send(ctx context.Context, token string, p Push) error {
	access, err := f.token(ctx)
	if err != nil {
		return err
	}
	webNotification := map[string]any{"title": p.Title, "body": p.Body}
	if p.Icon != "" {
		webNotification["icon"] = p.Icon
	}
	webpush := map[string]any{"notification": webNotification}
	if strings.HasPrefix(p.Link, "https://") {
		webpush["fcm_options"] = map[string]string{"link": p.Link}
	}
	body, _ := json.Marshal(map[string]any{"message": map[string]any{
		"token":        token,
		"notification": map[string]string{"title": p.Title, "body": p.Body},
		"data":         map[string]string{"link": p.Link},
		"webpush":      webpush,
	}})
	endpoint := f.Endpoint
	if endpoint == "" {
		endpoint = "https://fcm.googleapis.com"
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		endpoint+"/v1/projects/"+url.PathEscape(f.ProjectID)+"/messages:send", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	res, err := f.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		io.Copy(io.Discard, res.Body) //nolint:errcheck
		return nil
	}
	var e struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
	code := e.Error.Status
	for _, d := range e.Error.Details {
		if d.ErrorCode != "" {
			code = d.ErrorCode
		}
	}
	if res.StatusCode == http.StatusNotFound || code == "UNREGISTERED" ||
		(code == "INVALID_ARGUMENT" && strings.Contains(strings.ToLower(e.Error.Message), "registration token")) {
		return ErrTokenGone
	}
	if res.StatusCode == http.StatusUnauthorized {
		f.mu.Lock()
		f.access = ""
		f.mu.Unlock()
	}
	return fmt.Errorf("fcm: %s %s %s", res.Status, code, e.Error.Message)
}
