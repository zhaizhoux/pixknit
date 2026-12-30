package pix

import (
	"encoding/binary"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ProviderEstimate holds vision token, tile, scaling, and cost math for one LLM provider.
type ProviderEstimate struct {
	Provider      string  `json:"provider"`
	ScaledWidth   int     `json:"scaled_width"`
	ScaledHeight  int     `json:"scaled_height"`
	Tiles         int     `json:"tiles"`
	Tokens        int     `json:"tokens"`
	LowDetailTok  int     `json:"low_detail_tokens,omitempty"`
	CostPer10kUSD float64 `json:"cost_per_10k_usd"`
	OptimalWidth  int     `json:"optimal_width"`
	OptimalHeight int     `json:"optimal_height"`
	OptimalTokens int     `json:"optimal_tokens"`
	SavedTokens   int     `json:"saved_tokens"`
	SavedPct      float64 `json:"saved_pct"`
}

// ImageAnalysis captures header-only dimensions, byte size, provider estimates, and aspect ratio.
type ImageAnalysis struct {
	File          string             `json:"file"`
	Format        string             `json:"format"`
	Width         int                `json:"width"`
	Height        int                `json:"height"`
	Bytes         int64              `json:"bytes"`
	Megapixels    float64            `json:"megapixels"`
	AspectRatio   float64            `json:"aspect_ratio"`
	BytesPerPixel float64            `json:"bytes_per_pixel"`
	Estimates     []ProviderEstimate `json:"estimates"`
}

// Finding represents one multimodal vision token or limit issue (VS001-VS007).
type Finding struct {
	RuleID     string `json:"rule_id"`
	Kind       string `json:"kind"`
	Severity   string `json:"severity"` // HIGH, MEDIUM, LOW
	File       string `json:"file"`
	Detail     string `json:"detail"`
	Suggestion string `json:"suggestion"`
}

// AuditReport summarizes all inspected images, aggregate vision token costs, savings, and findings.
type AuditReport struct {
	Target              string          `json:"target"`
	ProviderFilter      string          `json:"provider"`
	ImagesCount         int             `json:"images_count"`
	TotalBytes          int64           `json:"total_bytes"`
	TotalOpenAITokens   int             `json:"total_openai_tokens"`
	OptimalOpenAITokens int             `json:"optimal_openai_tokens"`
	TotalClaudeTokens   int             `json:"total_claude_tokens"`
	TotalGeminiTokens   int             `json:"total_gemini_tokens"`
	OptimalGeminiTokens int             `json:"optimal_gemini_tokens"`
	HighCount           int             `json:"high_count"`
	MediumCount         int             `json:"medium_count"`
	LowCount            int             `json:"low_count"`
	HealthScore         int             `json:"health_score"`
	Grade               string          `json:"grade"`
	Images              []ImageAnalysis `json:"images"`
	Findings            []Finding       `json:"findings"`
}

var supportedExts = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".gif":  true,
	".webp": true,
	".bmp":  true,
}

// ParseSize parses a "WxH" string (e.g., "1040x1040" or "2560X1440").
func ParseSize(s string) (int, int, error) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid size %q (expected WxH, e.g. 1920x1080)", s)
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("invalid size %q (width and height must be positive integers)", s)
	}
	return w, h, nil
}

// DecodeHeader inspects only image header bytes (PNG, JPEG, GIF, WebP, BMP) in O(header) memory.
func DecodeHeader(r io.Reader) (int, int, string, error) {
	// Read up to 64KB header buffer to support custom WebP/BMP parsing or stdlib DecodeConfig.
	buf := make([]byte, 64*1024)
	n, err := io.ReadFull(r, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return 0, 0, "", err
	}
	head := buf[:n]
	if len(head) < 12 {
		return 0, 0, "", fmt.Errorf("file too short (%d bytes)", len(head))
	}

	// WebP (RIFF....WEBP)
	if string(head[0:4]) == "RIFF" && string(head[8:12]) == "WEBP" {
		w, h, err := parseWebPHeader(head)
		if err != nil {
			return 0, 0, "", err
		}
		return w, h, "webp", nil
	}

	// BMP ("BM" + DIB header)
	if head[0] == 'B' && head[1] == 'M' && len(head) >= 26 {
		w := int(int32(binary.LittleEndian.Uint32(head[18:22])))
		h := int(int32(binary.LittleEndian.Uint32(head[22:26])))
		if h < 0 {
			h = -h
		}
		if w > 0 && h > 0 {
			return w, h, "bmp", nil
		}
	}

	// Fallback to Go stdlib PNG / JPEG / GIF header decoder.
	cfg, format, err := image.DecodeConfig(strings.NewReader(string(head)))
	if err != nil {
		return 0, 0, "", fmt.Errorf("unsupported or corrupt image header: %w", err)
	}
	return cfg.Width, cfg.Height, format, nil
}

