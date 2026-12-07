package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Options holds all runtime conversion settings.
type Options struct {
	Format        string
	Quality       int
	OutputDir     string
	Trim          TrimRange
	Normalize     bool
	KeepVideo     bool
	NoMeta        bool
	CookiesFrom   string
	Concurrency   int
	Verbose       bool
	QuietProgress bool // disables inline \r progress bar during parallel batch jobs
}

// DownloadResult describes a completed audio conversion.
type DownloadResult struct {
	Info     *VideoInfo
	FilePath string
	SizeMB   float64
	Probe    *AudioProbe
	Elapsed  time.Duration
}

// CheckDependencies verifies that yt-dlp and ffmpeg are installed.
func CheckDependencies() error {
	missing := []string{}

	if _, err := exec.LookPath("yt-dlp"); err != nil {
		missing = append(missing, "yt-dlp")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		missing = append(missing, "ffmpeg")
	}

	if len(missing) > 0 {
		msg := "Missing required dependencies: " + strings.Join(missing, ", ") + "\n\n"
		msg += "  Install with:\n"
		for _, dep := range missing {
			switch dep {
			case "yt-dlp":
				msg += "    brew install yt-dlp       (macOS)\n"
				msg += "    pip install yt-dlp        (pip)\n"
				msg += "    sudo apt install yt-dlp   (Debian/Ubuntu)\n"
			case "ffmpeg":
				msg += "    brew install ffmpeg       (macOS)\n"
				msg += "    sudo apt install ffmpeg   (Debian/Ubuntu)\n"
			}
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

// DependencyVersions returns short version strings for yt-dlp and ffmpeg.
func DependencyVersions() (ytdlpVer, ffmpegVer string) {
	if out, err := exec.Command("yt-dlp", "--version").Output(); err == nil {
		ytdlpVer = strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("ffmpeg", "-version").Output(); err == nil {
		firstLine := strings.SplitN(string(out), "\n", 2)[0]
		fields := strings.Fields(firstLine)
		if len(fields) >= 3 {
			ffmpegVer = fields[2]
		}
	}
	return ytdlpVer, ffmpegVer
}

// playerClientFallbacks lists the yt-dlp "youtube:player_client" values to try,
// in order, when downloading. YouTube periodically starts blocking one client
// (403 Forbidden) while others still work, so we retry across known-good clients.
var playerClientFallbacks = []string{"", "web", "tv_simply", "mweb", "android_vr"}

// permanentErrorPatterns match yt-dlp failures that no player-client fallback can fix.
var permanentErrorPatterns = []string{
	"video is unavailable",
	"video is private",
	"video has been removed",
	"account associated with this video has been terminated",
	"this video is no longer available",
	"copyright",
	"members-only",
	"sign in to confirm your age",
	"private video",
}

func isPermanentYtDlpError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, pat := range permanentErrorPatterns {
		if strings.Contains(msg, pat) {
			return true
		}
	}
	return false
}

// DownloadAndConvert downloads a single URL, converts to the requested format,
// optionally trims and loudness-normalizes it, and returns the exact saved file.
func DownloadAndConvert(ctx context.Context, rawURL string, opts Options) (*DownloadResult, error) {
	start := time.Now()

	if !IsSupportedFormat(opts.Format) {
		opts.Format = "mp3"
	}
	if opts.OutputDir == "" {
		opts.OutputDir = defaultDownloadDir()
	}
	if err := os.MkdirAll(opts.OutputDir, 0755); err != nil {
		return nil, fmt.Errorf("cannot create output directory %q: %w", opts.OutputDir, err)
	}

	info, err := FetchMetadata(ctx, rawURL, opts)
	if err != nil {
		return nil, err
	}
	if !opts.QuietProgress {
		PrintTrackInfo(info, opts)
	}

	formatUpper := strings.ToUpper(opts.Format)
	if !opts.QuietProgress {
		qualDesc := fmt.Sprintf("%d kbps", opts.Quality)
		if IsLosslessFormat(opts.Format) {
			qualDesc = "Lossless"
		}
		extra := ""
		if opts.Trim.Active() {
			extra = fmt.Sprintf(" [clip %s]", opts.Trim.Label())
		}
		Info("Downloading & converting to %s (%s)%s…", formatUpper, qualDesc, extra)
	}

	var savedPath string
	var lastErr error
	seenErrs := map[string]bool{}
	for _, client := range playerClientFallbacks {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("cancelled by user")
		}
		savedPath, lastErr = runYtDlpDownload(ctx, rawURL, opts, client)
		if lastErr == nil {
			break
		}
		Verbose(opts.Verbose, "player_client %q failed: %v", client, lastErr)
		seenErrs[lastErr.Error()] = true
		if isPermanentYtDlpError(lastErr) || ctx.Err() != nil {
			break
		}
	}

	if lastErr != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("cancelled by user")
		}
		if len(seenErrs) > 1 {
			var msgs []string
			for m := range seenErrs {
				msgs = append(msgs, m)
			}
			return nil, fmt.Errorf("all player clients failed:\n  - %s", strings.Join(msgs, "\n  - "))
		}
		return nil, lastErr
	}

	// Fallback path resolution if --print did not return an existing file
	if savedPath == "" || !fileExists(savedPath) {
		candidate := filepath.Join(opts.OutputDir, info.Title+"."+opts.Format)
		if fileExists(candidate) {
			savedPath = candidate
		}
	}

	// Optional EBU R128 -14 LUFS loudness normalization for producer-ready levels
	if opts.Normalize && savedPath != "" && fileExists(savedPath) {
		if !opts.QuietProgress {
			done := make(chan struct{})
			go showSpinner("Normalizing loudness (-14 LUFS)…", done)
			err = normalizeLoudness(ctx, savedPath, opts)
			close(done)
			ClearLine()
		} else {
			err = normalizeLoudness(ctx, savedPath, opts)
		}
		if err != nil {
			Warn("Loudness normalization skipped: %v", err)
		}
	}

	res := &DownloadResult{
		Info:     info,
		FilePath: savedPath,
		Elapsed:  time.Since(start),
	}
	if savedPath != "" {
		if fi, err := os.Stat(savedPath); err == nil {
			res.SizeMB = float64(fi.Size()) / 1024.0 / 1024.0
		}
		res.Probe = ProbeAudioFile(savedPath)
	}

	// Persist to ~/.konversion_history.json
	AppendHistory(HistoryEntry{
		Title:    info.Title,
		Channel:  info.DisplayChannel(),
		Format:   formatUpper,
		FilePath: savedPath,
		SizeMB:   res.SizeMB,
		URL:      rawURL,
	})

	if !opts.QuietProgress {
		PrintDownloadSummary(res)
	}
	return res, nil
}

