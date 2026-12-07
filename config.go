package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SupportedFormats lists all producer- and listener-friendly audio formats.
var SupportedFormats = []string{"mp3", "wav", "flac", "m4a", "opus"}

// Config holds persisted user preferences for Konversion.
type Config struct {
	Format      string `json:"format"`       // mp3, wav, flac, m4a, opus
	Quality     int    `json:"quality"`      // 128, 192, 256, 320 (kbps for lossy formats)
	OutputDir   string `json:"output_dir"`   // destination directory
	Normalize   bool   `json:"normalize"`    // EBU R128 -14 LUFS loudness normalization
	NoMeta      bool   `json:"no_meta"`      // skip embedding thumbnail/tags
	KeepVideo   bool   `json:"keep_video"`   // keep original downloaded container
	CookiesFrom string `json:"cookies_from"` // optional browser: chrome, safari, firefox, brave
	Concurrency int    `json:"concurrency"`  // parallel downloads for playlists/batches (1-4)
}

// HistoryEntry records a completed conversion in ~/.konversion_history.json.
type HistoryEntry struct {
	Timestamp string  `json:"timestamp"`
	Title     string  `json:"title"`
	Channel   string  `json:"channel"`
	Format    string  `json:"format"`
	FilePath  string  `json:"file_path"`
	SizeMB    float64 `json:"size_mb"`
	URL       string  `json:"url"`
}

func defaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	return filepath.Join(home, "Downloads")
}

func configFilePath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".konversion.json"
	}
	return filepath.Join(home, ".konversion.json")
}

func historyFilePath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".konversion_history.json"
	}
	return filepath.Join(home, ".konversion_history.json")
}

// DefaultConfig returns sensible out-of-the-box settings.
func DefaultConfig() Config {
	return Config{
		Format:      "mp3",
		Quality:     320,
		OutputDir:   defaultDownloadDir(),
		Normalize:   false,
		NoMeta:      false,
		KeepVideo:   false,
		CookiesFrom: "",
		Concurrency: 2,
	}
}

// IsSupportedFormat reports whether f is one of SupportedFormats.
func IsSupportedFormat(f string) bool {
	f = strings.ToLower(strings.TrimSpace(f))
	for _, ok := range SupportedFormats {
		if f == ok {
			return true
		}
	}
	return false
}

// IsLosslessFormat reports whether format ignores lossy kbps quality settings.
func IsLosslessFormat(f string) bool {
	f = strings.ToLower(strings.TrimSpace(f))
	return f == "wav" || f == "flac"
}

// ExpandPath expands a leading ~/ to the user's home directory.
func ExpandPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return defaultDownloadDir()
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// LoadConfig loads ~/.konversion.json if present, falling back to defaults.
func LoadConfig() Config {
	cfg := DefaultConfig()
	data, err := os.ReadFile(configFilePath())
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultConfig()
	}
	if !IsSupportedFormat(cfg.Format) {
		cfg.Format = "mp3"
	}
	if cfg.Quality <= 0 {
		cfg.Quality = 320
	}
	if cfg.OutputDir == "" {
		cfg.OutputDir = defaultDownloadDir()
	}
	cfg.OutputDir = ExpandPath(cfg.OutputDir)
	if cfg.Concurrency < 1 {
		cfg.Concurrency = 1
	}
	if cfg.Concurrency > 4 {
		cfg.Concurrency = 4
	}
	return cfg
}

// SaveConfig writes user preferences to ~/.konversion.json.
func SaveConfig(cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configFilePath(), data, 0644)
}

// LoadHistory returns the most recent conversion history (newest first).
func LoadHistory() []HistoryEntry {
	data, err := os.ReadFile(historyFilePath())
	if err != nil {
		return nil
	}
	var entries []HistoryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil
	}
	return entries
}

// AppendHistory prepends a new history item and keeps the latest 50 entries.
func AppendHistory(entry HistoryEntry) {
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().Format("2006-01-02 15:04")
	}
	entries := LoadHistory()
	entries = append([]HistoryEntry{entry}, entries...)
	if len(entries) > 50 {
		entries = entries[:50]
	}
	if data, err := json.MarshalIndent(entries, "", "  "); err == nil {
		_ = os.WriteFile(historyFilePath(), data, 0644)
	}
}
