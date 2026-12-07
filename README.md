# Konversion v2.0

```
 ██╗  ██╗ ██████╗ ███╗   ██╗██╗   ██╗███████╗██████╗ ███████╗██╗ ██████╗ ███╗   ██╗
 ██║ ██╔╝██╔═══██╗████╗  ██║██║   ██║██╔════╝██╔══██╗██╔════╝██║██╔═══██╗████╗  ██║
 █████╔╝ ██║   ██║██╔██╗ ██║██║   ██║█████╗  ██████╔╝███████╗██║██║   ██║██╔██╗ ██║
 ██╔═██╗ ██║   ██║██║╚██╗██║╚██╗ ██╔╝██╔══╝  ██╔══██╗╚════██║██║██║   ██║██║╚██╗██║
 ██║  ██╗╚██████╔╝██║ ╚████║ ╚████╔╝ ███████╗██║  ██║███████║██║╚██████╔╝██║ ╚████║
 ╚═╝  ╚═╝ ╚═════╝ ╚═╝  ╚═══╝  ╚═══╝  ╚══════╝╚═╝  ╚═╝╚══════╝╚═╝ ╚═════╝ ╚═╝  ╚═══╝
```

**Producer-grade audio ripper & converter for the terminal.** Paste any link—or just type a song name—and get DAW-ready **WAV, FLAC, MP3, M4A, or OPUS** in seconds.

Built for music producers, beatmakers, and artists who want clean audio without sketchy ad-filled websites or bloated apps.

---

## What’s New in v2.0

- **5 Audio Formats for Producers & Listeners:** `mp3` (320k default), `wav` (uncompressed DAW-ready), `flac` (lossless), `m4a` (Apple Music / iPhone), and `opus`
- **Sample Clip Trimming (`--trim 0:30-1:15` or `/trim 0:30 1:15`):** Rip only the exact 16-bar sample you need instead of downloading a full 10-minute video
- **Built-In YouTube Search:** Just type any track or sample name directly at the prompt (e.g. `nujabes feather instrumental`) and pick from the top 5 results—zero browser tabs
- **Expanded URL Support:** YouTube (`watch`, `youtu.be`, `shorts`, `music.youtube.com`, `m.youtube.com`, `live`, `playlists`), **SoundCloud**, **Bandcamp**, **Mixcloud**, and **Vimeo**
- **Playlists & Parallel Batch Downloads (`-batch urls.txt -j 3`):** Smart playlist detection (single track vs. full playlist) with concurrent worker pool
- **EBU R128 Loudness Normalization (`-norm` / `/norm`):** Optional `-14 LUFS` leveling via `ffmpeg`
- **Post-Rip Audio Verification (`ffprobe`):** Displays exact saved path, file size, sample rate (`48.0 kHz`), channels, and bitrate
- **Persistent Config & History:** Settings auto-save to `~/.konversion.json`, and `/history` + `/open` let you review recent rips and reveal files straight in Finder
- **Resilient YouTube Client Fallbacks + Cookie Support:** Automatic player-client retry on HTTP 403 plus optional `/cookies chrome` (or `safari`/`firefox`/`brave`) for age-gated tracks

---

## Quick Install (macOS / Linux)

Open **Terminal** and paste this single command:

```bash
curl -fsSL https://raw.githubusercontent.com/Stvn444/Konversion/main/install.sh | bash
```

Dependencies (`yt-dlp` and `ffmpeg`) are checked automatically, or install manually:

```bash
brew install yt-dlp ffmpeg        # macOS
sudo apt install ffmpeg && pipx install yt-dlp   # Ubuntu/Debian
```

---

## Two Ways to Use Konversion

### 1. Interactive Studio Mode (just run `konversion`)

```bash
konversion
```

```
  [ WAV Lossless │ ~/Downloads │ Clip 0:42 → 1:05 │ Norm -14 LUFS ]
  ❯ https://youtu.be/dQw4w9WgXcQ
```

**Interactive Slash Commands:**
- `/format wav` — switch between `mp3`, `wav`, `flac`, `m4a`, `opus` (persisted)
- `/quality 320` — set lossy bitrate (`128`–`320`)
- `/dir ~/Music/Samples` — change output folder (persisted)
- `/trim 0:30 1:15` — clip a sample window (`/trim off` to clear)
- `/norm` — toggle `-14 LUFS` loudness normalization
- `/cookies chrome` — use browser cookies (`chrome`, `safari`, `firefox`, `brave`, `off`)
- `/workers 3` — parallel workers (`1`–`4`) for playlists & batches
- `/open` — reveal last saved file in Finder / Explorer
- `/history` — show last 10 conversions
- `/update` — update `yt-dlp` cleanly
- `/help` — show all commands

Or just **type a song name** (no URL needed) to search YouTube and pick `[1-5]` right in the terminal!

### 2. One-Shot CLI Mode (great for scripts & fast rips)

```bash
# Quick 320kbps MP3
konversion "https://youtu.be/dQw4w9WgXcQ"

# Rip a 30-second DAW-ready WAV sample normalized to -14 LUFS and open in Finder
konversion -f wav -trim 0:45-1:15 -norm -open -o ~/Music/Samples "https://youtu.be/dQw4w9WgXcQ"

# Search YouTube from CLI
konversion -f wav -search "bill evans peace piece"

# Download an entire playlist with 3 parallel workers
konversion -f flac -playlist -j 3 "https://www.youtube.com/playlist?list=..."

# Batch convert a list of URLs from a text file
konversion -batch urls.txt -f mp3 -j 3
```

---

## Disclaimer

Konversion is provided for **personal and educational use only** for downloading content you own, have permission to download, or are permitted to use under applicable law. You are solely responsible for complying with copyright laws and platform Terms of Service.

## License

MIT — do whatever you want with it.