const filepathMarker = "KONVERSION_FILE::"

var (
	reProgress     = regexp.MustCompile(`\[download\]\s+([\d.]+)%\s+of\s+(\S+)(?:\s+at\s+(\S+))?(?:\s+ETA\s+(\S+))?`)
	rePostProcess  = regexp.MustCompile(`^\[(ExtractAudio|Metadata|EmbedThumbnail|ThumbnailsConvertor|Fixup\w+)\]`)
)

func runYtDlpDownload(ctx context.Context, rawURL string, opts Options, playerClient string) (string, error) {
	// Include clip range suffix in filename so trimmed clips don't overwrite full tracks
	outputTemplate := "%(title)s.%(ext)s"
	if opts.Trim.Active() {
		cleanStart := strings.ReplaceAll(opts.Trim.Start, ":", "-")
		cleanEnd := strings.ReplaceAll(opts.Trim.End, ":", "-")
		if cleanStart == "" {
			cleanStart = "0-00"
		}
		if cleanEnd == "" {
			cleanEnd = "end"
		}
		outputTemplate = fmt.Sprintf("%%(title)s [%s_%s].%%(ext)s", cleanStart, cleanEnd)
	}

	args := []string{
		rawURL,
		"--no-playlist",
		"--extract-audio",
		"--audio-format", opts.Format,
		"--newline",
		"--print", "after_move:" + filepathMarker + "%(filepath)s",
		"-o", filepath.Join(opts.OutputDir, outputTemplate),
	}

	if !IsLosslessFormat(opts.Format) {
		args = append(args, "--audio-quality", strconv.Itoa(opts.Quality)+"K")
	} else {
		args = append(args, "--audio-quality", "0")
	}

	if opts.Trim.Active() {
		args = append(args, "--download-sections", opts.Trim.SectionArg(), "--force-keyframes-at-cuts")
	}

	if playerClient != "" {
		args = append(args, "--extractor-args", "youtube:player_client="+playerClient)
	}

	if opts.CookiesFrom != "" {
		args = append(args, "--cookies-from-browser", opts.CookiesFrom)
	}

	if !opts.NoMeta {
		args = append(args, "--embed-metadata")
		// WAV does not support embedded thumbnail art cleanly; embed for all other formats
		if opts.Format != "wav" {
			args = append(args, "--embed-thumbnail", "--convert-thumbnails", "jpg")
		}
	}

	if opts.KeepVideo {
		args = append(args, "-k")
	}

	Verbose(opts.Verbose, "Running: yt-dlp %s", strings.Join(args, " "))

	cmd := exec.CommandContext(ctx, "yt-dlp", args...)

	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("failed to capture output: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("failed to start yt-dlp: %w", err)
	}

	const stdoutTailLen = 5
	stdoutTail := make([]string, 0, stdoutTailLen)
	var finalFile string

	scanner := bufio.NewScanner(stdout)
	// Raise buffer limit in case yt-dlp prints long lines
	scanner.Buffer(make([]byte, 64*1024), 512*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, filepathMarker) {
			finalFile = strings.TrimSpace(strings.TrimPrefix(line, filepathMarker))
			continue
		}

		Verbose(opts.Verbose, "%s", line)

		if !opts.QuietProgress {
			if m := reProgress.FindStringSubmatch(line); m != nil {
				pct, _ := strconv.ParseFloat(m[1], 64)
				extraParts := []string{}
				if len(m) > 3 && m[3] != "" && m[3] != "Unknown" {
					extraParts = append(extraParts, m[3])
				}
				if len(m) > 4 && m[4] != "" && m[4] != "Unknown" {
					extraParts = append(extraParts, "ETA "+m[4])
				}
				ProgressBar(pct, 28, Dim+strings.Join(extraParts, " · ")+Reset)
			} else if rePostProcess.MatchString(line) {
				ClearLine()
				fmt.Printf("  %s Converting to %s & writing tags…", Cyan+"⚙"+Reset, strings.ToUpper(opts.Format))
			}
		}

		if strings.TrimSpace(line) != "" {
			stdoutTail = append(stdoutTail, line)
			if len(stdoutTail) > stdoutTailLen {
				stdoutTail = stdoutTail[1:]
			}
		}
	}

	if err := cmd.Wait(); err != nil {
		if !opts.QuietProgress {
			ClearLine()
		}
		if errMsg := strings.TrimSpace(stderrBuf.String()); errMsg != "" {
			return "", fmt.Errorf("yt-dlp failed: %s", errMsg)
		}
		if len(stdoutTail) > 0 {
			return "", fmt.Errorf("yt-dlp failed (%v): %s", err, strings.Join(stdoutTail, " | "))
		}
		return "", fmt.Errorf("yt-dlp failed: %w (try again with -v for details)", err)
	}

	if !opts.QuietProgress {
		ClearLine()
	}
	return finalFile, nil
}

