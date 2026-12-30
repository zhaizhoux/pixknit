package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIBasicsAndPlan(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"version"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "pixknit 0.1.0") {
		t.Fatalf("version failed: code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"help"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "pixknit scan") {
		t.Fatalf("help failed: code=%d", code)
	}
	out.Reset()
	if code := run([]string{"plan", "--size", "1060x530"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "1024x512") {
		t.Fatalf("plan failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	if code := run([]string{"plan", "--size", "800x800", "--provider", "gemini", "--format", "json"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), `"optimal_width": 768`) {
		t.Fatalf("plan json failed: code=%d out=%q", code, out.String())
	}
	if code := run([]string{}, &out, &errBuf); code != 2 {
		t.Errorf("expected exit 2 on empty args, got %d", code)
	}
	if code := run([]string{"nope"}, &out, &errBuf); code != 2 {
		t.Errorf("expected exit 2 on unknown cmd, got %d", code)
	}
	if code := run([]string{"plan", "--size", "bad"}, &out, &errBuf); code != 2 {
		t.Errorf("expected exit 2 on bad size, got %d", code)
	}
}

func TestCLIScanDemoAndHTML(t *testing.T) {
	dir := t.TempDir()
	// Create a 1060x530 PNG triggering VS003 (MEDIUM)
	im := image.NewRGBA(image.Rect(0, 0, 1060, 530))
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	pngFile := filepath.Join(dir, "cliff.png")
	if err := os.WriteFile(pngFile, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(dir, "report.html")

	var out, errBuf bytes.Buffer
	if code := run([]string{"scan", pngFile, "--format", "table", "--html", htmlPath, "--fail-on", "medium"}, &out, &errBuf); code != 1 || !strings.Contains(out.String(), "VS003") {
		t.Fatalf("scan --fail-on medium expected exit 1 & VS003, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if b, err := os.ReadFile(htmlPath); err != nil || !strings.Contains(string(b), "<svg") {
		t.Fatalf("expected valid SVG html output, err=%v", err)
	}

	for _, fmtName := range []string{"json", "md"} {
		out.Reset()
		if code := run([]string{"audit", dir, "--format", fmtName, "--fail-on", "none"}, &out, &errBuf); code != 0 {
			t.Errorf("audit format=%s failed: code=%d err=%q", fmtName, code, errBuf.String())
		}
	}

	out.Reset()
	demoHTML := filepath.Join(dir, "demo.html")
	if code := run([]string{"demo", "--html", demoHTML}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "VS001") {
		t.Fatalf("demo failed: code=%d out=%q", code, out.String())
	}

	if code := run([]string{"scan"}, &out, &errBuf); code != 2 {
		t.Errorf("expected exit 2 on missing scan target")
	}
	if code := run([]string{"scan", pngFile, "--format", "xml"}, &out, &errBuf); code != 2 {
		t.Errorf("expected exit 2 on bad format")
	}
	if code := run([]string{"scan", filepath.Join(dir, "missing.png")}, &out, &errBuf); code != 1 {
		t.Errorf("expected exit 1 on missing file")
	}
}
