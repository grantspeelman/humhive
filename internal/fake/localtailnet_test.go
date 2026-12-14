package fake

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer is a bytes.Buffer safe to write from Serve's goroutine while
// the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestLocalTailnetServesOverHTTPSAtItsDomain(t *testing.T) {
	var out syncBuffer
	node := NewLocalTailnet(&out)
	if node.Domain() != "" {
		t.Fatalf("Domain() = %q before serving, want none", node.Domain())
	}
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		served <- node.Serve(ctx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "hello from "+r.Host)
		}))
	}()

	deadline := time.Now().Add(10 * time.Second)
	for node.Domain() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	domain := node.Domain()
	if !regexp.MustCompile(`^127\.0\.0\.1:\d+$`).MatchString(domain) {
		t.Fatalf("Domain() = %q, want 127.0.0.1:<port>", domain)
	}
	if want := "humhive: on the local test tailnet; the store page is at https://" + domain + "/\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	res, err := client.Get("https://" + domain + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	client.CloseIdleConnections()
	if string(body) != "hello from "+domain {
		t.Errorf("GET / = %q, want the handler's reply", body)
	}

	cancel()
	if err := <-served; !errors.Is(err, context.Canceled) {
		t.Errorf("Serve = %v, want context.Canceled", err)
	}
	if strings.Contains(out.String(), "on the local tailnet:") {
		t.Errorf("the server logged an error: %s", out.String())
	}
}