// normalizeLoudness applies single-pass EBU R128 loudness normalization (-14 LUFS, -1.5 dBTP)
// while preserving metadata tags and format quality.
func normalizeLoudness(ctx context.Context, filePath string, opts Options) error {
	ext := filepath.Ext(filePath)
	base := strings.TrimSuffix(filePath, ext)
	tmpPath := base + ".norm_tmp" + ext

	args := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-i", filePath,
		"-af", "loudnorm=I=-14:TP=-1.5:LRA=11",
		"-map_metadata", "0",
	}

	// Preserve embedded cover art stream if present on non-WAV formats
	if opts.Format == "mp3" {
		args = append(args, "-map", "0:a", "-map", "0:v?", "-c:v", "copy", "-b:a", fmt.Sprintf("%dk", opts.Quality))
	} else if opts.Format == "m4a" {
		args = append(args, "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", opts.Quality))
	} else if opts.Format == "opus" {
		args = append(args, "-c:a", "libopus", "-b:a", fmt.Sprintf("%dk", opts.Quality))
	} else if opts.Format == "flac" {
		args = append(args, "-c:a", "flac")
	} else if opts.Format == "wav" {
		args = append(args, "-c:a", "pcm_s16le")
	}

	args = append(args, tmpPath)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmpPath)
		if msg := strings.TrimSpace(stderrBuf.String()); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	}
	return os.Rename(tmpPath, filePath)
}

