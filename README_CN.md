# pixknit

**零依赖多模态视觉 Token 精算、切片悬崖（Tile Cliff）检测与最佳缩放规划器 — 仅读取图片头字节（`O(header)` 内存），一次覆盖 OpenAI / Anthropic Claude / Google Gemini 三大视觉 API。**

> English documentation: [README.md](README.md)

## 解决什么痛点？

把原始截图、PDF 页面图或 4K 屏幕直接喂给多模态大模型，往往在不知情的情况下多烧 **33%–75%** 视觉 Token，甚至毁掉 OCR 清晰度：

- **OpenAI 512px 切片悬崖**：一张 `1060x530` 的截图仅超出 `1024x512` 36 像素，却从 **2 块（425 tok）暴涨到 6 块（1,105 tok）**，白白多付 **+160%** 费用！
- **Gemini 768px 切片悬崖**：一张 `800x800` 的图片略超 `768x768`，从 **1 块（258 tok）跳到 4 块（1,032 tok）**，费用翻 4 倍！
- **Anthropic 1568px / 1.15MP / 5MB / 8000px 上限**：长页面整页截图（如 `1280x11520`）会直接触发 400 报错或被服务端静默压扁成 `174x1568` 导致文字完全模糊。

## 快速上手

```bash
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
