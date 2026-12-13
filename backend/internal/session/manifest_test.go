package session

import (
	"strings"
	"testing"
)

func TestManifestPointsAtSessionTracks(t *testing.T) {
	video := Track{
		URL:      "https://rr.googlevideo.com/videoplayback?id=secret",
		MimeType: "video/webm", Codecs: "vp09.00.51.08", Bandwidth: 5000000,
		Width: 1920, Height: 1080, InitStart: 0, InitEnd: 740, IndexStart: 741, IndexEnd: 1232,
	}
	audio := Track{
		URL:      "https://rr.googlevideo.com/videoplayback?id=audio-secret",
		MimeType: "audio/webm", Codecs: "opus", Bandwidth: 160000,
		InitStart: 0, InitEnd: 100, IndexStart: 101, IndexEnd: 180,
	}
	body, err := Manifest(212.5, video, audio)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		`mediaPresentationDuration="PT212.500S"`,
		`mimeType="video/webm"`,
		`codecs="vp09.00.51.08"`,
		`<BaseURL>video</BaseURL>`,
		`<BaseURL>audio</BaseURL>`,
		`indexRange="741-1232"`,
		`range="0-740"`,
		`mimeType="audio/webm"`,
		`codecs="opus"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("manifest missing %s\n%s", want, text)
		}
	}
	if strings.Contains(text, "googlevideo") || strings.Contains(text, "secret") {
		t.Fatalf("manifest leaked an upstream address\n%s", text)
	}
}