func parseWebPHeader(b []byte) (int, int, error) {
	if len(b) < 25 {
		return 0, 0, fmt.Errorf("truncated WebP header")
	}
	chunk := string(b[12:16])
	switch chunk {
	case "VP8X":
		if len(b) < 30 {
			return 0, 0, fmt.Errorf("truncated VP8X WebP header")
		}
		w := 1 + int(b[24]) | (int(b[25]) << 8) | (int(b[26]) << 16)
		h := 1 + int(b[27]) | (int(b[28]) << 8) | (int(b[29]) << 16)
		return w, h, nil
	case "VP8 ":
		// Lossy VP8 bitstream frame header starts at offset 20, keyframe tag at 23..25 (0x9d 0x01 0x2a)
		if len(b) < 30 || b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0, fmt.Errorf("invalid VP8 keyframe signature")
		}
		w := int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
		h := int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
		return w, h, nil
	case "VP8L":
		// Lossless VP8L: signature 0x2f at offset 20, followed by 14-bit w-1 and 14-bit h-1
		if b[20] != 0x2f {
			return 0, 0, fmt.Errorf("invalid VP8L signature")
		}
		bits := binary.LittleEndian.Uint32(b[21:25])
		w := int(bits&0x3fff) + 1
		h := int((bits>>14)&0x3fff) + 1
		return w, h, nil
	default:
		return 0, 0, fmt.Errorf("unsupported WebP chunk %q", chunk)
	}
}

// EstimateOpenAI computes OpenAI Vision high-detail 512x512 tile math + optimal resize target.
func EstimateOpenAI(w, h int) ProviderEstimate {
	sw, sh := scaleOpenAI(w, h)
	tiles := ceilDiv(sw, 512) * ceilDiv(sh, 512)
	tok := 85 + 170*tiles

	// Find optimal target that eliminates tile-boundary cliff spills (<=12% trim) or server downscaling.
	optW, optH := sw, sh
	bestTok := tok
	if tx := ceilDiv(sw, 512); tx > 1 {
		candW := (tx - 1) * 512
		if float64(sw-candW)/float64(sw) <= 0.12 {
			scale := float64(candW) / float64(sw)
			candH := maxInt(1, int(math.Floor(float64(sh)*scale)))
			csw, csh := scaleOpenAI(candW, candH)
			ctok := 85 + 170*(ceilDiv(csw, 512)*ceilDiv(csh, 512))
			if ctok < bestTok {
				bestTok, optW, optH = ctok, candW, candH
			}
		}
	}
	if ty := ceilDiv(sh, 512); ty > 1 {
		candH := (ty - 1) * 512
		if float64(sh-candH)/float64(sh) <= 0.12 {
			scale := float64(candH) / float64(sh)
			candW := maxInt(1, int(math.Floor(float64(sw)*scale)))
			csw, csh := scaleOpenAI(candW, candH)
			ctok := 85 + 170*(ceilDiv(csw, 512)*ceilDiv(csh, 512))
			if ctok < bestTok {
				bestTok, optW, optH = ctok, candW, candH
			}
		}
	}

	saved := tok - bestTok
	savedPct := 0.0
	if tok > 0 && saved > 0 {
		savedPct = float64(saved) * 100.0 / float64(tok)
	}
	return ProviderEstimate{
		Provider:      "openai",
		ScaledWidth:   sw,
		ScaledHeight:  sh,
		Tiles:         tiles,
		Tokens:        tok,
		LowDetailTok:  85,
		CostPer10kUSD: round4(float64(tok) * 10000.0 * 2.50 / 1_000_000.0),
		OptimalWidth:  optW,
		OptimalHeight: optH,
		OptimalTokens: bestTok,
		SavedTokens:   saved,
		SavedPct:      round1(savedPct),
	}
}

func scaleOpenAI(w, h int) (int, int) {
	fw, fh := float64(w), float64(h)
	if fw > 2048 || fh > 2048 {
		s := 2048.0 / math.Max(fw, fh)
		fw *= s
		fh *= s
	}
	if math.Min(fw, fh) > 768 {
		s := 768.0 / math.Min(fw, fh)
		fw *= s
		fh *= s
	}
	return maxInt(1, int(math.Round(fw))), maxInt(1, int(math.Round(fh)))
}

