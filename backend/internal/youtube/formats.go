package youtube

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
)

var (
	ErrLive     = errors.New("Live videos stay on YouTube.")
	ErrNoTracks = errors.New("This video has no separate video and audio tracks to play.")
)

type ByteSpan struct {
	Start int64
	End   int64
}

func (s *ByteSpan) UnmarshalJSON(data []byte) error {
	var raw struct {
		Start json.RawMessage `json:"start"`
		End   json.RawMessage `json:"end"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	start, err := parseFlexInt(raw.Start)
	if err != nil {
		return err
	}
	end, err := parseFlexInt(raw.End)
	if err != nil {
		return err
	}
	s.Start = start
	s.End = end
	return nil
}

func parseFlexInt(raw json.RawMessage) (int64, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return 0, errors.New("missing byte range")
	}
	if text[0] == '"' {
		var asString string
		if err := json.Unmarshal(raw, &asString); err != nil {
			return 0, err
		}
		text = asString
	}
	if strings.Contains(text, ".") {
		value, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return 0, err
		}
		return int64(value), nil
	}
	return strconv.ParseInt(text, 10, 64)
}

type HTTPHeaders map[string]string

func (h *HTTPHeaders) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := make(HTTPHeaders, len(raw))
	for key, value := range raw {
		text, ok := value.(string)
		if ok {
			out[key] = text
		}
	}
	*h = out
	return nil
}

type Format struct {
	URL       string      `json:"url"`
	Ext       string      `json:"ext"`
	VCodec    string      `json:"vcodec"`
	ACodec    string      `json:"acodec"`
	Width     int         `json:"width"`
	Height    int         `json:"height"`
	FPS       float64     `json:"fps"`
	TBR       float64     `json:"tbr"`
	VBR       float64     `json:"vbr"`
	ABR       float64     `json:"abr"`
	Protocol  string      `json:"protocol"`
	Container string      `json:"container"`
	Init      *ByteSpan   `json:"init_range"`
	Index     *ByteSpan   `json:"index_range"`
	Headers   HTTPHeaders `json:"http_headers"`
}

type Pair struct {
	Video Format
	Audio Format
}

type Info struct {
	Title    string   `json:"title"`
	Duration float64  `json:"duration"`
	IsLive   bool     `json:"is_live"`
	Formats  []Format `json:"formats"`
}

func Select(info Info) (video Format, audio Format, err error) {
	pairs, err := Pairs(info)
	if err != nil {
		return Format{}, Format{}, err
	}
	return pairs[0].Video, pairs[0].Audio, nil
}

func Pairs(info Info) ([]Pair, error) {
	if info.IsLive {
		return nil, ErrLive
	}
	grouped := map[string][]Format{}
	for _, format := range info.Formats {
		if !playableDASH(format) {
			continue
		}
		kind := container(format.Ext)
		if kind == "" || (!isVideo(format) && !isAudio(format)) {
			continue
		}
		grouped[kind] = append(grouped[kind], format)
	}
	var pairs []Pair
	for _, kind := range []string{"mp4", "webm"} {
		videoTrack, audioTrack, ok := bestPair(grouped[kind])
		if !ok {
			continue
		}
		pairs = append(pairs, Pair{Video: videoTrack, Audio: audioTrack})
	}
	if len(pairs) == 0 {
		return nil, ErrNoTracks
	}
	sortPairs(pairs)
	return pairs, nil
}

func sortPairs(pairs []Pair) {
	for i := 1; i < len(pairs); i++ {
		for j := i; j > 0; j-- {
			better := videoBetter(pairs[j].Video, pairs[j-1].Video) ||
				(videoSame(pairs[j].Video, pairs[j-1].Video) && audioKbps(pairs[j].Audio) > audioKbps(pairs[j-1].Audio))
			if !better {
				break
			}
			pairs[j], pairs[j-1] = pairs[j-1], pairs[j]
		}
	}
}

func playableDASH(format Format) bool {
	if !dashMarked(format) {
		return false
	}
	if format.Init != nil && format.Index != nil {
		if format.Init.End < format.Init.Start || format.Index.End < format.Index.Start {
			return false
		}
	}
	parsed, err := url.Parse(format.URL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return false
	}
	protocol := strings.ToLower(format.Protocol)
	if strings.Contains(protocol, "m3u8") || strings.Contains(protocol, "mhtml") {
		return false
	}
	return true
}

func dashMarked(format Format) bool {
	switch strings.ToLower(format.Container) {
	case "mp4_dash", "m4a_dash", "webm_dash":
		return true
	default:
		return format.Init != nil && format.Index != nil
	}
}

func container(ext string) string {
	switch strings.ToLower(ext) {
	case "mp4", "m4a":
		return "mp4"
	case "webm":
		return "webm"
	default:
		return ""
	}
}

func isVideo(format Format) bool {
	return presentCodec(format.VCodec) && !presentCodec(format.ACodec)
}

func isAudio(format Format) bool {
	return presentCodec(format.ACodec) && !presentCodec(format.VCodec)
}

func presentCodec(codec string) bool {
	codec = strings.TrimSpace(codec)
	return codec != "" && !strings.EqualFold(codec, "none")
}

func bestPair(formats []Format) (Format, Format, bool) {
	var video Format
	var audio Format
	haveVideo := false
	haveAudio := false
	for _, format := range formats {
		if isVideo(format) && (!haveVideo || videoBetter(format, video)) {
			video = format
			haveVideo = true
		}
		if isAudio(format) && (!haveAudio || audioKbps(format) > audioKbps(audio)) {
			audio = format
			haveAudio = true
		}
	}
	if !haveVideo || !haveAudio {
		return Format{}, Format{}, false
	}
	return video, audio, true
}

func videoBetter(a, b Format) bool {
	if a.Height != b.Height {
		return a.Height > b.Height
	}
	if a.FPS != b.FPS {
		return a.FPS > b.FPS
	}
	return videoKbps(a) > videoKbps(b)
}

func videoSame(a, b Format) bool {
	return a.Height == b.Height && a.FPS == b.FPS && videoKbps(a) == videoKbps(b)
}

func videoKbps(format Format) float64 {
	if format.VBR > 0 {
		return format.VBR
	}
	return format.TBR
}

func audioKbps(format Format) float64 {
	if format.ABR > 0 {
		return format.ABR
	}
	return format.TBR
}

func MimeType(format Format) string {
	if isVideo(format) {
		if container(format.Ext) == "webm" {
			return "video/webm"
		}
		return "video/mp4"
	}
	if container(format.Ext) == "webm" {
		return "audio/webm"
	}
	return "audio/mp4"
}

func Bandwidth(format Format) int64 {
	kbps := format.TBR
	if isVideo(format) && format.VBR > 0 {
		kbps = format.VBR
	}
	if isAudio(format) && format.ABR > 0 {
		kbps = format.ABR
	}
	if kbps <= 0 {
		return 1
	}
	return int64(math.Round(kbps * 1000))
}

func DashCodec(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "vp9", "vp09":
		return "vp9"
	case "vp9.2":
		return "vp09.02.51.08"
	case "av1", "av01":
		return "av01.0.05M.08"
	case "avc1", "h264":
		return "avc1.4d401f"
	case "opus":
		return "opus"
	case "mp4a", "aac":
		return "mp4a.40.2"
	default:
		return codec
	}
}
