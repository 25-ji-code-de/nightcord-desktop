# 字体度量与换行差距

当前基准为干净的网页版 `main@21b13ec14292c7ada34e30b6c53932bc8dbbd69d`。下文字体样本采自第 34 轮 acaddf5；本轮增量未改变相应字体规则，历史数值仍只代表当时环境。第 34 轮修正了帮助表格列宽、留白和代码样式，但字体本身仍有以下差距；不把这些结果描述为完整 1:1。

## 当前 Linux 样本

测量于 2026-12-01，MyGo 0.10.0、Go 1.27.4、当前环境的 Pango；`/usr/bin/chromium --version` 报告 Google Chrome 144.0.7559.132。网页加载固定 main 的实际 `index.html` 和 CSS，关闭生产启动脚本、Service Worker，拦截外部请求。在 240px 宽的 `.tool-message-meta` 中放置 `strong`，使用原样 14px／600 字重／1.4 行高；原生通过应用的字体候选链和 `ui.ShapeText` 测量相同文字、字重、行高与宽度。这是隔离的文字排版样本，另有完整工具页截图支持行高差异，不等同整页差分。

| 文字 | 网页宽／高（px） | 原生宽／高（DIP） | 观察 |
| --- | ---: | ---: | --- |
| `K` | 10.125／19.594 | 10／19.6 | 拉丁宽度有小数取整差异 |
| `雪` | 14／19.594 | 14／22 | 同宽，字形自然高度抬高原生行框 |
| `えななん · 一起完成今晚的新作品` | 208.453／19.594 | 209／22 | 日中混排宽度与高度不同 |
| `作者 Alex é` | 73.141／19.594 | 73／22 | 组合音标与 CJK 混排 |
| `مرحباً بالعالم` | 73.297／19.594 | 88／19.6 | 阿拉伯文后备／整形结果宽度不同 |
| `नमस्ते दुनिया` | 63.891／19.594 | 71／19.6 | 印地文后备／整形结果宽度不同 |
| `🍎 家族 👨‍👩‍👧‍👦` | 88.281／19.594 | 149／22 | emoji 支持与组合呈现依赖系统字体，当前结果不同 |
| `https://example.invalid/a-very-long-path/reading-position-and-help` | 240／39.188 | 221／58.8 | 网页两行、原生三行；不是联网资源 |

原始数据在 `.qa/round34/font-{web,native}.json`，对应采样代码为同目录的 `font-metrics.mjs`／`font-metrics.go`，均未进入发布源码。浏览器通过 CDP 记录实际字体：拉丁主要为 Liberation Sans，CJK 为 Noto Sans CJK SC，阿拉伯文为 DejaVu Sans，印地文为 Noto Sans Devanagari。emoji 混排的 CDP 列表不能证明所有组合字形均可用，未将缺字或替代字形当作正确视觉结果。

应用候选链是 `"Segoe UI", "Noto Sans JP", Arial, sans-serif`；main CSS 为 `"Segoe UI", "Noto Sans JP", sans-serif`。Arial 在此环境映射到 Liberation Sans，用来匹配 Chromium 的拉丁后备，不分发或额外安装系统字体。上述宽高不能外推到 Windows DirectWrite、其它 Linux 字体安装或显示缩放。

## 原因与处理边界

MyGo 的 `internal/text/layout.go` 先按 `Font.LineHeight × Size` 计算目标行高，再在 `line()` 中使用 `max(目标行高, 所有字形的 Ascent + Descent)`。因此设置 `.LineHeight(1.4)` 并不能让当前 22px 的 CJK 自然字形行框降到 19.6px。帮助表格的 14px × 1.8 行高已经高于这个最小值，剩余约 0.5px／行主要表现为布局取整；工具作者行则会累计出数像素的偏差。

固定容器高度、负边距或缩小字号可能掩盖某一组截图的差别，但会影响多行长姓名、emoji、其它文字、文本选择和不同平台的字形范围。本轮没有采用这些绕过方式，也没有改写用户的 URL 或正文。文字宽度、字形后备和断行规则应分别处理，不能把所有差异都归结为行高。

后续应先在文本引擎层确认可控制的 CSS 行框与断行策略，再验证选择范围／光标／复制、行内代码背景和链接、混合文字、100%／150%／200% 显示比例；Windows 实际字体、输入法候选窗与触控另外验收。当前公共消息正文的 1.6 倍行高、帮助正文的 1.95 倍行高及既有字段约束保持原状，不凭单个 Linux 样本做全局字体替换。

## 可复核证据

- `scripts/capture-tools.mjs` 保存真实 main 工具行、作者、时间、正文的矩形、字体及行高；原生 `TestToolVisualLayoutAndKeyboard` 在设置绝对路径的 `NIGHTCORD_CAPTURE_DIR` 时保存对应矩形。
- `scripts/capture-help-main.mjs` 保存实际帮助表格、段落、行内代码与列表的尺寸和字体；`TestLatestHelpTopicsSearchLinksAndReset`／`TestHelpInlineTypographyAndSelection` 验证原生几何和选择复制。
- 第 34 轮最终 embed／lite 各 47 张软件截图逐文件 SHA256 一致，只证明两版在这些夹具中的画面相同。浏览器与原生、不同操作系统之间仍有本页列明的差异。
- 所有测量只使用离线页面和虚构文字，没有生产账号、真实通知或媒体设备操作。完整构建／测试结果见 [PROGRESS](../PROGRESS.md)，当前剩余差距见[核对报告](latest-web-audit.md)。
