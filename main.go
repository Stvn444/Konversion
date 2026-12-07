package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
)

var reader = bufio.NewReader(os.Stdin)

func main() {
	cfg := LoadConfig()

	// CLI flags (all optional — running bare `konversion` launches Interactive Studio Mode)
	formatFlag := flag.String("f", cfg.Format, "Output audio format: mp3, wav, flac, m4a, opus")
	qualityFlag := flag.Int("q", cfg.Quality, "Lossy audio bitrate in kbps (128, 192, 256, 320)")
	outputFlag := flag.String("o", cfg.OutputDir, "Output directory")
	trimFlag := flag.String("trim", "", "Clip sample range, e.g. 0:30-1:15 or 45-90")
	normFlag := flag.Bool("norm", cfg.Normalize, "Apply EBU R128 loudness normalization (-14 LUFS)")
	noMetaFlag := flag.Bool("no-meta", cfg.NoMeta, "Skip embedding metadata and cover art")
	keepVideoFlag := flag.Bool("k", cfg.KeepVideo, "Keep original downloaded video file")
	playlistFlag := flag.Bool("playlist", false, "Download entire playlist when given a playlist URL")
	batchFlag := flag.String("batch", "", "Path to text file with one URL per line")
	searchFlag := flag.String("search", "", "Search YouTube from CLI and pick a track to rip")
	cookiesFlag := flag.String("cookies", cfg.CookiesFrom, "Browser cookies for age-gated tracks (chrome, safari, firefox, brave)")
	workersFlag := flag.Int("j", cfg.Concurrency, "Parallel download workers for playlists/batch (1-4)")
	openFlag := flag.Bool("open", false, "Reveal downloaded file in Finder/Explorer when done")
	verboseFlag := flag.Bool("v", false, "Verbose yt-dlp / ffmpeg output")
	versionFlag := flag.Bool("version", false, "Print Konversion version and exit")

	flag.Usage = func() {
		PrintBanner()
		fmt.Printf("  %sUsage:%s\n", BoldCyan, Reset)
		fmt.Println("    konversion                           Launch Interactive Studio Mode")
		fmt.Println("    konversion [flags] <url> [url...]    One-shot convert one or more URLs")
		fmt.Println("    konversion -f wav -trim 0:30-1:15 <url>")
		fmt.Println("    konversion -search \"nujabes instrumental\"")
		fmt.Println("    konversion -batch urls.txt -j 3")
		fmt.Println()
		fmt.Printf("  %sFlags:%s\n", BoldCyan, Reset)
		flag.PrintDefaults()
		fmt.Println()
	}

	flag.Parse()

	if *versionFlag {
		ytVer, ffVer := DependencyVersions()
		fmt.Printf("Konversion v%s (yt-dlp %s · ffmpeg %s)\n", version, ytVer, ffVer)
		return
	}

	if !IsSupportedFormat(*formatFlag) {
		Error("Unsupported format %q. Supported: %s", *formatFlag, strings.Join(SupportedFormats, ", "))
		os.Exit(1)
	}

	trimRange, err := ParseTrimSpec(*trimFlag)
	if err != nil {
		Error("Invalid -trim range: %v", err)
		os.Exit(1)
	}

	opts := Options{
		Format:      strings.ToLower(strings.TrimSpace(*formatFlag)),
		Quality:     *qualityFlag,
		OutputDir:   ExpandPath(*outputFlag),
		Trim:        trimRange,
		Normalize:   *normFlag,
		NoMeta:      *noMetaFlag,
		KeepVideo:   *keepVideoFlag,
		CookiesFrom: strings.TrimSpace(*cookiesFlag),
		Concurrency: *workersFlag,
		Verbose:     *verboseFlag,
	}

	PrintBanner()

	if err := CheckDependencies(); err != nil {
		Error("%v", err)
		os.Exit(1)
	}
	ytVer, ffVer := DependencyVersions()
	if ytVer != "" || ffVer != "" {
		fmt.Printf("  %sReady:%s yt-dlp %s · ffmpeg %s\n\n", Green, Reset, ytVer, ffVer)
	}

	_ = os.MkdirAll(opts.OutputDir, 0755)

	// Non-interactive CLI mode if URLs, -batch, or -search were passed
	positional := flag.Args()
	if *batchFlag != "" || *searchFlag != "" || len(positional) > 0 {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		var lastSaved string

		if *searchFlag != "" {
			chosen, err := interactiveSearchPick(ctx, *searchFlag, opts.Verbose)
			if err != nil {
				Error("%v", err)
				os.Exit(1)
			}
			if chosen == "" {
				return
			}
			res, err := DownloadAndConvert(ctx, chosen, opts)
			if err != nil {
				Error("%v", err)
				os.Exit(1)
			}
			lastSaved = res.FilePath
		}

		var batchURLs []string
		if *batchFlag != "" {
			fileURLs, err := readURLFile(*batchFlag)
			if err != nil {
				Error("Cannot read batch file: %v", err)
				os.Exit(1)
			}
			batchURLs = append(batchURLs, fileURLs...)
		}

		for _, raw := range positional {
			parsed := ParseInput(raw)
			switch parsed.Kind {
			case InputYouTubePlaylist:
				pl, err := FetchPlaylistEntries(ctx, parsed.URL, opts)
				if err != nil {
					Error("%v", err)
					continue
				}
				Info("Playlist %q (%d tracks)", pl.Title, len(pl.Entries))
				for _, e := range pl.Entries {
					if u := e.WatchURL(); u != "" {
						batchURLs = append(batchURLs, u)
					}
				}
			case InputYouTubeVideoInPlaylist:
				if *playlistFlag {
					pl, err := FetchPlaylistEntries(ctx, parsed.URL, opts)
					if err != nil {
						Error("%v", err)
						continue
					}
					Info("Playlist %q (%d tracks)", pl.Title, len(pl.Entries))
					for _, e := range pl.Entries {
						if u := e.WatchURL(); u != "" {
							batchURLs = append(batchURLs, u)
						}
					}
				} else {
					batchURLs = append(batchURLs, parsed.SingleURL)
				}
			case InputYouTubeVideo, InputOtherAudioURL:
				batchURLs = append(batchURLs, parsed.SingleURL)
			default:
				Error("Invalid URL: %q", raw)
			}
		}

		if len(batchURLs) == 1 {
			res, err := DownloadAndConvert(ctx, batchURLs[0], opts)
			if err != nil {
				Error("%v", err)
				os.Exit(1)
			}
			lastSaved = res.FilePath
		} else if len(batchURLs) > 1 {
			sum := DownloadBatch(ctx, batchURLs, opts)
			PrintBatchSummary(sum)
			lastSaved = sum.LastFile
			if sum.Succeeded == 0 {
				os.Exit(1)
			}
		}

		if *openFlag && lastSaved != "" {
			_ = RevealInFileManager(lastSaved)
		}
		return
	}

	// Interactive Studio REPL Mode
	runInteractiveREPL(cfg, opts)
}

