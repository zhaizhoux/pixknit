package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zhaizhoux/pixknit/internal/pix"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "scan", "audit":
		return runScan(args[1:], stdout, stderr)
	case "plan":
		return runPlan(args[1:], stdout, stderr)
	case "demo":
		return runDemo(args[1:], stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "pixknit %s\n", version)
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "pixknit: unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `pixknit — Zero-Dep Multimodal Vision Token & Tile-Boundary Optimizer

Usage:
  pixknit scan <file-or-dir> [--provider all|openai|anthropic|gemini] [--format table|json|md] [--html report.html] [--fail-on high|medium|low|none]
  pixknit plan --size <WxH> [--provider all|openai|anthropic|gemini] [--format table|json]
  pixknit demo [--html report.html]
  pixknit version

Commands:
  scan, audit   Header-only O(header) audit of PNG/JPEG/GIF/WebP/BMP files against VS001-VS007
  plan          Compute OpenAI/Anthropic/Gemini vision token math & optimal tile-aligned resize for WxH
  demo          Run an offline demo contrasting tile-cliff / 4K waste vs optimal resize targets
  version       Print version
`)
}

func splitFlagsAndPositionals(args []string) ([]string, []string) {
	var pos, flags []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, a)
		}
	}
	return pos, flags
}

func runScan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	provider := fs.String("provider", "all", "Provider filter: all, openai, anthropic, gemini")
	format := fs.String("format", "table", "Output format: table, json, md")
	htmlOut := fs.String("html", "", "Optional path to write zero-CDN SVG HTML dashboard")
	failOn := fs.String("fail-on", "none", "Exit 1 on threshold: high, medium, low, none")

	pos, flagArgs := splitFlagsAndPositionals(args)
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(pos) == 0 {
		fmt.Fprintln(stderr, "pixknit scan: target image file or directory is required")
		return 2
	}
	rep, err := pix.ScanPath(pos[0], *provider)
	if err != nil {
		fmt.Fprintf(stderr, "pixknit scan: %v\n", err)
		return 1
	}
	if *htmlOut != "" {
		if err := os.WriteFile(*htmlOut, []byte(pix.FormatHTML(rep)), 0o644); err != nil {
			fmt.Fprintf(stderr, "pixknit scan: write html: %v\n", err)
			return 1
		}
	}
	switch strings.ToLower(strings.TrimSpace(*format)) {
	case "table", "text":
		fmt.Fprint(stdout, pix.FormatTable(rep))
	case "md", "markdown":
		fmt.Fprint(stdout, pix.FormatMarkdown(rep))
	case "json":
		b, err := pix.FormatJSON(rep)
		if err != nil {
			fmt.Fprintf(stderr, "pixknit scan: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", b)
	default:
		fmt.Fprintf(stderr, "pixknit scan: unsupported format %q (use table, json, or md)\n", *format)
		return 2
	}
	if shouldFail(rep, *failOn) {
		return 1
	}
	return 0
}

func shouldFail(rep *pix.AuditReport, failOn string) bool {
	switch strings.ToLower(strings.TrimSpace(failOn)) {
	case "high":
		return rep.HighCount > 0
	case "medium":
		return rep.HighCount > 0 || rep.MediumCount > 0
	case "low":
		return rep.HighCount > 0 || rep.MediumCount > 0 || rep.LowCount > 0
	default:
		return false
	}
}

func runPlan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sizeStr := fs.String("size", "", "Input image size WxH (e.g. 1060x530 or 3840x2160)")
	provider := fs.String("provider", "all", "Provider filter: all, openai, anthropic, gemini")
	format := fs.String("format", "table", "Output format: table or json")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	w, h, err := pix.ParseSize(*sizeStr)
	if err != nil {
		fmt.Fprintf(stderr, "pixknit plan: %v\n", err)
		return 2
	}
	analysis := pix.AnalyzeDimensions(fmt.Sprintf("%dx%d", w, h), "synthetic", w, h, 0, *provider)
	if strings.ToLower(strings.TrimSpace(*format)) == "json" {
		b, err := pix.FormatJSON(analysis)
		if err != nil {
			fmt.Fprintf(stderr, "pixknit plan: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return 0
	}
	fmt.Fprintf(stdout, "pixknit plan — Optimal Multimodal Resize Matrix for %dx%d (%.2f MP, %.2f:1)\n", w, h, analysis.Megapixels, analysis.AspectRatio)
	fmt.Fprintf(stdout, "========================================================================\n")
	fmt.Fprintf(stdout, "%-10s  %-11s  %-6s  %-8s  %-11s  %-8s  %s\n", "PROVIDER", "SCALED", "TILES", "TOKENS", "OPT_RESIZE", "OPT_TOK", "SAVINGS / 10K COST")
	for _, e := range analysis.Estimates {
		fmt.Fprintf(stdout, "%-10s  %-11s  %-6d  %-8d  %-11s  %-8d  -%.1f%% ($%.2f/10k)\n",
			e.Provider, fmt.Sprintf("%dx%d", e.ScaledWidth, e.ScaledHeight), e.Tiles, e.Tokens,
			fmt.Sprintf("%dx%d", e.OptimalWidth, e.OptimalHeight), e.OptimalTokens, e.SavedPct, e.CostPer10kUSD)
	}
	return 0
}

func runDemo(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	htmlOut := fs.String("html", "", "Optional path to write zero-CDN SVG HTML dashboard")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	items := []pix.ImageAnalysis{
		pix.AnalyzeDimensions("dashboard-cliff.png", "png", 1060, 530, 420*1024, "all"),
		pix.AnalyzeDimensions("4k-screen-capture.png", "png", 3840, 2160, 6200*1024, "all"),
		pix.AnalyzeDimensions("fullpage-scroll.png", "png", 1280, 11520, 3100*1024, "all"),
		pix.AnalyzeDimensions("gemini-cliff.webp", "webp", 800, 800, 180*1024, "all"),
		pix.AnalyzeDimensions("clean-viewport.webp", "webp", 1024, 768, 115*1024, "all"),
	}
	rep := pix.Audit("demo/vision-batch", "all", items)
	if *htmlOut != "" {
		if err := os.WriteFile(*htmlOut, []byte(pix.FormatHTML(rep)), 0o644); err != nil {
			fmt.Fprintf(stderr, "pixknit demo: write html: %v\n", err)
			return 1
		}
	}
	fmt.Fprint(stdout, pix.FormatTable(rep))
	return 0
}