// EstimateAnthropic computes Anthropic Claude Vision scaling (1568px / 1.15MP) and (w*h)/750 tokens.
func EstimateAnthropic(w, h int) ProviderEstimate {
	fw, fh := float64(w), float64(h)
	if math.Max(fw, fh) > 1568 {
		s := 1568.0 / math.Max(fw, fh)
		fw *= s
		fh *= s
	}
	if fw*fh > 1_150_000 {
		s := math.Sqrt(1_150_000.0 / (fw * fh))
		fw *= s
		fh *= s
	}
	sw, sh := maxInt(1, int(math.Round(fw))), maxInt(1, int(math.Round(fh)))
	tok := int(math.Ceil(float64(sw*sh) / 750.0))
	if tok < 1 {
		tok = 1
	}
	return ProviderEstimate{
		Provider:      "anthropic",
		ScaledWidth:   sw,
		ScaledHeight:  sh,
		Tiles:         1,
		Tokens:        tok,
		CostPer10kUSD: round4(float64(tok) * 10000.0 * 3.00 / 1_000_000.0),
		OptimalWidth:  sw,
		OptimalHeight: sh,
		OptimalTokens: tok,
		SavedTokens:   0,
		SavedPct:      0,
	}
}

// EstimateGemini computes Google Gemini Vision token math (<=384px = 258 tok, else 768x768 tiles * 258).
func EstimateGemini(w, h int) ProviderEstimate {
	sw, sh := scaleGemini(w, h)
	tiles, tok := geminiTilesAndTokens(sw, sh)

	optW, optH := sw, sh
	bestTok := tok
	if tx := ceilDiv(sw, 768); tx > 1 {
		candW := (tx - 1) * 768
		if float64(sw-candW)/float64(sw) <= 0.12 {
			scale := float64(candW) / float64(sw)
			candH := maxInt(1, int(math.Floor(float64(sh)*scale)))
			_, ctok := geminiTilesAndTokens(candW, candH)
			if ctok < bestTok {
				bestTok, optW, optH = ctok, candW, candH
			}
		}
	}
	if ty := ceilDiv(sh, 768); ty > 1 {
		candH := (ty - 1) * 768
		if float64(sh-candH)/float64(sh) <= 0.12 {
			scale := float64(candH) / float64(sh)
			candW := maxInt(1, int(math.Floor(float64(sw)*scale)))
			_, ctok := geminiTilesAndTokens(candW, candH)
			if ctok < bestTok {
				bestTok, optW, optH = ctok, candW, candH
			}
		}
	}

	saved := tok - bestTok
	savedPct := 0.0
	if tok > 0 && saved > 0 {
		savedPct = float64(saved) * 100.0 / float64(tok)
	}
	return ProviderEstimate{
		Provider:      "gemini",
		ScaledWidth:   sw,
		ScaledHeight:  sh,
		Tiles:         tiles,
		Tokens:        tok,
		CostPer10kUSD: round4(float64(tok) * 10000.0 * 1.25 / 1_000_000.0),
		OptimalWidth:  optW,
		OptimalHeight: optH,
		OptimalTokens: bestTok,
		SavedTokens:   saved,
		SavedPct:      round1(savedPct),
	}
}

func scaleGemini(w, h int) (int, int) {
	fw, fh := float64(w), float64(h)
	if math.Max(fw, fh) > 3072 {
		s := 3072.0 / math.Max(fw, fh)
		fw *= s
		fh *= s
	}
	return maxInt(1, int(math.Round(fw))), maxInt(1, int(math.Round(fh)))
}

func geminiTilesAndTokens(w, h int) (int, int) {
	if w <= 384 && h <= 384 {
		return 1, 258
	}
	tiles := ceilDiv(w, 768) * ceilDiv(h, 768)
	return tiles, tiles * 258
}

// AnalyzeDimensions constructs an ImageAnalysis from known dimensions and file size.
func AnalyzeDimensions(file, format string, w, h int, bytes int64, providerFilter string) ImageAnalysis {
	pixels := float64(w) * float64(h)
	ratio := float64(maxInt(w, h)) / float64(maxInt(1, minInt(w, h)))
	bpp := 0.0
	if pixels > 0 && bytes > 0 {
		bpp = float64(bytes) / pixels
	}
	pf := strings.ToLower(strings.TrimSpace(providerFilter))
	if pf == "" {
		pf = "all"
	}
	var ests []ProviderEstimate
	if pf == "all" || pf == "openai" {
		ests = append(ests, EstimateOpenAI(w, h))
	}
	if pf == "all" || pf == "anthropic" || pf == "claude" {
		ests = append(ests, EstimateAnthropic(w, h))
	}
	if pf == "all" || pf == "gemini" || pf == "google" {
		ests = append(ests, EstimateGemini(w, h))
	}
	return ImageAnalysis{
		File:          file,
		Format:        format,
		Width:         w,
		Height:        h,
		Bytes:         bytes,
		Megapixels:    round2(pixels / 1_000_000.0),
		AspectRatio:   round2(ratio),
		BytesPerPixel: round2(bpp),
		Estimates:     ests,
	}
}

