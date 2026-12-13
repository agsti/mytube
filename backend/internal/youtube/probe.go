package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
)

const maxProbeBytes = 32 << 20

type Prober interface {
	Probe(ctx context.Context, pageURL string) (Info, error)
}

type ProbeError struct {
	Reason string
}

func (e *ProbeError) Error() string { return e.Reason }

type YTDLP struct {
	Bin string
}

func (y YTDLP) Probe(ctx context.Context, pageURL string) (Info, error) {
	bin := y.Bin
	if bin == "" {
		bin = "yt-dlp"
	}
	cmd := exec.CommandContext(ctx, bin,
		"--dump-single-json",
		"--no-playlist",
		"--no-warnings",
		"--no-progress",
		"--no-update",
		"--no-cache-dir",
		pageURL,
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Info{}, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return Info{}, err
	}
	body, readErr := io.ReadAll(io.LimitReader(stdout, maxProbeBytes+1))
	waitErr := cmd.Wait()
	if len(body) > maxProbeBytes {
		return Info{}, &ProbeError{Reason: "Could not open that video."}
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return Info{}, &ProbeError{Reason: cleanReason(stderr.String())}
		}
		return Info{}, waitErr
	}
	if readErr != nil {
		return Info{}, readErr
	}
	var info Info
	if err := json.Unmarshal(body, &info); err != nil {
		return Info{}, &ProbeError{Reason: "Could not open that video."}
	}
	return info, nil
}

func cleanReason(stderr string) string {
	var line string
	for _, part := range strings.Split(stderr, "\n") {
		part = strings.TrimSpace(part)
		if part != "" {
			line = part
		}
	}
	line = strings.TrimPrefix(line, "ERROR: ")
	if line == "" {
		return "Could not open that video."
	}
	if len(line) > 240 {
		line = line[:240]
	}
	return line
}
