package youtube

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestSelectPrefersHigherVideoAndMatchingAudio(t *testing.T) {
	info := Info{Formats: []Format{
		videoFormat("mp4", "avc1.640028", 720, 30, 2000, "https://v.example/mp4-720"),
		audioFormat("m4a", "mp4a.40.2", 128, "https://a.example/aac"),
		videoFormat("webm", "vp09.00.51.08", 1080, 60, 5000, "https://v.example/webm-1080"),
		videoFormat("webm", "vp09.00.41.08", 1080, 30, 8000, "https://v.example/webm-1080-30"),
		audioFormat("webm", "opus", 160, "https://a.example/opus"),
		audioFormat("webm", "opus", 50, "https://a.example/opus-low"),
		{
			URL: "https://v.example/both", Ext: "mp4", VCodec: "avc1.640028", ACodec: "mp4a.40.2",
			Height: 2160, FPS: 60, VBR: 20000, Protocol: "https",
			Init: &ByteSpan{Start: 0, End: 10}, Index: &ByteSpan{Start: 11, End: 20},
		},
		{
			URL: "https://v.example/hls", Ext: "mp4", VCodec: "avc1.640028", ACodec: "none",
			Height: 2160, Protocol: "m3u8_native",
			Init: &ByteSpan{Start: 0, End: 10}, Index: &ByteSpan{Start: 11, End: 20},
		},
		{
			URL: "https://v.example/norange", Ext: "webm", VCodec: "vp9", ACodec: "none", Height: 4320,
		},
	}}

	video, audio, err := Select(info)
	if err != nil {
		t.Fatal(err)
	}
	if video.URL != "https://v.example/webm-1080" {
		t.Fatalf("video url %s", video.URL)
	}
	if audio.URL != "https://a.example/opus" {
		t.Fatalf("audio url %s", audio.URL)
	}
	if MimeType(video) != "video/webm" || MimeType(audio) != "audio/webm" {
		t.Fatalf("mime %s %s", MimeType(video), MimeType(audio))
	}
	if Bandwidth(audio) != 160000 {
		t.Fatalf("bandwidth %d", Bandwidth(audio))
	}
}

func TestSelectFallsBackWhenBestContainerHasNoAudio(t *testing.T) {
	info := Info{Formats: []Format{
		videoFormat("webm", "vp9", 1080, 30, 4000, "https://v.example/webm"),
		videoFormat("mp4", "avc1.640028", 720, 30, 1500, "https://v.example/mp4"),
		audioFormat("m4a", "mp4a.40.2", 128, "https://a.example/aac"),
	}}
	video, audio, err := Select(info)
	if err != nil {
		t.Fatal(err)
	}
	if video.URL != "https://v.example/mp4" || audio.URL != "https://a.example/aac" {
		t.Fatalf("got %s %s", video.URL, audio.URL)
	}
}

func TestSelectRejectsLiveAndMissingPairs(t *testing.T) {
	_, _, err := Select(Info{IsLive: true})
	if !errors.Is(err, ErrLive) {
		t.Fatalf("live error %v", err)
	}
	_, _, err = Select(Info{Formats: []Format{
		videoFormat("webm", "vp9", 720, 30, 1000, "https://v.example/only"),
	}})
	if !errors.Is(err, ErrNoTracks) {
		t.Fatalf("missing audio error %v", err)
	}
}

func TestFormatJSONRanges(t *testing.T) {
	const raw = `{
		"url": "https://rr.example/videoplayback?expire=1893456000",
		"ext": "webm",
		"vcodec": "vp9",
		"acodec": "none",
		"height": 1080,
		"fps": 30,
		"protocol": "https",
		"init_range": {"start": "0", "end": "740"},
		"index_range": {"start": 741, "end": 1232},
		"http_headers": {"User-Agent": "yt", "Accept-Language": "en"}
	}`
	var format Format
	if err := json.Unmarshal([]byte(raw), &format); err != nil {
		t.Fatal(err)
	}
	if format.Init == nil || format.Init.Start != 0 || format.Init.End != 740 {
		t.Fatalf("init %#v", format.Init)
	}
	if format.Index == nil || format.Index.Start != 741 || format.Index.End != 1232 {
		t.Fatalf("index %#v", format.Index)
	}
	if format.Headers["User-Agent"] != "yt" {
		t.Fatalf("headers %#v", format.Headers)
	}
	if DashCodec(format.VCodec) != "vp9" {
		t.Fatalf("codec %s", DashCodec(format.VCodec))
	}
	if DashCodec("vp09.00.51.08.01.01.01.01") != "vp09.00.51.08.01.01.01.01" {
		t.Fatal("full codec string should pass through")
	}
}

func videoFormat(ext, codec string, height int, fps, kbps float64, rawURL string) Format {
	return Format{
		URL: rawURL, Ext: ext, VCodec: codec, ACodec: "none",
		Width: height * 16 / 9, Height: height, FPS: fps, VBR: kbps, Protocol: "https",
		Init: &ByteSpan{Start: 0, End: 100}, Index: &ByteSpan{Start: 101, End: 400},
	}
}

func audioFormat(ext, codec string, kbps float64, rawURL string) Format {
	return Format{
		URL: rawURL, Ext: ext, VCodec: "none", ACodec: codec, ABR: kbps, Protocol: "https",
		Init: &ByteSpan{Start: 0, End: 50}, Index: &ByteSpan{Start: 51, End: 80},
	}
}
