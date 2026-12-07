package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// VideoInfo holds parsed metadata from yt-dlp --dump-json.
type VideoInfo struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Uploader   string  `json:"uploader"`
	Channel    string  `json:"channel"`
	Duration   float64 `json:"duration"`
	Thumbnail  string  `json:"thumbnail"`
	WebpageURL string  `json:"webpage_url"`
	URL        string  `json:"url"`
}

// DisplayChannel returns the cleanest channel/uploader label.
func (v *VideoInfo) DisplayChannel() string {
	if strings.TrimSpace(v.Uploader) != "" {
		return v.Uploader
	}
	if strings.TrimSpace(v.Channel) != "" {
		return v.Channel
	}
	return "Unknown"
}

// WatchURL returns a direct playable/downloadable URL for this entry.
func (v *VideoInfo) WatchURL() string {
	if strings.HasPrefix(v.WebpageURL, "http") {
		return v.WebpageURL
	}
	if strings.HasPrefix(v.URL, "http") {
		return v.URL
	}
	if v.ID != "" {
		return "https://www.youtube.com/watch?v=" + v.ID
	}
	return v.URL
}

// PlaylistInfo holds a flat playlist listing returned by yt-dlp -J --flat-playlist.
type PlaylistInfo struct {
	Title   string      `json:"title"`
	Entries []VideoInfo `json:"entries"`
}

// AudioProbe holds real post-conversion technical audio specs from ffprobe.
type AudioProbe struct {
	Codec      string
	SampleRate int
	Channels   int
	BitrateK   int
	Duration   float64
}

// Summary formats a concise producer-grade audio spec string.
func (p *AudioProbe) Summary() string {
	if p == nil {
		return ""
	}
	parts := []string{}
	if p.Codec != "" {
		parts = append(parts, strings.ToUpper(p.Codec))
	}
	if p.SampleRate > 0 {
		parts = append(parts, fmt.Sprintf("%.1f kHz", float64(p.SampleRate)/1000.0))
	}
	if p.Channels == 2 {
		parts = append(parts, "Stereo")
	} else if p.Channels == 1 {
		parts = append(parts, "Mono")
	} else if p.Channels > 2 {
		parts = append(parts, fmt.Sprintf("%dch", p.Channels))
	}
	if p.BitrateK > 0 {
		parts = append(parts, fmt.Sprintf("%d kbps", p.BitrateK))
	}
	return strings.Join(parts, " · ")
}

// FetchMetadata runs yt-dlp --dump-json for a single URL, using player-client
// fallbacks if YouTube blocks the default client.
func FetchMetadata(ctx context.Context, rawURL string, opts Options) (*VideoInfo, error) {
	done := make(chan struct{})
	go showSpinner("Fetching metadata…", done)
	defer func() {
		select {
		case <-done:
		default:
			close(done)
		}
		ClearLine()
	}()

	var lastErr error
	for _, client := range playerClientFallbacks {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		args := []string{"--dump-json", "--no-warnings", "--no-playlist"}
		if client != "" {
			args = append(args, "--extractor-args", "youtube:player_client="+client)
		}
		if opts.CookiesFrom != "" {
			args = append(args, "--cookies-from-browser", opts.CookiesFrom)
		}
		args = append(args, rawURL)

		Verbose(opts.Verbose, "Running: yt-dlp %s", strings.Join(args, " "))
		cmd := exec.CommandContext(ctx, "yt-dlp", args...)
		var stderrBuf bytes.Buffer
		cmd.Stderr = &stderrBuf

		out, err := cmd.Output()
		if err != nil {
			errMsg := strings.TrimSpace(stderrBuf.String())
			if errMsg != "" {
				lastErr = fmt.Errorf("failed to fetch metadata: %s", errMsg)
			} else {
				lastErr = fmt.Errorf("failed to fetch metadata: %w", err)
			}
			if isPermanentYtDlpError(lastErr) || ctx.Err() != nil {
				break
			}
			continue
		}

		// yt-dlp occasionally outputs multiple lines; parse the first JSON line
		trimmed := bytes.TrimSpace(out)
		if idx := bytes.IndexByte(trimmed, '\n'); idx != -1 {
			trimmed = trimmed[:idx]
		}
		var info VideoInfo
		if err := json.Unmarshal(trimmed, &info); err != nil {
			return nil, fmt.Errorf("failed to parse metadata: %w", err)
		}
		return &info, nil
	}
	return nil, lastErr
}

