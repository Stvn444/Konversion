package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// InputKind classifies whatever the user pasted into Konversion.
type InputKind int

const (
	InputInvalid InputKind = iota
	InputYouTubeVideo
	InputYouTubeVideoInPlaylist
	InputYouTubePlaylist
	InputOtherAudioURL // SoundCloud, Bandcamp, Vimeo, etc.
	InputSearchQuery   // Plain text query -> search YouTube directly
)

// ParsedInput holds the normalized result of classifying user input.
type ParsedInput struct {
	Kind       InputKind
	Raw        string
	URL        string
	SingleURL  string // stripped of &list=... when user picks single track
	VideoID    string
	PlaylistID string
	SearchTerm string
}

var (
	reYTWatch    = regexp.MustCompile(`^https?://(www\.|m\.|music\.)?youtube\.com/watch\?`)
	reYTShortURL = regexp.MustCompile(`^https?://youtu\.be/([\w-]{6,})`)
	reYTShorts   = regexp.MustCompile(`^https?://(www\.|m\.)?youtube\.com/shorts/([\w-]{6,})`)
	reYTEmbed    = regexp.MustCompile(`^https?://(www\.)?youtube\.com/embed/([\w-]{6,})`)
	reYTLive     = regexp.MustCompile(`^https?://(www\.|m\.)?youtube\.com/live/([\w-]{6,})`)
	reYTPlaylist = regexp.MustCompile(`^https?://(www\.|m\.|music\.)?youtube\.com/playlist\?`)
	reOtherAudio = regexp.MustCompile(`^https?://(www\.|m\.|on\.)?(soundcloud\.com|[\w-]+\.bandcamp\.com|vimeo\.com|mixcloud\.com|audiomack\.com|twitch\.tv)/.+`)
	reTimestamp  = regexp.MustCompile(`^(\d+:)?\d{1,2}(:\d{2})?(\.\d+)?$`)
)

// IsValidYouTubeURL checks if the provided URL is any supported YouTube URL
// (standard watch, youtu.be, shorts, music.youtube.com, m.youtube.com, live, embed, playlist).
func IsValidYouTubeURL(raw string) bool {
	p := ParseInput(raw)
	return p.Kind == InputYouTubeVideo ||
		p.Kind == InputYouTubeVideoInPlaylist ||
		p.Kind == InputYouTubePlaylist
}

// ParseInput inspects user input and determines whether it is a YouTube video,
// playlist, SoundCloud/Bandcamp link, or a direct YouTube search query.
func ParseInput(raw string) ParsedInput {
	s := strings.TrimSpace(raw)
	// Strip surrounding quotes if pasted from Finder/shell
	s = strings.Trim(s, `"'`)
	if s == "" {
		return ParsedInput{Kind: InputInvalid, Raw: raw}
	}

	// Explicit search prefixes: "s: nujabes" or "search: nujabes"
	lower := strings.ToLower(s)
	for _, pref := range []string{"s:", "search:", "?"} {
		if strings.HasPrefix(lower, pref) {
			term := strings.TrimSpace(s[len(pref):])
			if term == "" {
				return ParsedInput{Kind: InputInvalid, Raw: raw}
			}
			return ParsedInput{Kind: InputSearchQuery, Raw: raw, SearchTerm: term}
		}
	}

	// Bare domain pasted without https://
	if strings.HasPrefix(lower, "youtube.com/") ||
		strings.HasPrefix(lower, "www.youtube.com/") ||
		strings.HasPrefix(lower, "youtu.be/") ||
		strings.HasPrefix(lower, "music.youtube.com/") ||
		strings.HasPrefix(lower, "soundcloud.com/") {
		s = "https://" + s
	}

	// If it looks like a URL, classify it strictly
	if strings.HasPrefix(strings.ToLower(s), "http://") || strings.HasPrefix(strings.ToLower(s), "https://") {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return ParsedInput{Kind: InputInvalid, Raw: raw}
		}
		q := u.Query()
		listID := q.Get("list")

		// Pure playlist URL
		if reYTPlaylist.MatchString(s) && listID != "" {
			return ParsedInput{
				Kind:       InputYouTubePlaylist,
				Raw:        raw,
				URL:        s,
				PlaylistID: listID,
			}
		}

		// Standard / music / mobile watch URL
		if reYTWatch.MatchString(s) {
			vid := q.Get("v")
			if vid != "" {
				single := "https://www.youtube.com/watch?v=" + vid
				if listID != "" {
					return ParsedInput{
						Kind:       InputYouTubeVideoInPlaylist,
						Raw:        raw,
						URL:        s,
						SingleURL:  single,
						VideoID:    vid,
						PlaylistID: listID,
					}
				}
				return ParsedInput{
					Kind:      InputYouTubeVideo,
					Raw:       raw,
					URL:       s,
					SingleURL: single,
					VideoID:   vid,
				}
			}
		}

		// youtu.be/VIDEO_ID
		if m := reYTShortURL.FindStringSubmatch(s); m != nil {
			vid := m[1]
			single := "https://www.youtube.com/watch?v=" + vid
			if listID != "" {
				return ParsedInput{
					Kind:       InputYouTubeVideoInPlaylist,
					Raw:        raw,
					URL:        s,
					SingleURL:  single,
					VideoID:    vid,
					PlaylistID: listID,
				}
			}
			return ParsedInput{Kind: InputYouTubeVideo, Raw: raw, URL: s, SingleURL: single, VideoID: vid}
		}

		// Shorts / Embed / Live
		for _, re := range []*regexp.Regexp{reYTShorts, reYTEmbed, reYTLive} {
			if m := re.FindStringSubmatch(s); m != nil {
				vid := m[len(m)-1]
				single := "https://www.youtube.com/watch?v=" + vid
				return ParsedInput{Kind: InputYouTubeVideo, Raw: raw, URL: s, SingleURL: single, VideoID: vid}
			}
		}

		// SoundCloud, Bandcamp, Vimeo, Mixcloud, Audiomack, Twitch
		if reOtherAudio.MatchString(s) {
			return ParsedInput{Kind: InputOtherAudioURL, Raw: raw, URL: s, SingleURL: s}
		}

		return ParsedInput{Kind: InputInvalid, Raw: raw}
	}

	// Plain text (not starting with a slash command) -> YouTube search query!
	return ParsedInput{Kind: InputSearchQuery, Raw: raw, SearchTerm: s}
}