func runInteractiveREPL(cfg Config, opts Options) {
	var lastSavedPath string

	fmt.Printf("  %sTip:%s Type %s/help%s for formats (WAV/FLAC/MP3), sample trimming, normalization & more.\n\n",
		Dim, Reset, Bold, Reset)

	for {
		PrintStatusBar(opts)
		fmt.Printf("  %s❯%s ", BoldCyan, Reset)
		input, err := reader.ReadString('\n')
		if err != nil {
			fmt.Println("\n  Goodbye!")
			return
		}
		input = strings.TrimSpace(input)

		if input == "" {
			continue
		}
		lower := strings.ToLower(input)
		if lower == "quit" || lower == "q" || lower == "exit" || lower == "/quit" || lower == "/exit" {
			fmt.Println("  Goodbye!")
			return
		}

		// Handle slash commands
		if strings.HasPrefix(input, "/") {
			handleSlashCommand(input, &cfg, &opts, lastSavedPath)
			continue
		}

		// Run each download under a per-job interruptible context so Ctrl+C cancels
		// the current rip without abruptly crashing the REPL.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

		parsed := ParseInput(input)
		switch parsed.Kind {
		case InputInvalid:
			Error("Unrecognized URL. Paste a YouTube, SoundCloud, or Bandcamp URL — or type a song name to search.")
			fmt.Println()
			stop()
			continue

		case InputSearchQuery:
			chosen, err := interactiveSearchPick(ctx, parsed.SearchTerm, opts.Verbose)
			if err != nil {
				Error("%v", err)
			} else if chosen != "" {
				res, err := DownloadAndConvert(ctx, chosen, opts)
				if err != nil {
					Error("%v", err)
				} else if res != nil && res.FilePath != "" {
					lastSavedPath = res.FilePath
				}
			}

		case InputYouTubeVideo, InputOtherAudioURL:
			res, err := DownloadAndConvert(ctx, parsed.SingleURL, opts)
			if err != nil {
				Error("%v", err)
			} else if res != nil && res.FilePath != "" {
				lastSavedPath = res.FilePath
			}

		case InputYouTubeVideoInPlaylist:
			fmt.Printf("\n  %sThis link is part of a playlist.%s\n", BoldYellow, Reset)
			fmt.Printf("  %s[1]%s Download single video only   %s[2]%s Download entire playlist   %s[c]%s Cancel\n",
				BoldCyan, Reset, BoldCyan, Reset, Dim, Reset)
			fmt.Printf("  %sChoice [1]:%s ", Bold, Reset)
			choice, _ := reader.ReadString('\n')
			choice = strings.TrimSpace(strings.ToLower(choice))
			if choice == "c" || choice == "cancel" {
				Info("Cancelled.")
			} else if choice == "2" {
				lastSavedPath = runPlaylistFlow(ctx, parsed.URL, opts, lastSavedPath)
			} else {
				res, err := DownloadAndConvert(ctx, parsed.SingleURL, opts)
				if err != nil {
					Error("%v", err)
				} else if res != nil && res.FilePath != "" {
					lastSavedPath = res.FilePath
				}
			}

		case InputYouTubePlaylist:
			lastSavedPath = runPlaylistFlow(ctx, parsed.URL, opts, lastSavedPath)
		}

		stop()
		fmt.Println()
	}
}