// SearchYouTube searches YouTube directly via yt-dlp ytsearchN and returns top matches.
func SearchYouTube(ctx context.Context, query string, limit int, verbose bool) ([]VideoInfo, error) {
	if limit <= 0 {
		limit = 5
	}
	done := make(chan struct{})
	go showSpinner(fmt.Sprintf("Searching YouTube for %q…", query), done)
	defer func() {
		select {
		case <-done:
		default:
			close(done)
		}
		ClearLine()
	}()

	searchTarget := fmt.Sprintf("ytsearch%d:%s", limit, query)
	args := []string{"--flat-playlist", "--dump-single-json", "--no-warnings", searchTarget}
	Verbose(verbose, "Running: yt-dlp %s", strings.Join(args, " "))

	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderrBuf.String()); msg != "" {
			return nil, fmt.Errorf("search failed: %s", msg)
		}
		return nil, fmt.Errorf("search failed: %w", err)
	}

	var pl PlaylistInfo
	if err := json.Unmarshal(out, &pl); err != nil {
		return nil, fmt.Errorf("failed to parse search results: %w", err)
	}
	return pl.Entries, nil
}

// FetchPlaylistEntries inspects a YouTube playlist without downloading media.
func FetchPlaylistEntries(ctx context.Context, playlistURL string, opts Options) (*PlaylistInfo, error) {
	done := make(chan struct{})
	go showSpinner("Fetching playlist tracks…", done)
	defer func() {
		select {
		case <-done:
		default:
			close(done)
		}
		ClearLine()
	}()

	args := []string{"--flat-playlist", "--dump-single-json", "--no-warnings", "--yes-playlist"}
	if opts.CookiesFrom != "" {
		args = append(args, "--cookies-from-browser", opts.CookiesFrom)
	}
	args = append(args, playlistURL)
	Verbose(opts.Verbose, "Running: yt-dlp %s", strings.Join(args, " "))

	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderrBuf.String()); msg != "" {
			return nil, fmt.Errorf("failed to read playlist: %s", msg)
		}
		return nil, fmt.Errorf("failed to read playlist: %w", err)
	}

	var pl PlaylistInfo
	if err := json.Unmarshal(out, &pl); err != nil {
		return nil, fmt.Errorf("failed to parse playlist: %w", err)
	}
	return &pl, nil
}

// ProbeAudioFile inspects the final converted audio file using ffprobe (if installed).
func ProbeAudioFile(filePath string) *AudioProbe {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return nil
	}
	cmd := exec.Command(
		"ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_streams",
		"-show_format",
		filePath,
	)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var parsed struct {
		Streams []struct {
			CodecType  string `json:"codec_type"`
			CodecName  string `json:"codec_name"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
			BitRate    string `json:"bit_rate"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return nil
	}
	res := &AudioProbe{}
	for _, st := range parsed.Streams {
		if st.CodecType == "audio" {
			res.Codec = st.CodecName
			res.SampleRate, _ = strconv.Atoi(st.SampleRate)
			res.Channels = st.Channels
			if br, err := strconv.Atoi(st.BitRate); err == nil && br > 0 {
				res.BitrateK = br / 1000
			}
			break
		}
	}
	if res.BitrateK == 0 {
		if br, err := strconv.Atoi(parsed.Format.BitRate); err == nil && br > 0 {
			res.BitrateK = br / 1000
		}
	}
	res.Duration, _ = strconv.ParseFloat(parsed.Format.Duration, 64)
	if res.Codec == "" && res.SampleRate == 0 {
		return nil
	}
	return res
}

func showSpinner(label string, done <-chan struct{}) {
	tick := 0
	for {
		select {
		case <-done:
			return
		default:
			ClearLine()
			fmt.Printf("  %s %s", SpinnerFrame(tick), label)
			tick++
			time.Sleep(80 * time.Millisecond)
		}
	}
}
