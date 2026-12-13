package youtube

import (
	"errors"
	"testing"
)

func TestValidateWatchURL(t *testing.T) {
	ok := []string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"https://youtube.com/watch?v=dQw4w9WgXcQ",
		"https://m.youtube.com/watch?v=dQw4w9WgXcQ",
		"https://music.youtube.com/watch?v=dQw4w9WgXcQ&list=PLabcdefghij",
		"http://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ",
		"https://www.youtube.com/embed/dQw4w9WgXcQ?start=10",
		"https://youtu.be/dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ?t=4",
		"  https://www.youtube.com/watch?v=dQw4w9WgXcQ  ",
	}
	for _, raw := range ok {
		if err := ValidateWatchURL(raw); err != nil {
			t.Errorf("ValidateWatchURL(%q) = %v", raw, err)
		}
	}

	if err := ValidateWatchURL(""); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty url error = %v", err)
	}
	notVideo := []string{
		"not a url",
		"https://example.com/watch?v=dQw4w9WgXcQ",
		"https://www.youtube.com/watch?v=short",
		"https://www.youtube.com/channel/UCuAXFkgsw1L7xaCfnd5JJOw",
		"https://user:pass@www.youtube.com/watch?v=dQw4w9WgXcQ",
		"ftp://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"https://youtu.be/",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ/extra",
	}
	for _, raw := range notVideo {
		if err := ValidateWatchURL(raw); !errors.Is(err, ErrNotVideo) {
			t.Errorf("ValidateWatchURL(%q) = %v, want not a video", raw, err)
		}
	}

	playlists := []string{
		"https://www.youtube.com/playlist?list=PLabcdefghij",
		"https://www.youtube.com/watch?list=PLabcdefghij",
	}
	for _, raw := range playlists {
		if err := ValidateWatchURL(raw); !errors.Is(err, ErrPlaylist) {
			t.Errorf("ValidateWatchURL(%q) = %v, want playlist", raw, err)
		}
	}
}
