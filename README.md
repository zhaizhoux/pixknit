# pixknit

[![CI](https://github.com/zhaizhoux/pixknit/actions/workflows/ci.yml/badge.svg)](https://github.com/zhaizhoux/pixknit/actions/workflows/ci.yml)
[![Live Playground](https://img.shields.io/badge/Live_Calculator-Tile_Cliff_Visualizer-fbbf24?style=flat&logo=googlechrome&logoColor=black)](https://zhaizhoux.github.io/pixknit/)
[![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Zero Dependencies](https://img.shields.io/badge/dependencies-0-brightgreen)](#)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

> **Zero-dependency multimodal vision token, tile-boundary cliff, and optimal-resize auditor for OpenAI, Anthropic Claude, and Google Gemini Vision APIs — reading image headers in `O(header)` memory.**

**[Try the Live Drag-&amp;-Drop Tile-Cliff Visualizer (100% Client-Side) &rarr;](https://zhaizhoux.github.io/pixknit/)** &nbsp;|&nbsp; [中文文档 (README_CN.md)](README_CN.md)

<p align="center">
  <img src="./assets/demo.svg" alt="pixknit diagram comparing 1060x530 OpenAI 512px tile cliff (-61.5%) and 800x800 Gemini 768px tile cliff (-75.0%)" width="100%"/>
</p>

---

## Why `pixknit`?

Sending raw screenshots, PDF renders, or 4K captures to vision LLMs silently burns **33%–75% extra vision tokens** and ruins OCR legibility:

- **OpenAI 512px tile cliff**: A `1060x530` screenshot spills 36 pixels past `1024x512`, jumping from **2 tiles (425 tok)** to **6 tiles (1,105 tok)** — a **+160% bill spike** for 3.4% extra pixels.
- **Gemini 768px tile cliff**: An `800x800` image spills 32 pixels past `768x768`, jumping from **1 tile (258 tok)** to **4 tiles (1,032 tok)** — **4x cost**.
- **Anthropic 1568px / 1.15MP / 5MB / 8000px caps**: A `1280x11520` full-page scroll either returns HTTP 400 or gets silently crushed to `174x1568`, turning text unreadable.

`pixknit` parses PNG, JPEG, GIF, WebP (`VP8`/`VP8L`/`VP8X`), and BMP headers in microseconds without decoding pixel buffers, flags `VS001`–`VS007`, recommends exact tile-aligned target dimensions, and exports a zero-CDN SVG dashboard.

## Rules (`VS001`–`VS007`)

| Rule | Severity | What It Detects |
|---|---|---|
| `VS001` | `HIGH` | Exceeds provider hard limits (`>5MB` Anthropic, `>20MB` OpenAI, or `>8000px` dimension) |
| `VS002` | `HIGH` | Extreme aspect ratio (`>8:1`) whose server-side downscale destroys OCR text legibility |
| `VS003` | `MEDIUM` | Tile-boundary cliff where a `<=12%` trim cuts `>=20%` OpenAI (512px) or Gemini (768px) vision tokens |
| `VS004` | `MEDIUM` | Silent server-side downscaling waste (image exceeds internal cap by >20%) |
| `VS005` | `MEDIUM` | Uncompressed BMP or bloated `>1.5MB` payload (`>1.8 bytes/pixel`) |
| `VS006` | `LOW` | Short side `<128px` risking blurry OCR/chart interpretation |
| `VS007` | `LOW` | Compact `<=512x512` image where OpenAI `detail: "low"` (85 tok) saves 66.7% over `"high"` (255 tok) |

## Quick Start

```bash
# Homebrew (macOS / Linux — no Go toolchain required)
brew install zhaizhoux/tap/pixknit

# Or install with Go 1.22+ (prebuilt macOS/Linux/Windows binaries also in GitHub Releases)
go install github.com/zhaizhoux/pixknit/cmd/pixknit@latest

# Run offline demo (tile cliffs, 4K downscale waste, and clean viewport)
pixknit demo --html vision-report.html

# Plan exact optimal resize dimensions for any screenshot resolution
pixknit plan --size 1060x530

# Audit a folder of screenshots/PDF renders in CI
pixknit scan ./screenshots --provider all --fail-on high --format md
```

### GitHub Action (CI Vision Token & Tile-Cliff Gate)

```yaml
- uses: zhaizhoux/pixknit@v0.2.0
  with:
    target: ./screenshots
    provider: all
    fail-on: high
```

## Real Captured Output (`pixknit demo` & `pixknit plan`)

```text
pixknit — Zero-Dep Multimodal Vision Token & Tile-Boundary Optimizer
======================================================================
Target       : demo/vision-batch (5 image(s), 9.78 MB total)
Health Score : 0/100 (Grade F) | HIGH=3 MEDIUM=5 LOW=0
OpenAI Tok   : 4505 tok (optimal: 3825 tok, save 680 / 15.1%)
Claude Tok   : 4550 tok
Gemini Tok   : 6192 tok (optimal: 4386 tok, save 1806)

Image Breakdown
----------------------------------------------------------------------
FILE                       DIM            SIZE      OPENAI     CLAUDE     GEMINI
dashboard-cliff.png        1060x530     420.0K    1105t(6)       750t    516t(2)
4k-screen-capture.png      3840x2160   6200.0K    1105t(6)      1533t  3096t(12)
fullpage-scroll.png        1280x11520  3100.0K     765t(4)       364t   1032t(4)
gemini-cliff.webp          800x800      180.0K     765t(4)       854t   1032t(4)
clean-viewport.webp        1024x768     115.0K     765t(4)      1049t    516t(2)

Findings
----------------------------------------------------------------------
  [MEDIUM] VS003 TILE_BOUNDARY_CLIFF         dashboard-cliff.png
          OpenAI tile-cliff waste on 1060x530 (6 tiles = 1105 tok): trimming to 1024x512 saves 680 tok (-61.5%).
          Fix: Pre-resize to 1024x512 before API upload to stay cleanly inside 512px tile boundaries.
  [HIGH  ] VS001 PROVIDER_LIMIT_EXCEEDED     4k-screen-capture.png
          Image 3840x2160 (6.05 MB) breaches provider API limits (Anthropic 5MB/8000px or OpenAI 20MB).
          Fix: Resize image below 1568px long edge and re-encode as WebP/JPEG (<1MB) before sending to vision APIs.
  [HIGH  ] VS002 EXTREME_ASPECT_RATIO        fullpage-scroll.png
          Image 1280x11520 has extreme 9.0:1 aspect ratio (>8:1); server-side downscaling destroys OCR legibility.
          Fix: Slice tall full-page screenshots into overlapping viewport tiles (e.g. 1280x1024) instead of sending one strip.
  [MEDIUM] VS003 TILE_BOUNDARY_CLIFF         gemini-cliff.webp
          Gemini tile-cliff waste on 800x800 (4 tiles = 1032 tok): trimming to 768x768 saves 774 tok (-75.0%).
          Fix: Pre-resize to 768x768 to avoid spilling across 768px Gemini tile boundaries.
```

```text
pixknit plan — Optimal Multimodal Resize Matrix for 1060x530 (0.56 MP, 2.00:1)
========================================================================
PROVIDER    SCALED       TILES   TOKENS    OPT_RESIZE   OPT_TOK   SAVINGS / 10K COST
openai      1060x530     6       1105      1024x512     425       -61.5% ($27.62/10k)
anthropic   1060x530     1       750       1060x530     750       -0.0% ($22.50/10k)
gemini      1060x530     2       516       1060x530     516       -0.0% ($6.45/10k)
```

## Architecture

```text
cmd/pixknit/        CLI entrypoint (scan/audit, plan, demo, version) + tests
internal/pix/
  pix.go            O(header) PNG/JPEG/GIF/WebP/BMP parser, OpenAI/Claude/Gemini token math, VS001-VS007 engine
  render.go         Table, Markdown, JSON, and zero-CDN SVG HTML dashboard renderer
  pix_test.go       Unit tests covering vision math, binary headers, rules, and formatters
scripts/smoke.sh    End-to-end binary smoke test
```

## License

[MIT](LICENSE)