// BatchSummary holds aggregate results for a playlist or batch download.
type BatchSummary struct {
	Total     int
	Succeeded int
	Failed    int
	TotalMB   float64
	Elapsed   time.Duration
	LastFile  string
}

// DownloadBatch processes a list of URLs using a bounded concurrent worker pool.
func DownloadBatch(ctx context.Context, urls []string, opts Options) BatchSummary {
	start := time.Now()
	summary := BatchSummary{Total: len(urls)}
	if len(urls) == 0 {
		return summary
	}

	workers := opts.Concurrency
	if workers < 1 {
		workers = 1
	}
	if workers > 4 {
		workers = 4
	}
	if workers > len(urls) {
		workers = len(urls)
	}

	Info("Starting batch of %d track(s) · %s · %d parallel worker(s)…", len(urls), strings.ToUpper(opts.Format), workers)
	fmt.Println()

	type job struct {
		idx int
		url string
	}
	jobs := make(chan job, len(urls))
	for i, u := range urls {
		jobs <- job{idx: i + 1, url: u}
	}
	close(jobs)

	var mu sync.Mutex
	var wg sync.WaitGroup

	workerOpts := opts
	workerOpts.QuietProgress = workers > 1

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					return
				}
				if workerOpts.QuietProgress {
					mu.Lock()
					fmt.Printf("  %s[%d/%d]%s Ripping %s…\n", Cyan, j.idx, len(urls), Reset, j.url)
					mu.Unlock()
				} else {
					fmt.Printf("  %s─── Track %d of %d ───%s\n", BoldCyan, j.idx, len(urls), Reset)
				}

				res, err := DownloadAndConvert(ctx, j.url, workerOpts)

				mu.Lock()
				if err != nil {
					summary.Failed++
					Error("[%d/%d] Failed: %v", j.idx, len(urls), err)
				} else {
					summary.Succeeded++
					summary.TotalMB += res.SizeMB
					if res.FilePath != "" {
						summary.LastFile = res.FilePath
					}
					if workerOpts.QuietProgress {
						title := j.url
						if res.Info != nil && res.Info.Title != "" {
							title = res.Info.Title
						}
						Success("[%d/%d] %s (%.1f MB)", j.idx, len(urls), title, res.SizeMB)
					}
				}
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	summary.Elapsed = time.Since(start)
	return summary
}

// RevealInFileManager opens Finder / Explorer / file manager pointing to targetPath.
func RevealInFileManager(targetPath string) error {
	if targetPath == "" {
		return fmt.Errorf("no file or directory path available")
	}
	switch runtime.GOOS {
	case "darwin":
		if fi, err := os.Stat(targetPath); err == nil && !fi.IsDir() {
			return exec.Command("open", "-R", targetPath).Start()
		}
		return exec.Command("open", targetPath).Start()
	case "windows":
		if fi, err := os.Stat(targetPath); err == nil && !fi.IsDir() {
			return exec.Command("explorer", "/select,"+targetPath).Start()
		}
		return exec.Command("explorer", targetPath).Start()
	default:
		dir := targetPath
		if fi, err := os.Stat(targetPath); err == nil && !fi.IsDir() {
			dir = filepath.Dir(targetPath)
		}
		return exec.Command("xdg-open", dir).Start()
	}
}

// UpdateYtDlp attempts to update yt-dlp using its built-in updater or Homebrew.
func UpdateYtDlp(ctx context.Context) error {
	Info("Updating yt-dlp…")
	cmd := exec.CommandContext(ctx, "yt-dlp", "-U")
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err == nil {
		if text != "" {
			fmt.Println("  " + strings.ReplaceAll(text, "\n", "\n  "))
		}
		return nil
	}
	// Homebrew-managed yt-dlp asks users to run `brew upgrade yt-dlp`
	if strings.Contains(strings.ToLower(text), "brew") {
		Info("yt-dlp is managed by Homebrew — running brew upgrade yt-dlp…")
		brewCmd := exec.CommandContext(ctx, "brew", "upgrade", "yt-dlp")
		brewCmd.Stdout = os.Stdout
		brewCmd.Stderr = os.Stderr
		return brewCmd.Run()
	}
	return fmt.Errorf("%s (%w)", text, err)
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}
