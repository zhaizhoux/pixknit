package pix

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProviderVisionMathAndCliffs(t *testing.T) {
	// OpenAI exact math: 1024x1024 -> scales to 768x768 -> 2x2=4 tiles -> 85 + 170*4 = 765
	oaClean := EstimateOpenAI(1024, 1024)
	if oaClean.Tiles != 4 || oaClean.Tokens != 765 {
		t.Fatalf("expected 1024x1024 OpenAI 4 tiles / 765 tok, got %+v", oaClean)
	}

	// OpenAI tile cliff: 1060x530 -> 3x2=6 tiles (1105 tok); trimming 3.4% to 1024x512 -> 2x1=2 tiles (425 tok) -> 61.5% savings!
	oaCliff := EstimateOpenAI(1060, 530)
	if oaCliff.Tiles != 6 || oaCliff.OptimalTokens != 425 || oaCliff.SavedPct < 60.0 {
		t.Fatalf("expected OpenAI tile cliff savings >60%%, got %+v", oaCliff)
	}

	// Anthropic: 1568x1568 -> capped by 1.15MP (~1072x1072) -> ~1533 tokens
	cl := EstimateAnthropic(3840, 2160)
	if cl.ScaledWidth > 1568 || cl.Tokens < 1400 || cl.Tokens > 1650 {
		t.Fatalf("unexpected Anthropic 4K scaling: %+v", cl)
	}

	// Gemini: 384x384 -> 258 tok; 800x800 -> 2x2=4 tiles = 1032 tok, optimal 768x768 = 1 tile = 258 tok (75% savings!)
	gmSmall := EstimateGemini(384, 384)
	if gmSmall.Tokens != 258 || gmSmall.Tiles != 1 {
		t.Fatalf("expected Gemini 384x384 = 258 tok, got %+v", gmSmall)
	}
	gmCliff := EstimateGemini(800, 800)
	if gmCliff.Tiles != 4 || gmCliff.OptimalTokens != 258 || gmCliff.SavedPct < 70.0 {
		t.Fatalf("expected Gemini 800x800 cliff savings 75%%, got %+v", gmCliff)
	}
}

func TestDecodeHeadersPNGWebPBMPAndScanDir(t *testing.T) {
	dir := t.TempDir()
	// 1) Write real 1024x768 PNG
	img := image.NewRGBA(image.Rect(0, 0, 1024, 768))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	pngPath := filepath.Join(dir, "clean-dashboard.png")
	if err := os.WriteFile(pngPath, pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2) Write synthetic VP8X WebP header (1060x530)
	webp := make([]byte, 30)
	copy(webp[0:4], "RIFF")
	copy(webp[8:12], "WEBP")
	copy(webp[12:16], "VP8X")
	w1, h1 := uint32(1060-1), uint32(530-1)
	webp[24], webp[25], webp[26] = byte(w1), byte(w1>>8), byte(w1>>16)
	webp[27], webp[28], webp[29] = byte(h1), byte(h1>>8), byte(h1>>16)
	if w, h, f, err := DecodeHeader(bytes.NewReader(webp)); err != nil || w != 1060 || h != 530 || f != "webp" {
		t.Fatalf("VP8X WebP failed: %dx%d %s err=%v", w, h, f, err)
	}
	_ = os.WriteFile(filepath.Join(dir, "cliff.webp"), webp, 0o644)

	// 3) Synthetic BMP header (800x600)
	bmp := make([]byte, 26)
	bmp[0], bmp[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(bmp[18:22], 800)
	binary.LittleEndian.PutUint32(bmp[22:26], 600)
	if w, h, f, err := DecodeHeader(bytes.NewReader(bmp)); err != nil || w != 800 || h != 600 || f != "bmp" {
		t.Fatalf("BMP decode failed: %dx%d %s err=%v", w, h, f, err)
	}

	// 4) Synthetic VP8L WebP header
	vp8l := make([]byte, 26)
	copy(vp8l[0:4], "RIFF")
	copy(vp8l[8:12], "WEBP")
	copy(vp8l[12:16], "VP8L")
	vp8l[20] = 0x2f
	bits := uint32(512-1) | (uint32(256-1) << 14)
	binary.LittleEndian.PutUint32(vp8l[21:25], bits)
	if w, h, f, err := DecodeHeader(bytes.NewReader(vp8l)); err != nil || w != 512 || h != 256 || f != "webp" {
		t.Fatalf("VP8L decode failed: %dx%d %s err=%v", w, h, f, err)
	}

	// Scan directory
	rep, err := ScanPath(dir, "all")
	if err != nil || rep.ImagesCount != 2 {
		t.Fatalf("ScanPath failed: rep=%+v err=%v", rep, err)
	}
	if !strings.Contains(FormatTable(rep), "VS003") || !strings.Contains(FormatMarkdown(rep), "VS003") || !strings.Contains(FormatHTML(rep), "<svg") {
		t.Errorf("missing expected output markers in renderers")
	}
	if js, err := FormatJSON(rep); err != nil || !strings.Contains(string(js), `"health_score"`) {
		t.Errorf("FormatJSON error: %v", err)
	}
}

func TestAuditAllRulesAndParseSize(t *testing.T) {
	items := []ImageAnalysis{
		AnalyzeDimensions("huge-4k.png", "png", 8200, 4000, 6*1024*1024, "all"),    // VS001, VS004
		AnalyzeDimensions("fullpage-tall.png", "png", 1000, 9000, 900*1024, "all"), // VS001, VS002, VS004
		AnalyzeDimensions("cliff-ui.png", "png", 1060, 530, 200*1024, "all"),       // VS003
		AnalyzeDimensions("raw-scan.bmp", "bmp", 1024, 768, 2500*1024, "all"),      // VS005
		AnalyzeDimensions("tiny-icon.png", "png", 64, 64, 4*1024, "all"),           // VS006
		AnalyzeDimensions("thumb.png", "png", 384, 384, 40*1024, "all"),            // VS007
	}
	rep := Audit("demo/assets", "all", items)
	got := map[string]bool{}
	for _, f := range rep.Findings {
		got[f.RuleID] = true
	}
	for _, want := range []string{"VS001", "VS002", "VS003", "VS004", "VS005", "VS006", "VS007"} {
		if !got[want] {
			t.Errorf("expected rule %s, findings=%+v", want, rep.Findings)
		}
	}

	// Clean Grade A image
	cleanRep := Audit("clean", "all", []ImageAnalysis{
		AnalyzeDimensions("clean.webp", "webp", 1024, 768, 120*1024, "all"),
	})
	if cleanRep.HealthScore != 100 || cleanRep.Grade != "A" || !strings.Contains(FormatTable(cleanRep), "PASS") {
		t.Errorf("expected clean 100/100 Grade A, got %+v", cleanRep)
	}

	if w, h, err := ParseSize("1920x1080"); err != nil || w != 1920 || h != 1080 {
		t.Fatalf("ParseSize failed: %d %d %v", w, h, err)
	}
	if _, _, err := ParseSize("bad"); err == nil {
		t.Error("expected ParseSize error")
	}
	if _, err := ScanPath("/no/such/path", "all"); err == nil {
		t.Error("expected ScanPath missing path error")
	}
}
