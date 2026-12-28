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
	handler := withCORS(&routerHandler{rules: rules}, map[string]struct{}{"https://jeetul.com": {}}, nil, nil)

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

func TestIsOriginAllowedCloudflarePreviewHosts(t *testing.T) {
	origins := map[string]struct{}{
		"https://portfolio.jeetulsamaiya-js.workers.dev": {},
	}
	suffixes := []string{"-portfolio.jeetulsamaiya-js.workers.dev"}

	allowed := []string{
		"https://2835dcec-portfolio.jeetulsamaiya-js.workers.dev",
		"https://fix-reveal-tall-content-mobile-portfolio.jeetulsamaiya-js.workers.dev",
		"https://portfolio.jeetulsamaiya-js.workers.dev",
	}
	for _, origin := range allowed {
		if !isOriginAllowed(origin, origins, nil, suffixes) {
			t.Errorf("expected %q to be allowed", origin)
		}
	}

	denied := []string{
		"https://other.jeetulsamaiya-js.workers.dev",
		"https://-portfolio.jeetulsamaiya-js.workers.dev",
		"https://a.b-portfolio.jeetulsamaiya-js.workers.dev",
		"https://2835dcec-portfolio.jeetulsamaiya-js.workers.dev.evil.com",
		"https://2835dcec-portfolio.evil.com",
		"http://2835dcec-portfolio.jeetulsamaiya-js.workers.dev",
	}
	for _, origin := range denied {
		if isOriginAllowed(origin, origins, nil, suffixes) {
			t.Errorf("expected %q to be denied", origin)
		}
	}
}
