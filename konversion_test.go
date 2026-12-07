package main

import (
	"errors"
	"testing"
)

func TestParseInput(t *testing.T) {
	cases := []struct {
		raw      string
		wantKind InputKind
		wantID   string
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", InputYouTubeVideo, "dQw4w9WgXcQ"},
		{"https://music.youtube.com/watch?v=dQw4w9WgXcQ", InputYouTubeVideo, "dQw4w9WgXcQ"},
		{"https://m.youtube.com/watch?v=dQw4w9WgXcQ", InputYouTubeVideo, "dQw4w9WgXcQ"},
		{"https://youtu.be/dQw4w9WgXcQ", InputYouTubeVideo, "dQw4w9WgXcQ"},
		{"https://www.youtube.com/shorts/abc123XYZ00", InputYouTubeVideo, "abc123XYZ00"},
		{"https://www.youtube.com/embed/dQw4w9WgXcQ", InputYouTubeVideo, "dQw4w9WgXcQ"},
		{"https://www.youtube.com/live/dQw4w9WgXcQ", InputYouTubeVideo, "dQw4w9WgXcQ"},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PL123456", InputYouTubeVideoInPlaylist, "dQw4w9WgXcQ"},
		{"https://www.youtube.com/playlist?list=PL123456", InputYouTubePlaylist, ""},
		{"https://soundcloud.com/artist/track-name", InputOtherAudioURL, ""},
		{"https://artist.bandcamp.com/track/song", InputOtherAudioURL, ""},
		{"nujabes feather instrumental", InputSearchQuery, ""},
		{"s: bill evans peace piece", InputSearchQuery, ""},
		{"https://example.com/not-audio", InputInvalid, ""},
		{"", InputInvalid, ""},
	}

	for _, tc := range cases {
		got := ParseInput(tc.raw)
		if got.Kind != tc.wantKind {
			t.Errorf("ParseInput(%q).Kind = %v, want %v", tc.raw, got.Kind, tc.wantKind)
		}
		if tc.wantID != "" && got.VideoID != tc.wantID {
			t.Errorf("ParseInput(%q).VideoID = %q, want %q", tc.raw, got.VideoID, tc.wantID)
		}
	}
}

func TestParseTrimSpec(t *testing.T) {
	tr, err := ParseTrimSpec("0:30-1:15")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !tr.Active() || tr.SectionArg() != "*0:30-1:15" {
		t.Errorf("got %+v (%s), want *0:30-1:15", tr, tr.SectionArg())
	}

	tr2, err := ParseTrimSpec("0:45 1:05")
	if err != nil || tr2.SectionArg() != "*0:45-1:05" {
		t.Errorf("space-separated trim failed: %+v, err=%v", tr2, err)
	}

	trOff, err := ParseTrimSpec("off")
	if err != nil || trOff.Active() {
		t.Errorf("trim off should deactivate: %+v, err=%v", trOff, err)
	}

	if _, err := ParseTrimSpec("1:30-0:45"); err == nil {
		t.Errorf("expected error when end <= start")
	}

	if _, err := ParseTrimSpec("abc-def"); err == nil {
		t.Errorf("expected error for invalid timestamps")
	}
}

func TestIsPermanentYtDlpError(t *testing.T) {
	if !isPermanentYtDlpError(errors.New("ERROR: Video unavailable. This video is private")) {
		t.Errorf("expected private video to be classified as permanent error")
	}
	if isPermanentYtDlpError(errors.New("HTTP Error 403: Forbidden")) {
		t.Errorf("expected 403 Forbidden to be retryable across player clients")
	}
}

func TestSupportedFormats(t *testing.T) {
	for _, f := range []string{"mp3", "WAV", "flac", "m4a", "opus"} {
		if !IsSupportedFormat(f) {
			t.Errorf("expected format %q to be supported", f)
		}
	}
	if IsSupportedFormat("ogg") {
		t.Errorf("did not expect ogg to be supported")
	}
	if !IsLosslessFormat("wav") || !IsLosslessFormat("FLAC") || IsLosslessFormat("mp3") {
		t.Errorf("lossless format detection failed")
	}
}