// ScanPath inspects a single image file or recursively walks a directory of images.
func ScanPath(target, providerFilter string) (*AuditReport, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", target, err)
	}
	var files []string
	if !info.IsDir() {
		files = []string{target}
	} else {
		err = filepath.WalkDir(target, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				if d.Name() == ".git" || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if supportedExts[strings.ToLower(filepath.Ext(p))] {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %s: %w", target, err)
		}
		sort.Strings(files)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no supported image files (.png/.jpg/.jpeg/.gif/.webp/.bmp) found in %s", target)
	}
	items := make([]ImageAnalysis, 0, len(files))
	for _, p := range files {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", p, err)
		}
		f, err := os.Open(p)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", p, err)
		}
		w, h, format, decErr := DecodeHeader(f)
		_ = f.Close()
		if decErr != nil {
			return nil, fmt.Errorf("decode %s: %w", p, decErr)
		}
		rel := p
		if info.IsDir() {
			if r, rerr := filepath.Rel(target, p); rerr == nil {
				rel = r
			}
		}
		items = append(items, AnalyzeDimensions(rel, format, w, h, fi.Size(), providerFilter))
	}
	return Audit(target, providerFilter, items), nil
}

// Audit runs VS001-VS007 multimodal vision efficiency and limit rules over analyzed images.
func Audit(target, providerFilter string, items []ImageAnalysis) *AuditReport {
	if strings.TrimSpace(providerFilter) == "" {
		providerFilter = "all"
	}
	rep := &AuditReport{
		Target:         target,
		ProviderFilter: providerFilter,
		ImagesCount:    len(items),
		Images:         items,
	}

	add := func(rule, kind, sev, file, detail, sug string) {
		rep.Findings = append(rep.Findings, Finding{
			RuleID:     rule,
			Kind:       kind,
			Severity:   sev,
			File:       file,
			Detail:     detail,
			Suggestion: sug,
		})
		switch sev {
		case "HIGH":
			rep.HighCount++
		case "MEDIUM":
			rep.MediumCount++
		case "LOW":
			rep.LowCount++
		}
	}

	for _, img := range items {
		rep.TotalBytes += img.Bytes
		var oa, cl, gm *ProviderEstimate
		for i := range img.Estimates {
			e := &img.Estimates[i]
			switch e.Provider {
			case "openai":
				oa = e
				rep.TotalOpenAITokens += e.Tokens
				rep.OptimalOpenAITokens += e.OptimalTokens
			case "anthropic":
				cl = e
				rep.TotalClaudeTokens += e.Tokens
			case "gemini":
				gm = e
				rep.TotalGeminiTokens += e.Tokens
				rep.OptimalGeminiTokens += e.OptimalTokens
			}
		}

		// VS001: Hard provider limit exceeded (>20MB, or Anthropic >5MB / >8000px)
		if img.Bytes > 20*1024*1024 || maxInt(img.Width, img.Height) > 8000 || (cl != nil && img.Bytes > 5*1024*1024) {
			add("VS001", "PROVIDER_LIMIT_EXCEEDED", "HIGH", img.File,
				fmt.Sprintf("Image %dx%d (%.2f MB) breaches provider API limits (Anthropic 5MB/8000px or OpenAI 20MB).",
					img.Width, img.Height, float64(img.Bytes)/(1024*1024)),
				"Resize image below 1568px long edge and re-encode as WebP/JPEG (<1MB) before sending to vision APIs.")
		}

		// VS002: Extreme aspect ratio (>8:1)
		if img.AspectRatio > 8.0 {
			add("VS002", "EXTREME_ASPECT_RATIO", "HIGH", img.File,
				fmt.Sprintf("Image %dx%d has extreme %.1f:1 aspect ratio (>8:1); server-side downscaling destroys OCR legibility.",
					img.Width, img.Height, img.AspectRatio),
				"Slice tall full-page screenshots into overlapping viewport tiles (e.g. 1280x1024) instead of sending one strip.")
		}

		// VS003: Tile-boundary cliff waste (small <=12% trim drops >=20% tokens)
		if oa != nil && oa.SavedPct >= 20.0 {
			add("VS003", "TILE_BOUNDARY_CLIFF", "MEDIUM", img.File,
				fmt.Sprintf("OpenAI tile-cliff waste on %dx%d (%d tiles = %d tok): trimming to %dx%d saves %d tok (-%.1f%%).",
					img.Width, img.Height, oa.Tiles, oa.Tokens, oa.OptimalWidth, oa.OptimalHeight, oa.SavedTokens, oa.SavedPct),
				fmt.Sprintf("Pre-resize to %dx%d before API upload to stay cleanly inside 512px tile boundaries.", oa.OptimalWidth, oa.OptimalHeight))
		} else if gm != nil && gm.SavedPct >= 20.0 {
			add("VS003", "TILE_BOUNDARY_CLIFF", "MEDIUM", img.File,
				fmt.Sprintf("Gemini tile-cliff waste on %dx%d (%d tiles = %d tok): trimming to %dx%d saves %d tok (-%.1f%%).",
					img.Width, img.Height, gm.Tiles, gm.Tokens, gm.OptimalWidth, gm.OptimalHeight, gm.SavedTokens, gm.SavedPct),
				fmt.Sprintf("Pre-resize to %dx%d to avoid spilling across 768px Gemini tile boundaries.", gm.OptimalWidth, gm.OptimalHeight))
		}

		// VS004: Silent server-side downscaling waste
		if (oa != nil && (img.Width > oa.ScaledWidth*12/10 || img.Height > oa.ScaledHeight*12/10)) ||
			(cl != nil && (img.Width > cl.ScaledWidth*12/10 || img.Height > cl.ScaledHeight*12/10)) {
			targetW, targetH := img.Width, img.Height
			if cl != nil {
				targetW, targetH = cl.ScaledWidth, cl.ScaledHeight
			} else if oa != nil {
				targetW, targetH = oa.ScaledWidth, oa.ScaledHeight
			}
			add("VS004", "SERVER_DOWNSCALE_WASTE", "MEDIUM", img.File,
				fmt.Sprintf("Image %dx%d (%.2f MP) exceeds provider internal cap and will be silently downscaled to ~%dx%d.",
					img.Width, img.Height, img.Megapixels, targetW, targetH),
				fmt.Sprintf("Downscale client-side with Lanczos to %dx%d to cut upload bandwidth and preserve sharp OCR text.", targetW, targetH))
		}

		// VS005: Uncompressed / bloated payload
		if img.Format == "bmp" || (img.Bytes > 1500*1024 && img.BytesPerPixel > 1.8) {
			add("VS005", "UNCOMPRESSED_PAYLOAD_BLOAT", "MEDIUM", img.File,
				fmt.Sprintf("Image %s (%dx%d) weighs %.2f MB (%.2f bytes/pixel) — bloated transfer payload.",
					img.Format, img.Width, img.Height, float64(img.Bytes)/(1024*1024), img.BytesPerPixel),
				"Re-encode photos/screenshots to WebP or JPEG (q=85) or 8-bit indexed PNG to reduce base64 payload by 60-85%.")
		}

		// VS006: Tiny / blurry OCR risk (<128px)
		if minInt(img.Width, img.Height) < 128 {
			add("VS006", "LOW_RES_OCR_RISK", "LOW", img.File,
				fmt.Sprintf("Image %dx%d has short side <128px; fine text or chart labels may be unreadable.", img.Width, img.Height),
				"Capture UI regions or cropped text at >=256px short edge (or 2x Retina DPI).")
		}

		// VS007: detail:high overkill on small <=512x512 images
		if oa != nil && img.Width <= 512 && img.Height <= 512 && minInt(img.Width, img.Height) >= 128 {
			add("VS007", "HIGH_DETAIL_OVERKILL", "LOW", img.File,
				fmt.Sprintf("Compact %dx%d image costs 255 tok in OpenAI detail:high vs 85 tok in detail:low (66.7%% savings).", img.Width, img.Height),
				"Use `detail: \"low\"` for classification/routing/thumbnail tasks where dense micro-OCR is not required.")
		}
	}

	score := 100 - rep.HighCount*20 - rep.MediumCount*12 - rep.LowCount*5
	if score < 0 {
		score = 0
	}
	rep.HealthScore = score
	switch {
	case score >= 90:
		rep.Grade = "A"
	case score >= 80:
		rep.Grade = "B"
	case score >= 70:
		rep.Grade = "C"
	case score >= 55:
		rep.Grade = "D"
	default:
		rep.Grade = "F"
	}
	return rep
}

func ceilDiv(a, b int) int {
	return (a + b - 1) / b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
