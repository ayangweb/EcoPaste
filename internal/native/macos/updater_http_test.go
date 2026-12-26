//go:build darwin

package macos

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func updaterHTTPHeaderValues(header map[string][]string, name string) []string {
	for key, values := range header {
		if strings.EqualFold(key, name) {
			return values
		}
	}
	return nil
}

func TestUpdaterHTTPGetReturnsStatusHeadersAndBody(t *testing.T) {
	const payload = "version: 2.3.0\nmacos_arm64: EcoPaste.dmg\n"
	var requestCacheControl atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCacheControl.Store(r.Header.Get("Cache-Control"))
		w.Header().Set("Content-Type", "text/yaml")
		_, _ = io.WriteString(w, payload)
	}))
	defer server.Close()

	var body bytes.Buffer
	var loaded, total int64
	var progressCalls int
	status, header, err := UpdaterHTTP(context.Background(), server.URL+"/nsgo-update.yaml",
		map[string][]string{"Cache-Control": {"no-cache"}}, &body, func(l, tot int64) {
			progressCalls++
			loaded, total = l, tot
		})
	if err != nil {
		t.Fatalf("UpdaterHTTP: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if got := body.String(); got != payload {
		t.Fatalf("body = %q, want %q", got, payload)
	}
	if got := updaterHTTPHeaderValues(header, "Content-Type"); len(got) != 1 || got[0] != "text/yaml" {
		t.Fatalf("Content-Type header = %v, want [text/yaml]", got)
	}
	if got := requestCacheControl.Load(); got != "no-cache" {
		t.Fatalf("request Cache-Control = %v, want no-cache", got)
	}
	if progressCalls == 0 || loaded != int64(len(payload)) || total != int64(len(payload)) {
		t.Fatalf("progress = %d calls, loaded %d, total %d; want loaded and total %d",
			progressCalls, loaded, total, len(payload))
	}
}

func TestUpdaterHTTPReturnsRedirectWithoutFollowing(t *testing.T) {
	var targetHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/nsgo-update.yaml", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/nsgo-update.yaml", http.StatusFound)
	})
	mux.HandleFunc("/releases/nsgo-update.yaml", func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		_, _ = io.WriteString(w, "followed")
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	var body bytes.Buffer
	var progressCalls atomic.Int32
	status, header, err := UpdaterHTTP(context.Background(), server.URL+"/nsgo-update.yaml", nil, &body, func(int64, int64) {
		progressCalls.Add(1)
	})
	if err != nil {
		t.Fatalf("UpdaterHTTP: %v", err)
	}
	if status != http.StatusFound {
		t.Fatalf("status = %d, want 302", status)
	}
	if got := updaterHTTPHeaderValues(header, "Location"); len(got) != 1 || got[0] != "/releases/nsgo-update.yaml" {
		t.Fatalf("Location header = %v, want [/releases/nsgo-update.yaml]", got)
	}
	if body.Len() != 0 {
		t.Fatalf("body = %q, want empty for a redirect", body.String())
	}
	if targetHits.Load() != 0 {
		t.Fatalf("redirect target was requested %d times, want 0", targetHits.Load())
	}
	if progressCalls.Load() != 0 {
		t.Fatalf("progress was reported %d times for a redirect, want 0", progressCalls.Load())
	}
}

func TestUpdaterHTTPErrorStatusSkipsBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer server.Close()

	var body bytes.Buffer
	status, _, err := UpdaterHTTP(context.Background(), server.URL+"/missing", nil, &body, func(int64, int64) {
		t.Error("progress reported for an error status")
	})
	if err != nil {
		t.Fatalf("UpdaterHTTP: %v", err)
	}
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", status)
	}
	if body.Len() != 0 {
		t.Fatalf("body = %q, want empty for a 404", body.String())
	}
}

func TestUpdaterHTTPStopsWhenContextIsCanceled(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer func() {
		close(release)
		server.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err := UpdaterHTTP(ctx, server.URL+"/nsgo-update.yaml", nil, nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("UpdaterHTTP took %v to stop after cancellation", elapsed)
	}
}
