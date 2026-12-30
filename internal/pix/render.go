package pix

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

// FormatTable renders a crisp terminal vision-token & tile-boundary report.
func FormatTable(r *AuditReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "pixknit — Zero-Dep Multimodal Vision Token & Tile-Boundary Optimizer\n")
	fmt.Fprintf(&b, "======================================================================\n")
	fmt.Fprintf(&b, "Target       : %s (%d image(s), %.2f MB total)\n", r.Target, r.ImagesCount, float64(r.TotalBytes)/(1024*1024))
	fmt.Fprintf(&b, "Health Score : %d/100 (Grade %s) | HIGH=%d MEDIUM=%d LOW=%d\n",
		r.HealthScore, r.Grade, r.HighCount, r.MediumCount, r.LowCount)
	if r.TotalOpenAITokens > 0 {
		saved := r.TotalOpenAITokens - r.OptimalOpenAITokens
		pct := 0.0
		if r.TotalOpenAITokens > 0 {
			pct = float64(saved) * 100.0 / float64(r.TotalOpenAITokens)
		}
		fmt.Fprintf(&b, "OpenAI Tok   : %d tok (optimal: %d tok, save %d / %.1f%%)\n",
			r.TotalOpenAITokens, r.OptimalOpenAITokens, saved, pct)
	}
	if r.TotalClaudeTokens > 0 {
		fmt.Fprintf(&b, "Claude Tok   : %d tok\n", r.TotalClaudeTokens)
	}
	if r.TotalGeminiTokens > 0 {
		saved := r.TotalGeminiTokens - r.OptimalGeminiTokens
		fmt.Fprintf(&b, "Gemini Tok   : %d tok (optimal: %d tok, save %d)\n",
			r.TotalGeminiTokens, r.OptimalGeminiTokens, saved)
	}

	b.WriteString("\nImage Breakdown\n----------------------------------------------------------------------\n")
	fmt.Fprintf(&b, "%-26s %-11s %7s  %10s %10s %10s\n", "FILE", "DIM", "SIZE", "OPENAI", "CLAUDE", "GEMINI")
	for _, img := range r.Images {
		oaTok, clTok, gmTok := "-", "-", "-"
		for _, e := range img.Estimates {
			switch e.Provider {
			case "openai":
				oaTok = fmt.Sprintf("%dt(%d)", e.Tokens, e.Tiles)
			case "anthropic":
				clTok = fmt.Sprintf("%dt", e.Tokens)
			case "gemini":
				gmTok = fmt.Sprintf("%dt(%d)", e.Tokens, e.Tiles)
			}
		}
		fmt.Fprintf(&b, "%-26s %-11s %6.1fK  %10s %10s %10s\n",
			trunc(img.File, 26), fmt.Sprintf("%dx%d", img.Width, img.Height), float64(img.Bytes)/1024.0, oaTok, clTok, gmTok)
	}

	if len(r.Findings) == 0 {
		b.WriteString("\nPASS — all images sit cleanly inside provider limits and tile boundaries.\n")
		return b.String()
	}

	b.WriteString("\nFindings\n----------------------------------------------------------------------\n")
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "  [%-6s] %-5s %-27s %s\n", f.Severity, f.RuleID, f.Kind, f.File)
		fmt.Fprintf(&b, "          %s\n", f.Detail)
		fmt.Fprintf(&b, "          Fix: %s\n", f.Suggestion)
	}
	return b.String()
}

// FormatMarkdown renders a PR-ready Markdown report.
func FormatMarkdown(r *AuditReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## pixknit Vision Token Audit — `%s`\n\n", r.Target)
	fmt.Fprintf(&b, "**Health Score:** `%d/100 (Grade %s)` | **Images:** `%d` | **OpenAI:** `%d -> %d tok` | **Claude:** `%d tok` | **Gemini:** `%d tok`\n\n",
		r.HealthScore, r.Grade, r.ImagesCount, r.TotalOpenAITokens, r.OptimalOpenAITokens, r.TotalClaudeTokens, r.TotalGeminiTokens)
	if len(r.Findings) == 0 {
		b.WriteString("> **PASS** — All images are optimally sized for multimodal vision APIs.\n")
		return b.String()
	}
	b.WriteString("| Rule | Severity | Image | Detail |\n|---|---|---|---|\n")
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "| `%s` | **%s** | `%s` | %s |\n", f.RuleID, f.Severity, f.File, f.Detail)
	}
	return b.String()
}

// FormatHTML renders a zero-CDN self-contained SVG bar-chart dashboard.
func FormatHTML(r *AuditReport) string {
	var rows strings.Builder
	maxTok := 1
	for _, img := range r.Images {
		for _, e := range img.Estimates {
			if e.Tokens > maxTok {
				maxTok = e.Tokens
			}
		}
	}

	svgH := 30 + len(r.Images)*54
	var bars strings.Builder
	for i, img := range r.Images {
		y := 18 + i*54
		bars.WriteString(fmt.Sprintf(`<text x="8" y="%d" font-size="12" fill="#e2e8f0" font-family="monospace">%s (%dx%d)</text>`,
			y+12, html.EscapeString(trunc(img.File, 24)), img.Width, img.Height))
		colors := map[string]string{"openai": "#38bdf8", "anthropic": "#f59e0b", "gemini": "#34d399"}
		off := 0
		for _, e := range img.Estimates {
			w := int(float64(e.Tokens) / float64(maxTok) * 340.0)
			if w < 4 {
				w = 4
			}
			by := y + 18 + off*11
			bars.WriteString(fmt.Sprintf(`<rect x="240" y="%d" width="%d" height="9" rx="2" fill="%s"/>`, by, w, colors[e.Provider]))
			bars.WriteString(fmt.Sprintf(`<text x="%d" y="%d" font-size="10" fill="#cbd5e1" font-family="monospace">%s: %d</text>`,
				246+w, by+8, e.Provider[:2], e.Tokens))
			off++
		}
		rows.WriteString(fmt.Sprintf("<tr><td><code>%s</code></td><td>%dx%d</td><td>%.1f KB</td></tr>",
			html.EscapeString(img.File), img.Width, img.Height, float64(img.Bytes)/1024.0))
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>pixknit Vision Audit</title>
<style>body{background:#0f172a;color:#f8fafc;font-family:system-ui,sans-serif;max-width:900px;margin:2rem auto;padding:0 1rem}
.card{background:#1e293b;border-radius:10px;padding:1rem 1.25rem;margin-bottom:1rem}
table{width:100%%;border-collapse:collapse}th,td{text-align:left;padding:6px 8px;border-bottom:1px solid #334155}</style></head>
<body><h1>pixknit Vision Token Dashboard</h1>
<div class="card"><strong>Target:</strong> <code>%s</code> &middot; <strong>Score:</strong> %d/100 (Grade %s) &middot; <strong>Findings:</strong> HIGH=%d MEDIUM=%d LOW=%d</div>
<div class="card"><svg viewBox="0 0 680 %d" width="100%%">%s</svg></div>
<div class="card"><table><thead><tr><th>File</th><th>Dimensions</th><th>Size</th></tr></thead><tbody>%s</tbody></table></div>
</body></html>`,
		html.EscapeString(r.Target), r.HealthScore, r.Grade, r.HighCount, r.MediumCount, r.LowCount,
		svgH, bars.String(), rows.String())
}

// FormatJSON marshals any value to indented JSON.
func FormatJSON(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}

func trunc(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
