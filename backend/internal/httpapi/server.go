package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agsti/mytube/backend/internal/session"
	"github.com/agsti/mytube/backend/internal/youtube"
)

const (
	expiredMessage = "This play session expired. Press Play again."
	upstreamError  = "Could not reach the video host."
	busyMessage    = "The booth is busy. Try again in a moment."
	openMessage    = "Could not open that video."
	headerMessage  = "Could not read this video's media headers."
)

type Server struct {
	probe  youtube.Prober
	store  *session.Store
	client *http.Client
	sem    chan struct{}
	static string
	now    func() time.Time
}

func New(probe youtube.Prober, staticDir string) *Server {
	return &Server{
		probe: probe,
		store: session.NewStore(),
		client: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DisableCompression:    true,
				ResponseHeaderTimeout: 30 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("too many redirects")
				}
				return nil
			},
		},
		sem:    make(chan struct{}, 2),
		static: staticDir,
		now:    time.Now,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/sessions", s.create)
	mux.HandleFunc("GET /api/sessions/{id}/manifest.mpd", s.manifest)
	mux.HandleFunc("GET /api/sessions/{id}/video", s.proxyVideo)
	mux.HandleFunc("HEAD /api/sessions/{id}/video", s.proxyVideo)
	mux.HandleFunc("GET /api/sessions/{id}/audio", s.proxyAudio)
	mux.HandleFunc("HEAD /api/sessions/{id}/audio", s.proxyAudio)
	mux.HandleFunc("GET /api/health", s.health)
	if s.static != "" {
		mux.Handle("/", staticHandler(s.static))
	}
	return withSecurityHeaders(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, youtube.ErrEmpty.Error())
		return
	}
	if err := youtube.ValidateWatchURL(body.URL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	default:
		writeError(w, http.StatusTooManyRequests, busyMessage)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	info, err := s.probe.Probe(ctx, strings.TrimSpace(body.URL))
	if err != nil {
		var probeErr *youtube.ProbeError
		if errors.As(err, &probeErr) {
			writeError(w, http.StatusUnprocessableEntity, probeErr.Reason)
			return
		}
		log.Printf("probe failed: %v", err)
		writeError(w, http.StatusUnprocessableEntity, openMessage)
		return
	}
	pairs, err := youtube.Pairs(info)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	video, audio, indexed := s.indexPair(ctx, pairs)
	if !indexed {
		writeError(w, http.StatusUnprocessableEntity, headerMessage)
		return
	}
	id, err := newID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, openMessage)
		return
	}
	videoTrack := toTrack(video)
	audioTrack := toTrack(audio)
	sess := session.Session{
		ID:       id,
		Title:    info.Title,
		Duration: info.Duration,
		Video:    videoTrack,
		Audio:    audioTrack,
		Expires:  session.ExpiresAt(video.URL, audio.URL, s.now()),
	}
	s.store.Put(sess)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":       sess.ID,
		"title":    sess.Title,
		"duration": sess.Duration,
		"manifest": "/api/sessions/" + sess.ID + "/manifest.mpd",
		"video":    trackJSON(videoTrack),
		"audio":    trackJSON(audioTrack),
	})
}

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, expiredMessage)
		return
	}
	body, err := session.Manifest(sess.Duration, sess.Video, sess.Audio)
	if err != nil {
		writeError(w, http.StatusInternalServerError, openMessage)
		return
	}
	w.Header().Set("Content-Type", "application/dash+xml")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) proxyVideo(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, true)
}

func (s *Server) proxyAudio(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, false)
}

func (s *Server) proxy(w http.ResponseWriter, r *http.Request, video bool) {
	sess, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, expiredMessage)
		return
	}
	track := sess.Audio
	if video {
		track = sess.Video
	}
	upstream, err := http.NewRequestWithContext(r.Context(), r.Method, track.URL, nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, upstreamError)
		return
	}
	for key, value := range track.Headers {
		if skipUpstreamHeader(key) {
			continue
		}
		upstream.Header.Set(key, value)
	}
	if rng := r.Header.Get("Range"); rng != "" {
		upstream.Header.Set("Range", rng)
	}
	resp, err := s.client.Do(upstream)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		log.Printf("upstream fetch failed for session %s: %v", sess.ID, err)
		writeError(w, http.StatusBadGateway, upstreamError)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone {
		writeError(w, http.StatusBadGateway, expiredMessage)
		return
	}
	if resp.StatusCode >= 400 {
		writeError(w, http.StatusBadGateway, upstreamError)
		return
	}
	copyHeader(w.Header(), resp.Header, "Content-Type", "Content-Length", "Content-Range")
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", track.MimeType)
	}
	if resp.Header.Get("Accept-Ranges") != "" {
		w.Header().Set("Accept-Ranges", resp.Header.Get("Accept-Ranges"))
	} else {
		w.Header().Set("Accept-Ranges", "bytes")
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, resp.Body)
}