func runPlaylistFlow(ctx context.Context, playlistURL string, opts Options, prevLast string) string {
	pl, err := FetchPlaylistEntries(ctx, playlistURL, opts)
	if err != nil {
		Error("%v", err)
		return prevLast
	}
	if len(pl.Entries) == 0 {
		Warn("Playlist appears empty or private.")
		return prevLast
	}

	Info("Playlist: %s%s%s (%d tracks)", Bold, pl.Title, Reset, len(pl.Entries))
	fmt.Printf("  Download all %d tracks as %s? [Y/n]: ", len(pl.Entries), strings.ToUpper(opts.Format))
	ans, _ := reader.ReadString('\n')
	ans = strings.TrimSpace(strings.ToLower(ans))
	if ans == "n" || ans == "no" {
		Info("Cancelled.")
		return prevLast
	}

	urls := make([]string, 0, len(pl.Entries))
	for _, e := range pl.Entries {
		if u := e.WatchURL(); u != "" {
			urls = append(urls, u)
		}
	}
	sum := DownloadBatch(ctx, urls, opts)
	PrintBatchSummary(sum)
	if sum.LastFile != "" {
		return sum.LastFile
	}
	return prevLast
}

func interactiveSearchPick(ctx context.Context, query string, verbose bool) (string, error) {
	results, err := SearchYouTube(ctx, query, 5, verbose)
	if err != nil {
		return "", err
	}
	if len(results) == 0 {
		Warn("No YouTube results found for %q.", query)
		return "", nil
	}
	PrintSearchResults(query, results)
	fmt.Printf("  %sPick [1-%d] to rip (or Enter to cancel):%s ", Bold, len(results), Reset)
	line, _ := reader.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" || strings.EqualFold(line, "c") {
		Info("Search cancelled.")
		return "", nil
	}
	idx, err := strconv.Atoi(line)
	if err != nil || idx < 1 || idx > len(results) {
		Warn("Invalid selection %q.", line)
		return "", nil
	}
	return results[idx-1].WatchURL(), nil
}

