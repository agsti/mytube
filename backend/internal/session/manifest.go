package session

import (
	"encoding/xml"
	"fmt"
	"strconv"
)

type Track struct {
	URL        string
	Headers    map[string]string
	MimeType   string
	Codecs     string
	Bandwidth  int64
	Width      int
	Height     int
	InitStart  int64
	InitEnd    int64
	IndexStart int64
	IndexEnd   int64
}

func Manifest(duration float64, video, audio Track) ([]byte, error) {
	doc := mpdDoc{
		Xmlns:     "urn:mpeg:dash:schema:mpd:2011",
		Type:      "static",
		Duration:  isoDuration(duration),
		MinBuffer: "PT1.500S",
		Profiles:  "urn:mpeg:dash:profile:isoff-on-demand:2011",
		Period: period{
			Sets: []adaptationSet{
				adaptation(video, "video", "video"),
				adaptation(audio, "audio", "audio"),
			},
		},
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}

func isoDuration(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	return "PT" + strconv.FormatFloat(seconds, 'f', 3, 64) + "S"
}

func adaptation(track Track, id, contentType string) adaptationSet {
	rep := representation{
		ID:        id,
		Bandwidth: track.Bandwidth,
		Codecs:    track.Codecs,
		Width:     track.Width,
		Height:    track.Height,
		BaseURL:   id,
		Base: segmentBase{
			IndexRange: fmt.Sprintf("%d-%d", track.IndexStart, track.IndexEnd),
			Initialization: initialization{
				Range: fmt.Sprintf("%d-%d", track.InitStart, track.InitEnd),
			},
		},
	}
	return adaptationSet{
		MimeType:       track.MimeType,
		ContentType:    contentType,
		Representation: rep,
	}
}

type mpdDoc struct {
	XMLName   xml.Name `xml:"MPD"`
	Xmlns     string   `xml:"xmlns,attr"`
	Type      string   `xml:"type,attr"`
	Duration  string   `xml:"mediaPresentationDuration,attr"`
	MinBuffer string   `xml:"minBufferTime,attr"`
	Profiles  string   `xml:"profiles,attr"`
	Period    period   `xml:"Period"`
}

type period struct {
	Sets []adaptationSet `xml:"AdaptationSet"`
}

type adaptationSet struct {
	MimeType       string         `xml:"mimeType,attr"`
	ContentType    string         `xml:"contentType,attr"`
	Representation representation `xml:"Representation"`
}

type representation struct {
	ID        string      `xml:"id,attr"`
	Bandwidth int64       `xml:"bandwidth,attr"`
	Codecs    string      `xml:"codecs,attr"`
	Width     int         `xml:"width,attr,omitempty"`
	Height    int         `xml:"height,attr,omitempty"`
	BaseURL   string      `xml:"BaseURL"`
	Base      segmentBase `xml:"SegmentBase"`
}

type segmentBase struct {
	IndexRange     string         `xml:"indexRange,attr"`
	Initialization initialization `xml:"Initialization"`
}

type initialization struct {
	Range string `xml:"range,attr"`
}