func (s *Server) indexPair(ctx context.Context, pairs []youtube.Pair) (youtube.Format, youtube.Format, bool) {
	for _, pair := range pairs {
		video, err := s.withRanges(ctx, pair.Video)
		if err != nil {
			log.Printf("video header: %v", err)
			continue
		}
		audio, err := s.withRanges(ctx, pair.Audio)
		if err != nil {
			log.Printf("audio header: %v", err)
			continue
		}
		return video, audio, true
	}
	return youtube.Format{}, youtube.Format{}, false
}

func (s *Server) withRanges(ctx context.Context, format youtube.Format) (youtube.Format, error) {
	if format.Init != nil && format.Index != nil {
		return format, nil
	}
	need := 8192
	for tries := 0; tries < 6; tries++ {
		data, err := s.fetchPrefix(ctx, format, need)
		if err != nil {
			return format, err
		}
		init, index, next, ok := youtube.ScanDASH(data)
		if ok {
			format.Init = &init
			format.Index = &index
			return format, nil
		}
		if next <= len(data) || next > 1<<20 {
			break
		}
		need = next
	}
	return format, errors.New("no segment index")
}

func (s *Server) fetchPrefix(ctx context.Context, format youtube.Format, n int) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, format.URL, nil)
	if err != nil {
		return nil, err
	}
	for key, value := range format.Headers {
		if skipUpstreamHeader(key) {
			continue
		}
		req.Header.Set(key, value)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", n-1))
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, int64(n)))
}

func toTrack(format youtube.Format) session.Track {
	codec := format.ACodec
	if youtubeCodecVideo(format) {
		codec = format.VCodec
	}
	headers := make(map[string]string, len(format.Headers))
	for key, value := range format.Headers {
		headers[key] = value
	}
	track := session.Track{
		URL:       format.URL,
		Headers:   headers,
		MimeType:  youtube.MimeType(format),
		Codecs:    youtube.DashCodec(codec),
		Bandwidth: youtube.Bandwidth(format),
		Width:     format.Width,
		Height:    format.Height,
	}
	if format.Init != nil {
		track.InitStart = format.Init.Start
		track.InitEnd = format.Init.End
	}
	if format.Index != nil {
		track.IndexStart = format.Index.Start
		track.IndexEnd = format.Index.End
	}
	return track
}

func youtubeCodecVideo(format youtube.Format) bool {
	return format.VCodec != "" && !strings.EqualFold(format.VCodec, "none")
}

func trackJSON(track session.Track) map[string]any {
	body := map[string]any{
		"codecs":   track.Codecs,
		"mimeType": track.MimeType,
		"bitrate":  track.Bandwidth,
	}
	if track.Width > 0 {
		body["width"] = track.Width
	}
	if track.Height > 0 {
		body["height"] = track.Height
	}
	return body
}

func newID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func skipUpstreamHeader(key string) bool {
	switch strings.ToLower(key) {
	case "accept-encoding", "connection", "content-length", "host", "range":
		return true
	default:
		return false
	}
}

func copyHeader(dst, src http.Header, keys ...string) {
	for _, key := range keys {
		if value := src.Get(key); value != "" {
			dst.Set(key, value)
		}
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	const policy = "default-src 'self'; connect-src 'self'; media-src 'self' blob:; img-src 'self' data:; script-src 'self'; style-src 'self'; font-src 'self'; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func staticHandler(dir string) http.Handler {
	root, err := filepath.Abs(dir)
	if err != nil {
		return http.NotFoundHandler()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(filepath.Clean("/"+r.URL.Path), "/")
		full := filepath.Join(root, rel)
		if full != root && !strings.HasPrefix(full, root+string(os.PathSeparator)) {
			http.NotFound(w, r)
			return
		}
		info, statErr := os.Stat(full)
		if statErr != nil || info.IsDir() {
			if rel == "" || !strings.Contains(filepath.Base(rel), ".") {
				w.Header().Set("Cache-Control", "no-cache")
				http.ServeFile(w, r, filepath.Join(root, "index.html"))
				return
			}
			http.NotFound(w, r)
			return
		}
		if filepath.Base(full) == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, full)
	})
}
