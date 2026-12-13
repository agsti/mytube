package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/agsti/mytube/backend/internal/youtube"
)

type fakeProbe struct {
	info youtube.Info
	err  error
}

func (f fakeProbe) Probe(context.Context, string) (youtube.Info, error) {
	return f.info, f.err
}

func TestCreateSessionHidesUpstreamAddresses(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Range"); got != "bytes=0-3" {
			t.Errorf("range %q", got)
		}
		if got := r.Header.Get("User-Agent"); got != "booth-test" {
			t.Errorf("user agent %q", got)
		}
		if got := r.Header.Get("Accept-Encoding"); got != "" {
			t.Errorf("accept-encoding was forwarded: %q", got)
		}
		http.SetCookie(w, &http.Cookie{Name: "secret", Value: "nope"})
		w.Header().Set("Content-Type", "video/webm")
		w.Header().Set("Content-Range", "bytes 0-3/10")
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("w00t"))
	}))
	t.Cleanup(upstream.Close)

	video := sampleVideo(upstream.URL + "/video")
	audio := sampleAudio(upstream.URL + "/audio")
	api := New(fakeProbe{info: youtube.Info{
		Title:    "Booth test",
		Duration: 12,
		Formats:  []youtube.Format{video, audio},
	}}, "")

	create := httptest.NewRequest(http.MethodPost, "/api/sessions", strings.NewReader(`{"url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ"}`))
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, create)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status %d body %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "videoplayback") || strings.Contains(rec.Body.String(), upstream.URL) {
		t.Fatalf("response leaked upstream address: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"title":"Booth test"`) {
		t.Fatalf("body %s", rec.Body.String())
	}
	manifestPath := between(rec.Body.String(), `"manifest":"`, `"`)

	manifest := httptest.NewRequest(http.MethodGet, manifestPath, nil)
	manifestRec := httptest.NewRecorder()
	api.Handler().ServeHTTP(manifestRec, manifest)
	if manifestRec.Code != http.StatusOK {
		t.Fatalf("manifest %d %s", manifestRec.Code, manifestRec.Body.String())
	}
	if strings.Contains(manifestRec.Body.String(), upstream.URL) || strings.Contains(manifestRec.Body.String(), "googlevideo") {
		t.Fatalf("manifest leaked upstream address: %s", manifestRec.Body.String())
	}
	if !strings.Contains(manifestRec.Header().Get("Content-Security-Policy"), "connect-src 'self'") {
		t.Fatalf("csp %s", manifestRec.Header().Get("Content-Security-Policy"))
	}

	id := strings.TrimSuffix(strings.TrimPrefix(manifestPath, "/api/sessions/"), "/manifest.mpd")
	proxy := httptest.NewRequest(http.MethodGet, "/api/sessions/"+id+"/video", nil)
	proxy.Header.Set("Range", "bytes=0-3")
	proxyRec := httptest.NewRecorder()
	api.Handler().ServeHTTP(proxyRec, proxy)
	if proxyRec.Code != http.StatusPartialContent {
		t.Fatalf("proxy %d %s", proxyRec.Code, proxyRec.Body.String())
	}
	if proxyRec.Body.String() != "w00t" {
		t.Fatalf("proxy body %q", proxyRec.Body.String())
	}
	if proxyRec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("forwarded cookie %s", proxyRec.Header().Get("Set-Cookie"))
	}
}

func TestRejectedLinksAndMissingSession(t *testing.T) {
	api := New(fakeProbe{}, "")
	cases := []struct {
		body   string
		status int
		want   string
	}{
		{`{"url":""}`, http.StatusBadRequest, "Paste a video link."},
		{`{"url":"https://www.youtube.com/playlist?list=PLabcdefghij"}`, http.StatusBadRequest, "Paste a single video link."},
		{`not-json`, http.StatusBadRequest, "Paste a video link."},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/sessions", strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		api.Handler().ServeHTTP(rec, req)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("body %s -> %d %s", tc.body, rec.Code, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/sessions/missing/manifest.mpd", nil)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Press Play again") {
		t.Fatalf("missing session %d %s", rec.Code, rec.Body.String())
	}

	live := New(fakeProbe{info: youtube.Info{IsLive: true}}, "")
	req = httptest.NewRequest(http.MethodPost, "/api/sessions", strings.NewReader(`{"url":"https://youtu.be/dQw4w9WgXcQ"}`))
	rec = httptest.NewRecorder()
	live.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Live videos") {
		t.Fatalf("live %d %s", rec.Code, rec.Body.String())
	}
}

func TestUpstreamDenialBecomesRetry(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	}))
	t.Cleanup(upstream.Close)
	api := New(fakeProbe{info: youtube.Info{Formats: []youtube.Format{
		sampleVideo(upstream.URL),
		sampleAudio(upstream.URL),
	}}}, "")
	create := httptest.NewRequest(http.MethodPost, "/api/sessions", strings.NewReader(`{"url":"https://youtu.be/dQw4w9WgXcQ"}`))
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, create)
	if rec.Code != http.StatusCreated {
		t.Fatal(rec.Body.String())
	}
	id := between(rec.Body.String(), `"id":"`, `"`)
	proxy := httptest.NewRequest(http.MethodGet, "/api/sessions/"+id+"/audio", nil)
	proxyRec := httptest.NewRecorder()
	api.Handler().ServeHTTP(proxyRec, proxy)
	if proxyRec.Code != http.StatusBadGateway || !strings.Contains(proxyRec.Body.String(), "Press Play again") {
		t.Fatalf("proxy %d %s", proxyRec.Code, proxyRec.Body.String())
	}
}

func TestHealthAndStaticPage(t *testing.T) {
	dir := t.TempDir()
	if err := writeFile(dir+"/index.html", "<!doctype html><title>MyTube</title>"); err != nil {
		t.Fatal(err)
	}
	api := New(fakeProbe{}, dir)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "MyTube") {
		t.Fatalf("page %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "connect-src 'self'") {
		t.Fatal(rec.Header().Get("Content-Security-Policy"))
	}
	health := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	healthRec := httptest.NewRecorder()
	api.Handler().ServeHTTP(healthRec, health)
	if healthRec.Code != http.StatusOK || !strings.Contains(healthRec.Body.String(), `"status":"ok"`) {
		t.Fatalf("health %d %s", healthRec.Code, healthRec.Body.String())
	}
}

func sampleVideo(rawURL string) youtube.Format {
	return youtube.Format{
		URL: rawURL, Ext: "webm", VCodec: "vp09.00.51.08", ACodec: "none",
		Width: 1920, Height: 1080, FPS: 30, VBR: 4000, Protocol: "https",
		Init:    &youtube.ByteSpan{Start: 0, End: 10},
		Index:   &youtube.ByteSpan{Start: 11, End: 20},
		Headers: youtube.HTTPHeaders{"User-Agent": "booth-test", "Accept-Encoding": "gzip"},
	}
}

func sampleAudio(rawURL string) youtube.Format {
	return youtube.Format{
		URL: rawURL, Ext: "webm", VCodec: "none", ACodec: "opus", ABR: 160, Protocol: "https",
		Init:  &youtube.ByteSpan{Start: 0, End: 8},
		Index: &youtube.ByteSpan{Start: 9, End: 16},
	}
}

func between(text, start, end string) string {
	i := strings.Index(text, start)
	if i < 0 {
		return ""
	}
	text = text[i+len(start):]
	j := strings.Index(text, end)
	if j < 0 {
		return ""
	}
	return text[:j]
}

func writeFile(path, body string) error {
	return os.WriteFile(path, []byte(body), 0o644)
}