func handleSlashCommand(raw string, cfg *Config, opts *Options, lastSavedPath string) {
	fields := strings.Fields(raw)
	cmd := strings.ToLower(fields[0])
	arg := strings.TrimSpace(strings.TrimPrefix(raw, fields[0]))

	persist := func() {
		cfg.Format = opts.Format
		cfg.Quality = opts.Quality
		cfg.OutputDir = opts.OutputDir
		cfg.Normalize = opts.Normalize
		cfg.NoMeta = opts.NoMeta
		cfg.CookiesFrom = opts.CookiesFrom
		cfg.Concurrency = opts.Concurrency
		_ = SaveConfig(*cfg)
	}

	switch cmd {
	case "/help", "/h", "/?":
		PrintInteractiveHelp()

	case "/format", "/fmt", "/f":
		if arg == "" {
			Info("Current format: %s (options: %s)", strings.ToUpper(opts.Format), strings.Join(SupportedFormats, ", "))
			return
		}
		f := strings.ToLower(arg)
		if !IsSupportedFormat(f) {
			Error("Unsupported format %q. Choose from: %s", f, strings.Join(SupportedFormats, ", "))
			return
		}
		opts.Format = f
		persist()
		Success("Format set to %s (saved)", strings.ToUpper(f))

	case "/quality", "/q":
		if arg == "" {
			Info("Current bitrate: %d kbps (used for mp3, m4a, opus)", opts.Quality)
			return
		}
		q, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(arg), "k"))
		if err != nil || q < 64 || q > 320 {
			Error("Invalid bitrate %q. Try 128, 192, 256, or 320.", arg)
			return
		}
		opts.Quality = q
		persist()
		Success("Quality set to %d kbps (saved)", q)

	case "/dir", "/out", "/o":
		if arg == "" {
			Info("Output directory: %s", opts.OutputDir)
			return
		}
		expanded := ExpandPath(strings.Trim(arg, `"'`))
		if err := os.MkdirAll(expanded, 0755); err != nil {
			Error("Cannot use folder %q: %v", expanded, err)
			return
		}
		opts.OutputDir = expanded
		persist()
		Success("Output folder set to %s (saved)", shortenHome(expanded))

	case "/trim", "/clip":
		if arg == "" {
			Info("Current clip range: %s  (usage: /trim 0:30 1:15  or  /trim off)", opts.Trim.Label())
			return
		}
		tr, err := ParseTrimSpec(arg)
		if err != nil {
			Error("%v", err)
			return
		}
		opts.Trim = tr
		if tr.Active() {
			Success("Sample clip trim enabled: %s (active for upcoming rips; /trim off to clear)", tr.Label())
		} else {
			Success("Sample clip trim cleared (downloading full tracks)")
		}

	case "/norm", "/normalize":
		opts.Normalize = !opts.Normalize
		persist()
		if opts.Normalize {
			Success("Loudness normalization ON (-14 LUFS EBU R128, saved)")
		} else {
			Success("Loudness normalization OFF (saved)")
		}

	case "/meta":
		opts.NoMeta = !opts.NoMeta
		persist()
		if opts.NoMeta {
			Success("Metadata & cover art embedding OFF (saved)")
		} else {
			Success("Metadata & cover art embedding ON (saved)")
		}

	case "/cookies":
		if arg == "" {
			cur := opts.CookiesFrom
			if cur == "" {
				cur = "OFF"
			}
			Info("Browser cookies: %s (usage: /cookies chrome | safari | firefox | brave | off)", cur)
			return
		}
		v := strings.ToLower(arg)
		if v == "off" || v == "none" || v == "clear" {
			opts.CookiesFrom = ""
			persist()
			Success("Browser cookies disabled (saved)")
			return
		}
		opts.CookiesFrom = v
		persist()
		Success("Browser cookies set to %q (saved)", v)

	case "/workers", "/j":
		w, err := strconv.Atoi(arg)
		if err != nil || w < 1 || w > 4 {
			Error("Workers must be 1–4 (usage: /workers 3)")
			return
		}
		opts.Concurrency = w
		persist()
		Success("Parallel workers set to %d (saved)", w)

	case "/open":
		target := lastSavedPath
		if target == "" {
			target = opts.OutputDir
		}
		if err := RevealInFileManager(target); err != nil {
			Error("Could not open %s: %v", target, err)
		} else {
			Success("Opened %s", shortenHome(target))
		}

	case "/history", "/hist":
		PrintHistory(LoadHistory())

	case "/update":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := UpdateYtDlp(ctx); err != nil {
			Error("Update failed: %v", err)
		} else {
			Success("yt-dlp is up to date!")
		}

	case "/reset":
		*cfg = DefaultConfig()
		_ = SaveConfig(*cfg)
		opts.Format = cfg.Format
		opts.Quality = cfg.Quality
		opts.OutputDir = cfg.OutputDir
		opts.Normalize = cfg.Normalize
		opts.NoMeta = cfg.NoMeta
		opts.CookiesFrom = cfg.CookiesFrom
		opts.Concurrency = cfg.Concurrency
		opts.Trim = TrimRange{}
		Success("Reset all Konversion settings to defaults (MP3 320k · ~/Downloads)")

	default:
		Warn("Unknown command %q. Type /help to see all commands.", cmd)
	}
	fmt.Println()
}

func readURLFile(path string) ([]string, error) {
	f, err := os.Open(ExpandPath(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var urls []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		urls = append(urls, line)
	}
	return urls, sc.Err()
}
