package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"
)

func TestProxyAddsGatewayTimingAndExposesIt(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server-Timing", `app;dur=1.0, db;dur=0.5;desc="1 query"`)
		w.Header().Set("Access-Control-Expose-Headers", "X-Should-Be-Stripped")
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	target, _ := url.Parse(upstream.URL)
	rules := []compiledRule{{matchType: matchPrefix, prefix: "/", proxy: newProxy(target)}}
	handler := withCORS(&routerHandler{rules: rules}, map[string]struct{}{"https://jeetul.com": {}}, nil)

	req := httptest.NewRequest(http.MethodGet, "/apis/core/tags", nil)
	req.Header.Set("Origin", "https://jeetul.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	timings := rec.Result().Header.Values("Server-Timing")
	if len(timings) != 2 || timings[0] != `app;dur=1.0, db;dur=0.5;desc="1 query"` {
		t.Fatalf("upstream Server-Timing should pass through first, got %q", timings)
	}
	if !regexp.MustCompile(`^gateway;dur=\d+\.\d$`).MatchString(timings[1]) {
		t.Fatalf("gateway entry malformed: %q", timings[1])
	}
	if got := rec.Result().Header.Get("Access-Control-Expose-Headers"); got != "X-Response-Time, X-Start-Time, X-End-Time, Server-Timing" {
		t.Fatalf("expose headers = %q", got)
	}
}
