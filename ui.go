package main

import (
	"fmt"
	"os"
	"strings"
)

// ANSI color codes
const (
	Reset       = "\033[0m"
	Bold        = "\033[1m"
	Dim         = "\033[2m"
	Red         = "\033[31m"
	Green       = "\033[32m"
	Yellow      = "\033[33m"
	Blue        = "\033[34m"
	Magenta     = "\033[35m"
	Cyan        = "\033[36m"
	White       = "\033[37m"
	BoldCyan    = "\033[1;36m"
	BoldGreen   = "\033[1;32m"
	BoldRed     = "\033[1;31m"
	BoldYellow  = "\033[1;33m"
	BoldMagenta = "\033[1;35m"
)

const banner = `
 ██╗  ██╗ ██████╗ ███╗   ██╗██╗   ██╗███████╗██████╗ ███████╗██╗ ██████╗ ███╗   ██╗
 ██║ ██╔╝██╔═══██╗████╗  ██║██║   ██║██╔════╝██╔══██╗██╔════╝██║██╔═══██╗████╗  ██║
 █████╔╝ ██║   ██║██╔██╗ ██║██║   ██║█████╗  ██████╔╝███████╗██║██║   ██║██╔██╗ ██║
 ██╔═██╗ ██║   ██║██║╚██╗██║╚██╗ ██╔╝██╔══╝  ██╔══██╗╚════██║██║██║   ██║██║╚██╗██║
 ██║  ██╗╚██████╔╝██║ ╚████║ ╚████╔╝ ███████╗██║  ██║███████║██║╚██████╔╝██║ ╚████║
 ╚═╝  ╚═╝ ╚═════╝ ╚═╝  ╚═══╝  ╚═══╝  ╚══════╝╚═╝  ╚═╝╚══════╝╚═╝ ╚═════╝ ╚═╝  ╚═══╝
`

const version = "2.0.0"

func PrintBanner() {
	fmt.Print(Cyan + banner + Reset)
	fmt.Printf("  %sProducer-Grade Audio Ripper%s  %sv%s%s  %s(MP3 · WAV · FLAC · M4A · OPUS)%s\n",
		Bold, Reset, BoldCyan, version, Reset, Dim, Reset)
	fmt.Printf("  %sPaste any YouTube / SoundCloud / Bandcamp link, or type a song name to search%s\n\n", Dim, Reset)
}

func colorize(color, text string) string {
	return color + text + Reset
}

func Info(format string, args ...any) {
	fmt.Printf(colorize(Cyan, "  ℹ ")+format+"\n", args...)
}

func Success(format string, args ...any) {
	fmt.Printf(colorize(Green, "  ✓ ")+format+"\n", args...)
}

func Warn(format string, args ...any) {
	fmt.Printf(colorize(Yellow, "  ⚠ ")+format+"\n", args...)
}

func Error(format string, args ...any) {
	fmt.Printf(colorize(Red, "  ✗ ")+format+"\n", args...)
}

func Verbose(verbose bool, format string, args ...any) {
	if verbose {
		fmt.Printf(colorize(Dim, "  … ")+format+"\n", args...)
	}
}

// ProgressBar renders a terminal progress bar.
// percent should be 0.0–100.0.
func ProgressBar(percent float64, width int, extra string) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := int(percent / 100 * float64(width))
	if filled > width {
		filled = width
	}
	empty := width - filled

	bar := Green + strings.Repeat("█", filled) + Dim + strings.Repeat("░", empty) + Reset
	fmt.Printf("\r  %s %s%5.1f%%%s  %s\033[K", bar, Bold, percent, Reset, extra)
}

func ClearLine() {
	fmt.Print("\r\033[K")
}

// Spinner frames for metadata & post-processing
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func SpinnerFrame(tick int) string {
	return Cyan + spinnerFrames[tick%len(spinnerFrames)] + Reset
}

