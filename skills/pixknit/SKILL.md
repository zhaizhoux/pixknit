---
name: pixknit
description: Audit screenshots, PDF renders, and dataset images for OpenAI 512px & Gemini 768px vision token tile-boundary cliffs, Anthropic 1568px/1.15MP/5MB caps, and OCR-breaking aspect ratios (VS001–VS007).
---

# pixknit — Multimodal Vision Token & Tile-Boundary Optimizer

Use this skill whenever building multimodal agents, computer-use pipelines, screenshot QA tools, or document OCR workflows on OpenAI, Claude, or Gemini Vision APIs.

## Workflow

1. Install the zero-dependency Go binary if missing:
   ```bash
   brew install zhaizhoux/tap/pixknit
   ```
2. Plan optimal tile-aligned dimensions for any resolution:
   ```bash
   pixknit plan --size 1060x530
   ```
3. Audit a folder of screenshots/images in `O(header)` memory:
   ```bash
   pixknit scan ./screenshots --provider all --fail-on high --html vision-report.html
   ```
4. Or drag & drop any screenshot into the 100% client-side tile-grid visualizer at https://zhaizhoux.github.io/pixknit/.
