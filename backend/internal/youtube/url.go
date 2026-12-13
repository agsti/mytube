package youtube

import (
	"errors"
	"net/url"
	"strings"
)

var (
	ErrEmpty    = errors.New("Paste a video link.")
	ErrNotVideo = errors.New("That is not a YouTube video link.")
	ErrPlaylist = errors.New("Paste a single video link.")
)

func ValidateWatchURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ErrEmpty
	}
	if len(raw) > 2048 {
		return ErrNotVideo
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil {
		return ErrNotVideo
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	default:
		return ErrNotVideo
	}
	host := strings.ToLower(parsed.Hostname())
	if !allowedHost(host) {
		return ErrNotVideo
	}
	path := strings.TrimSuffix(parsed.EscapedPath(), "/")
	if strings.Contains(strings.ToLower(path), "/playlist") {
		return ErrPlaylist
	}
	if host == "youtu.be" || host == "www.youtu.be" {
		id := strings.TrimPrefix(path, "/")
		if strings.Contains(id, "/") || !validID(id) {
			return ErrNotVideo
		}
		return nil
	}
	switch {
	case path == "/watch":
		if validID(parsed.Query().Get("v")) {
			return nil
		}
		if parsed.Query().Get("list") != "" {
			return ErrPlaylist
		}
		return ErrNotVideo
	case strings.HasPrefix(path, "/shorts/"):
		id := strings.TrimPrefix(path, "/shorts/")
		if strings.Contains(id, "/") || !validID(id) {
			return ErrNotVideo
		}
		return nil
	case strings.HasPrefix(path, "/embed/"):
		id := strings.TrimPrefix(path, "/embed/")
		if strings.Contains(id, "/") || !validID(id) {
			return ErrNotVideo
		}
		return nil
	default:
		if parsed.Query().Get("list") != "" {
			return ErrPlaylist
		}
		return ErrNotVideo
	}
}

func allowedHost(host string) bool {
	switch host {
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be", "www.youtu.be":
		return true
	default:
		return false
	}
}

func validID(id string) bool {
	if len(id) != 11 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}
