package manager

import (
	"net/http"
	"testing"
	"time"
)

func TestParseRateLimitHeader(t *testing.T) {
	tests := []struct {
		header     string
		wantVal    int
		wantWindow int
	}{
		{"100;w=3600", 100, 3600},
		{"200; w=21600", 200, 21600},
		{"85;W=3600", 85, 3600},
		{"0;w=3600", 0, 3600},
		{"100", 100, 0},
	}

	for _, tc := range tests {
		val, win := parseRateLimitHeader(tc.header)
		if val != tc.wantVal || win != tc.wantWindow {
			t.Errorf("parseRateLimitHeader(%q) = (%d, %d); want (%d, %d)",
				tc.header, val, win, tc.wantVal, tc.wantWindow)
		}
	}
}

func TestParseDockerHubRateLimitHeadersAndWindowTracking(t *testing.T) {
	tracker := &dockerHubWindowTracker{states: make(map[string]*dockerHubQuotaState)}
	t0 := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	// 1. Full quota -> no estimated reset needed, window parsed
	hFull := http.Header{}
	hFull.Set("RateLimit-Limit", "100;w=3600")
	hFull.Set("RateLimit-Remaining", "100;w=3600")
	hFull.Set("Docker-RateLimit-Source", "203.0.113.10")

	res, err := parseDockerHubRateLimitHeaders(hFull, t0, tracker)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Limit != 100 || res.Remaining != 100 || res.WindowSeconds != 3600 || res.Source != "203.0.113.10" {
		t.Fatalf("unexpected parsed result: %+v", res)
	}
	if res.EstimatedReset != nil {
		t.Fatalf("expected nil EstimatedReset when quota is full, got %v", res.EstimatedReset)
	}

	// 2. Quota drops to 85 at t0 + 5m -> EstimatedReset should be t0 + 65m
	t1 := t0.Add(5 * time.Minute)
	hReduced := http.Header{}
	hReduced.Set("RateLimit-Limit", "100;w=3600")
	hReduced.Set("RateLimit-Remaining", "85;w=3600")
	hReduced.Set("Docker-RateLimit-Source", "203.0.113.10")

	res, err = parseDockerHubRateLimitHeaders(hReduced, t1, tracker)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.EstimatedReset == nil || !res.EstimatedReset.Equal(t1.Add(time.Hour)) {
		t.Fatalf("expected EstimatedReset=%v, got %v", t1.Add(time.Hour), res.EstimatedReset)
	}

	// 3. Re-check 15m later with same remaining -> EstimatedReset must stay anchored at t1 + 1h (not slide forward!)
	t2 := t1.Add(15 * time.Minute)
	res, err = parseDockerHubRateLimitHeaders(hReduced, t2, tracker)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.EstimatedReset == nil || !res.EstimatedReset.Equal(t1.Add(time.Hour)) {
		t.Fatalf("expected anchored EstimatedReset=%v, got %v", t1.Add(time.Hour), res.EstimatedReset)
	}

	// 4. Explicit Retry-After header takes precedence
	hRetry := http.Header{}
	hRetry.Set("RateLimit-Limit", "100;w=3600")
	hRetry.Set("RateLimit-Remaining", "0;w=3600")
	hRetry.Set("Retry-After", "900")
	res, err = parseDockerHubRateLimitHeaders(hRetry, t2, tracker)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Reset != 900 || res.EstimatedReset == nil || !res.EstimatedReset.Equal(t2.Add(900*time.Second)) {
		t.Fatalf("expected explicit Retry-After reset=900, got %+v", res)
	}
}
