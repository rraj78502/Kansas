package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSparrow(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm() //nolint:errcheck
		got = map[string]string{"token": r.PostForm.Get("token"), "from": r.PostForm.Get("from"), "to": r.PostForm.Get("to"), "text": r.PostForm.Get("text")}
		if got["token"] != "good" {
			w.WriteHeader(403)
			w.Write([]byte(`{"response":"Invalid Token","response_code":1002}`)) //nolint:errcheck
			return
		}
		w.Write([]byte(`{"count":1,"response_code":200}`)) //nolint:errcheck
	}))
	defer srv.Close()
	if (&Sparrow{}).Configured() || (&Sparrow{Token: "x"}).Configured() {
		t.Fatal("configured without token and sender")
	}
	s := &Sparrow{Token: "good", From: "Kansas", URL: srv.URL}
	if err := s.Send(context.Background(), "9841000000", "Hi & bye"); err != nil {
		t.Fatal(err)
	}
	if got["from"] != "Kansas" || got["to"] != "9841000000" || got["text"] != "Hi & bye" {
		t.Fatalf("form: %v", got)
	}
	s.Token = "bad"
	if err := s.Send(context.Background(), "9841000000", "x"); err == nil || !strings.Contains(err.Error(), "Invalid Token") || strings.Contains(err.Error(), "bad") {
		t.Fatalf("error: %v", err)
	}
}