// TrimRange defines an optional start/end slice for sample clipping.
type TrimRange struct {
	Start string // e.g. "0:30" or "" (from beginning)
	End   string // e.g. "1:15" or "inf" (to end)
}

// Active reports whether trimming is enabled.
func (t TrimRange) Active() bool {
	return t.Start != "" || t.End != ""
}

// SectionArg formats the range for yt-dlp --download-sections (e.g. "*0:30-1:15").
func (t TrimRange) SectionArg() string {
	start := t.Start
	if start == "" {
		start = "0:00"
	}
	end := t.End
	if end == "" {
		end = "inf"
	}
	return fmt.Sprintf("*%s-%s", start, end)
}

// Label returns a human-readable clip badge.
func (t TrimRange) Label() string {
	if !t.Active() {
		return "OFF"
	}
	start := t.Start
	if start == "" {
		start = "0:00"
	}
	end := t.End
	if end == "" || end == "inf" {
		end = "end"
	}
	return fmt.Sprintf("%s → %s", start, end)
}

// ParseTimestamp normalizes "45", "0:45", "1:02:15" into a valid timestamp string
// and returns total seconds for comparison.
func ParseTimestamp(raw string) (string, float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "end") || strings.EqualFold(s, "inf") {
		return "", 0, nil
	}
	if !reTimestamp.MatchString(s) {
		return "", 0, fmt.Errorf("invalid timestamp %q (use seconds or mm:ss, e.g. 0:30 or 1:15)", raw)
	}
	parts := strings.Split(s, ":")
	var total float64
	switch len(parts) {
	case 1:
		sec, err := strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return "", 0, err
		}
		total = sec
	case 2:
		m, err1 := strconv.Atoi(parts[0])
		sec, err2 := strconv.ParseFloat(parts[1], 64)
		if err1 != nil || err2 != nil || sec >= 60 {
			return "", 0, fmt.Errorf("invalid mm:ss timestamp %q", raw)
		}
		total = float64(m*60) + sec
	case 3:
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		sec, err3 := strconv.ParseFloat(parts[2], 64)
		if err1 != nil || err2 != nil || err3 != nil || m >= 60 || sec >= 60 {
			return "", 0, fmt.Errorf("invalid hh:mm:ss timestamp %q", raw)
		}
		total = float64(h*3600+m*60) + sec
	default:
		return "", 0, fmt.Errorf("invalid timestamp %q", raw)
	}
	return s, total, nil
}

// ParseTrimSpec parses strings like "0:30-1:15" or "0:30 1:15" into a TrimRange.
func ParseTrimSpec(spec string) (TrimRange, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" || strings.EqualFold(spec, "off") || strings.EqualFold(spec, "none") || strings.EqualFold(spec, "clear") {
		return TrimRange{}, nil
	}
	var startRaw, endRaw string
	if strings.Contains(spec, "-") {
		parts := strings.SplitN(spec, "-", 2)
		startRaw, endRaw = parts[0], parts[1]
	} else {
		fields := strings.Fields(spec)
		if len(fields) == 1 {
			startRaw = fields[0]
		} else if len(fields) >= 2 {
			startRaw, endRaw = fields[0], fields[1]
		}
	}

	startNorm, startSec, err := ParseTimestamp(startRaw)
	if err != nil {
		return TrimRange{}, err
	}
	endNorm, endSec, err := ParseTimestamp(endRaw)
	if err != nil {
		return TrimRange{}, err
	}
	if endNorm != "" && endSec <= startSec {
		return TrimRange{}, fmt.Errorf("end time (%s) must be greater than start time (%s)", endNorm, startNorm)
	}
	return TrimRange{Start: startNorm, End: endNorm}, nil
}
