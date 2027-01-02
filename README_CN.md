# pixknit

[![CI](https://github.com/zhaizhoux/pixknit/actions/workflows/ci.yml/badge.svg)](https://github.com/zhaizhoux/pixknit/actions/workflows/ci.yml)
[![在线切片悬崖计算器](https://img.shields.io/badge/Live_Calculator-拖拽图片在线算Token-fbbf24?style=flat&logo=googlechrome&logoColor=black)](https://zhaizhoux.github.io/pixknit/)
[![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)

> **零依赖多模态视觉 Token 精算、切片悬崖（Tile Cliff）检测与最佳缩放规划器 — 仅读取图片头字节（`O(header)` 内存），一次覆盖 OpenAI / Anthropic Claude / Google Gemini 三大视觉 API。**

**[打开浏览器拖拽图片计算视觉 Token &amp; 切片网格（100% 纯前端） &rarr;](https://zhaizhoux.github.io/pixknit/)** &nbsp;|&nbsp; [English Documentation (README.md)](README.md)

<p align="center">
  <img src="./assets/demo.svg" alt="pixknit OpenAI 512px 与 Gemini 768px 切片悬崖对比图" width="100%"/>
</p>

## 解决什么痛点？

把原始截图、PDF 页面图或 4K 屏幕直接喂给多模态大模型，往往在不知情的情况下多烧 **33%–75%** 视觉 Token，甚至毁掉 OCR 清晰度：

- **OpenAI 512px 切片悬崖**：一张 `1060x530` 的截图仅超出 `1024x512` 36 像素，却从 **2 块（425 tok）暴涨到 6 块（1,105 tok）**，白白多付 **+160%** 费用！
- **Gemini 768px 切片悬崖**：一张 `800x800` 的图片略超 `768x768`，从 **1 块（258 tok）跳到 4 块（1,032 tok）**，费用翻 4 倍！
- **Anthropic 1568px / 1.15MP / 5MB / 8000px 上限**：长页面整页截图（如 `1280x11520`）会直接触发 400 报错或被服务端静默压扁成 `174x1568` 导致文字完全模糊。

## 快速上手

```bash
# Homebrew（macOS / Linux，免装 Go 环境）
brew install zhaizhoux/tap/pixknit

# 或通过 Go 安装
go install github.com/zhaizhoux/pixknit/cmd/pixknit@latest

# 运行内置离线演示并生成零 CDN SVG HTML 仪表盘
pixknit demo --html vision-report.html

# 为任意分辨率计算三大厂商 Token 账单与最优缩放尺寸
pixknit plan --size 1060x530

# 扫描本地图片目录并接入 CI 门禁
pixknit scan ./screenshots --provider all --fail-on high --format md
```

## 开源协议

[MIT](LICENSE)