func FormatDuration(seconds int) string {
	if seconds < 0 {
		return "0:00"
	}
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func shortenHome(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// PrintStatusBar prints the compact active-configuration status line above the prompt.
func PrintStatusBar(opts Options) {
	fmtLabel := strings.ToUpper(opts.Format)
	if IsLosslessFormat(opts.Format) {
		fmtLabel += " Lossless"
	} else {
		fmtLabel += fmt.Sprintf(" %dk", opts.Quality)
	}

	parts := []string{
		BoldCyan + fmtLabel + Reset,
		Dim + shortenHome(opts.OutputDir) + Reset,
	}
	if opts.Trim.Active() {
		parts = append(parts, BoldYellow+"Clip "+opts.Trim.Label()+Reset)
	}
	if opts.Normalize {
		parts = append(parts, BoldGreen+"Norm -14 LUFS"+Reset)
	}
	if opts.CookiesFrom != "" {
		parts = append(parts, Magenta+"Cookies:"+opts.CookiesFrom+Reset)
	}
	if opts.NoMeta {
		parts = append(parts, Yellow+"NoMeta"+Reset)
	}
	fmt.Printf("  %s[%s %s %s]%s\n", Dim, Reset, strings.Join(parts, Dim+" │ "+Reset), Reset, Dim+Reset)
}

func PrintTrackInfo(info *VideoInfo, opts Options) {
	fmt.Println()
	fmt.Printf("  %s┌─ Track Preview ────────────────────────────────────────────%s\n", Dim, Reset)
	fmt.Printf("  %s│%s %sTitle:%s    %s\n", Dim, Reset, Bold, Reset, info.Title)
	fmt.Printf("  %s│%s %sChannel:%s  %s\n", Dim, Reset, Bold, Reset, info.DisplayChannel())
	fmt.Printf("  %s│%s %sDuration:%s %s", Dim, Reset, Bold, Reset, FormatDuration(int(info.Duration)))
	if opts.Trim.Active() {
		fmt.Printf("  %s(clipping %s)%s", Yellow, opts.Trim.Label(), Reset)
	}
	fmt.Println()
	fmt.Printf("  %s└────────────────────────────────────────────────────────────%s\n\n", Dim, Reset)
}

func PrintDownloadSummary(res *DownloadResult) {
	if res == nil {
		return
	}
	if res.FilePath != "" {
		Success("Saved: %s%s%s %s(%.2f MB · %.1fs)%s",
			Bold, shortenHome(res.FilePath), Reset,
			Dim, res.SizeMB, res.Elapsed.Seconds(), Reset)
	} else {
		Success("Download complete %s(%.1fs)%s", Dim, res.Elapsed.Seconds(), Reset)
	}
	if spec := res.Probe.Summary(); spec != "" {
		fmt.Printf("    %sAudio:%s %s%s%s\n", Dim, Reset, Cyan, spec, Reset)
	}
}

func PrintBatchSummary(sum BatchSummary) {
	fmt.Println()
	fmt.Printf("  %s──────────────────────────────────────────────────────────────%s\n", Dim, Reset)
	if sum.Failed == 0 {
		Success("Batch complete: %d/%d tracks saved (%.1f MB total · %.1fs)",
			sum.Succeeded, sum.Total, sum.TotalMB, sum.Elapsed.Seconds())
	} else {
		Warn("Batch finished: %d/%d succeeded, %d failed (%.1f MB · %.1fs)",
			sum.Succeeded, sum.Total, sum.Failed, sum.TotalMB, sum.Elapsed.Seconds())
	}
	fmt.Printf("  %s──────────────────────────────────────────────────────────────%s\n", Dim, Reset)
}

func PrintSearchResults(query string, results []VideoInfo) {
	fmt.Println()
	fmt.Printf("  %sYouTube Search:%s %q\n\n", BoldCyan, Reset, query)
	for i, r := range results {
		dur := FormatDuration(int(r.Duration))
		if r.Duration == 0 {
			dur = "live/n/a"
		}
		fmt.Printf("  %s[%d]%s %s%s%s\n", BoldCyan, i+1, Reset, Bold, r.Title, Reset)
		fmt.Printf("      %s%s · %s%s\n", Dim, r.DisplayChannel(), dur, Reset)
	}
	fmt.Println()
}

func PrintHistory(entries []HistoryEntry) {
	if len(entries) == 0 {
		Info("No download history yet.")
		return
	}
	fmt.Println()
	fmt.Printf("  %sRecent Conversions%s %s(latest %d)%s\n\n", BoldCyan, Reset, Dim, minInt(len(entries), 10), Reset)
	limit := minInt(len(entries), 10)
	for i := 0; i < limit; i++ {
		e := entries[i]
		fmt.Printf("  %s%2d.%s %s[%s]%s %s%s%s %s(%.1f MB · %s)%s\n",
			Dim, i+1, Reset,
			Cyan, e.Format, Reset,
			Bold, e.Title, Reset,
			Dim, e.SizeMB, e.Timestamp, Reset)
		if e.FilePath != "" {
			fmt.Printf("      %s%s%s\n", Dim, shortenHome(e.FilePath), Reset)
		}
	}
	fmt.Println()
}

func PrintInteractiveHelp() {
	fmt.Println()
	fmt.Printf("  %sInteractive Commands%s\n", BoldCyan, Reset)
	fmt.Printf("  %s──────────────────────────────────────────────────────────────%s\n", Dim, Reset)
	cmds := [][2]string{
		{"<URL>", "Rip YouTube (watch/shorts/music/playlist), SoundCloud, or Bandcamp"},
		{"<song name>", "Search YouTube directly & pick from top 5 matches"},
		{"/format <fmt>", "Switch format: mp3, wav, flac, m4a, opus (saved)"},
		{"/quality <kbps>", "Set lossy bitrate: 128, 192, 256, 320 (saved)"},
		{"/dir <path>", "Change output folder, e.g. /dir ~/Music/Samples (saved)"},
		{"/trim <s e|off>", "Clip sample section, e.g. /trim 0:30 1:15 or /trim off"},
		{"/norm", "Toggle EBU R128 loudness normalization (-14 LUFS) (saved)"},
		{"/meta", "Toggle metadata & thumbnail embedding (saved)"},
		{"/cookies <name>", "Use browser cookies (chrome, safari, firefox, brave, off)"},
		{"/workers <1-4>", "Set parallel workers for playlists/batch (saved)"},
		{"/open", "Reveal last downloaded file (or folder) in Finder"},
		{"/history", "Show your last 10 conversions"},
		{"/update", "Update yt-dlp to the latest release"},
		{"/reset", "Reset all saved settings back to defaults"},
		{"q / quit", "Exit Konversion"},
	}
	for _, c := range cmds {
		fmt.Printf("  %s%-17s%s %s\n", Bold, c[0], Reset, c[1])
	}
	fmt.Println()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
