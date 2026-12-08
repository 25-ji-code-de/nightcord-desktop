# 参考与资源来源

- UI 框架：[egoist/mygo v0.10.0](https://github.com/egoist/mygo/tree/v0.10.0)，MIT。API 已通过当前版本的 `go doc` 与 `examples/counter-native`、`examples/markdown-chat`、`examples/chat-glow`、`examples/text-input` 核实。
- `assets/icons/*.svg` 提取自 [Nightcord index.html](https://github.com/25-ji-code-de/nightcord/blob/main/index.html) 的内联 SVG。保留其 AGPL-3.0-only 声明；Copyright (C) 2025 The 25-ji-code-de Team。
- 灰紫色板来自 [Nightcord css/palettes.css](https://github.com/25-ji-code-de/nightcord/blob/main/css/palettes.css)，导航尺寸来自 [css/navigation.css](https://github.com/25-ji-code-de/nightcord/blob/main/css/navigation.css)，示例成员与对话来自 `index.html` 的预览数据。这些 Nightcord 源文件声明 AGPL-3.0-only。
- 网页源码通过独立的 Nightcord 检出进行对照，不随桌面端源码包复制。其中参考的 `vendor/sekai-design/*.css` 声明 Apache-2.0，完整许可见 `licenses/Apache-2.0.txt`。

这些 HTML/CSS 文件仅供实现时对照，不会被应用加载。

## 当前 Windows 实现

- 任务台逻辑与样式从 `sidebar-features.js`、`css/task-station.css` 转写；新 SVG 材质按 CSS 参数绘制。网页来源继续受原项目 AGPL-3.0-only 约束。`scripts/sync-reference.py` 可在本地 `.qa/reference/nightcord` 保存对照文件及 SHA256。
- `task-*-tool.svg` 从 `icons/task-tools.svg` 的 Lucide symbol 提取，许可证见 `licenses/task-tools.txt`，打包时保留。
- `format-*.svg` 从 `icons/composer-tools.svg` 提取原版 Lucide 图标，许可证见 `licenses/lucide.txt`。代码、卡片和票据按原版字体候选顺序选择本机等宽字体，发行包不复制系统字体。
- Pion WebRTC v4.1.6 及其依赖用于 Go 媒体传输，MIT 等许可证随发行包保存。实际版本以根目录 `go.mod` / 发行包 manifest 为准。
- `github.com/ebitengine/purego` 用于调用 Windows 上的 Opus 导出函数。WinMM 为操作系统提供的 API。
- Opus 1.5.2：<https://github.com/xiph/opus/tree/v1.5.2>，提交 `ddbe48383984d56acd9e1ab6a090c54ca6b735a6`；BSD 风格许可证及额外声明见上游 `COPYING`。发行包包含完整对应源码 ZIP、许可和构建参数。
- Opus 使用 MinGW GCC 编译，开启 stack protector、fortify 和 hardening，静态链接编译器运行库，仅依赖系统 Windows/UCRT DLL。GCC 运行库适用 GPLv3 及 GCC Runtime Library Exception，完整条款位于 `licenses/GCC-COPYING3.txt` / `licenses/GCC-COPYING.RUNTIME.txt`。源代码：<https://gcc.gnu.org/releases.html>；实际编译器版本写入发行清单。
- 发行包的 `licenses` 目录收集 Go 模块顶层 LICENSE / COPYING / NOTICE。
- `assets/catalog/emoji.json` 只含名称、分类和 Unicode 映射，由 `scripts/sync-emoji-catalog.mjs` 从 Nightcord 的 `emoji-data.js` / `emoji-unicode-data.js` 生成，AGPL-3.0-only；Unicode 数据条款：<https://www.unicode.org/license.txt>。表情图片来源于 `emojis.nightcord.de5.net`，贴纸图片来源于 `sticker.nightcord.de5.net`；第 31 轮将目录引用的 PNG 内置，未知资源仍按消息地址加载。未内嵌 Twemoji SVG。
- SEKAI Pass 认证图标取自 `user-profile.js`，提及符号取自 `ui-autocomplete.js`，保留网页原始路径和尺寸规则。
- `assets/icons/message-reply.svg` 取自网页版 `js/ui/replies.js`，保留 AGPL-3.0-only 与原版权声明。消息行、回复按钮和定位高亮对照 `css/app-shell/messages.css`、`responsive.css` 与 `autocomplete.css`。
- `section-chevron.svg`、`activity.svg` 提取自网页版 `index.html`，`presence-mobile.svg` 提取自 `js/ui/roster.js`；AGPL-3.0-only，保留原版权声明。成员栏、会话动态及导航行为对照 `css/navigation.css`、`js/ui/activity.js`、`js/ui/chat-alerts.js` 和 `js/ui/navigation.js`。
- `assets/application/nightcord.png` 原样取自 Nightcord 的 `icons/icon-512.png`，AGPL-3.0-only；ICO 由原图缩放生成，资源编译后嵌入 Windows EXE。来源哈希与重建步骤见该目录 README。

资源路径相对于 `internal/desktop/`。`scripts/release.ps1` / `scripts/package.py` 同时打包应用源代码、脚本、所需资源及 Opus 源码。WebView2 Runtime 由系统提供，不随应用分发。

- 本地提示音来自网页版 `c3fc4a3`：五种原创消息／成员动态旋律及原有进房／语音进出音效，转换为 48 kHz 双声道 PCM。来源、哈希与重建方法见 [提示音资源](internal/desktop/assets/sounds/README.md)。新增四个设置分类图标来自历史原生版 `9a9b82f`，沿用 Nightcord / Lucide 来源许可。

- 附件音频复用 MyGo `audio` 流式播放与 WASAPI 后端；MP3 解码间接依赖 `github.com/hajimehoshi/go-mp3 v0.3.4`，Apache-2.0，发行包按 Go 模块许可收集规则包含其 LICENSE。测试 MP3 为本地 ffmpeg 生成的 440 Hz 正弦波，不含第三方录音。
- `voice-*.svg` 来自网页版 `c3fc4a3` 的 `index.html` 内联语音图标；语音工具栏与面板对照 `voice-ui.js`、`css/voice.css`，日期显示对照 `js/ui/message-view.js` 与 `js/sidebar/messages.js`，沿用 Nightcord 的 AGPL-3.0-only 声明。设备外壳色值另参考 Apache-2.0 的 `vendor/sekai-design/contract.css`。
- 语音活动的 0.02 阈值对照 `voice-manager.js` 的 `sampleActivity`；原生端使用实际 PCM 均方根检测。语音头像哈希与大写规则对照 `voice-ui.js` 的 `memberAvatar`，颜色与 12px 标签、1.5 倍行高来自 `vendor/sekai-design/contract.css` 与 `primitives.css`，许可同上。Unicode 大写复用项目已有 `golang.org/x/text`，未新增依赖。

- 离线头像的 50% 灰度与 45% 透明度对照网页版 `c3fc4a3` 的 `css/app-shell/layout.css`，颜色矩阵通过已有 MyGo `ui/shader` 实现；未新增依赖或位图资源。工具页排版、焦点框与帮助条目对照 `css/sidebar-tools.css`、`css/notifications.css`、`js/sidebar/messages.js`、`helpers.js` 和 `help.js`；帮助文字按桌面端现有功能改写，沿用 Nightcord 的 AGPL-3.0-only 声明。

- 搜索／收件箱的 50 条分页与加载后焦点对照网页版 `c3fc4a3` 的 `js/sidebar/messages.js`、`helpers.js`；预览格式清理对照 `js/ui/replies.js`，未读 99+ 角标对照导航与 `js/ui/direct-messages.js`，AGPL-3.0-only。桌面端保留可读附件／代码摘要，并在分页边界采用相邻行恢复焦点。

- 格式弹层的宽度、焦点返回、自然行高、内侧边框与选项箭头对照网页版 `c3fc4a3` 的 `composer-format.js`、`css/composer-format.css` 和 `index.html`，AGPL-3.0-only。颜色选择器保留原生控件实现，增加分层 Escape；工具页重新打开时回到顶部参照 `sidebar-features.js`，筛选／房间变化同步重置原生滚动状态。

- 格式编辑器的选区焦点、校验字段定位、TrueColor 文案与说明样式、强调色禁用和粗指针目标对照 `c3fc4a3` 的 `composer-format.js`、`css/composer-format.css` 与 `index.html`；梅兰面板／字段色值来自 `css/palettes.css`，AGPL-3.0-only。校验字段元数据及自动展开错误字段为原生交互实现，未增加依赖。

- 公共消息输入栏的 140px 高度上限、整体焦点边框、150ms 悬停／按压反馈与响应式按钮对照 `c3fc4a3` 的 `js/ui/composer.js`、`css/app-shell/messages.css` 和 `css/app-shell/responsive.css`，AGPL-3.0-only。滚动、光标、选区和输入法继续使用 MyGo 原生编辑器；截图夹具通过真实输入事件触发网页自动增高，未新增依赖。

- 格式单行字段的稳定高度和表单间距继续对照 `c3fc4a3` 的 `css/composer-format.css` 及 Chromium 实际布局，AGPL-3.0-only。字段高度根据当前字体度量及网页的 16px 纵向留白、2px 边框计算，垂直居中／水平滚动由 MyGo 编辑器处理，未更改依赖或字体资源。

- 语C四个默认头像原样来自线上 `main@336554a` 的 `icons/roleplay/`，图标路径来自 `js/ui/roleplay.js`；沿用 Nightcord 的 AGPL-3.0-only。原图哈希见 [角色资源](internal/desktop/assets/roleplay/README.md)。

- `file-*.svg` 和 `audio-*.svg` 来自线上 `main@336554a` 的 `js/renderer/cards.js`、`audio-controls.js`；文件卡片、普通音频和音乐控制台对照相应 renderer 及 `css/renderer/{cards,audio,music,responsive}.css`，沿用 Nightcord 的 AGPL-3.0-only。音频控制继续使用原生播放后端；未引入录音素材或新增依赖。
- 房间登录状态页的锁图标路径来自同一基准 `js/ui/rooms.js`，页面及邀请返回逻辑对照 `rooms.js`、`js/app/room-destination.js` 和 `css/rooms.css`，AGPL-3.0-only；原生目的地仅在进程内保存。

- 发送侧中西文间距规则以 main@336554a 内置 `pangu.js` 7.2.0 为依据，原作者 Vinta，MIT；Go 移植保留其规则顺序、路径／引号／运算符处理。授权全文见 [pangu.txt](licenses/pangu.txt)。`MessageCommands.format` 的 SEKAI／Markdown 保护顺序来自 Nightcord main，AGPL-3.0-only。未引入 JavaScript 运行时或新 Go 依赖；Node 仅用于离线生成原版对照用例。

- 第 30 轮消息折叠、历史分页与重连对照 Nightcord `main@b8d90c7` 的实际模块，AGPL-3.0-only；Unicode emoji 范围由 Node 的 Unicode 属性生成，字素分段复用已有 go-text/typesetting。`settings-local-media.svg` 复用本项目已有贴纸图标，没有新增图像素材或 Go 依赖。托盘状态图标基于原应用图标通过 Go 绘图生成，本地媒体只导入用户明确选择或选用的资源。

- 第 31 轮 `assets/official/media.zip` 保存上述公开 CDN 的原始 PNG，按 SHA256 去重，不改写图片；每项原始 URL、哈希、体积和抓取时间见同目录 `manifest.json`，贴纸原始目录见 `stickers.json`。这些图像并非本项目原创，不能因随 AGPL 程序分发而视为重新授权；游戏图像权利按网页版说明归 SEGA、Colorful Palette、Crypton Future Media 等原权利方，其他平台表情归相应权利方。来源目录未逐图提供许可证信息，此处仅记录来源，不声称取得额外图像授权。抓取与校验方法见测试说明。

- 第 33 轮帮助正文、主题结构和样式规则来自 Nightcord main@acaddf5 的 `js/sidebar/help-content.js`、`help.js`、`css/help.css`，AGPL-3.0-only；Go 原生控件呈现静态内容，无浏览器／JS 运行时。官方媒体原始抓取来源保留 b8d90c7，新增字段只说明已核对兼容 acaddf5，不改变素材权利归属。

- 第 35 轮图片预览 URL、原图加载状态和布局对照 Nightcord main@7883ba7 的 `js/services/media-urls.js`、`js/ui/image-viewer-media.js`、`js/renderer/images.js` 与 `css/image-viewer.css`，AGPL-3.0-only；oracle 在生成期执行真实 main，应用运行时为 Go／MyGo 原生实现，未新增浏览器或图片资源依赖。

- 第 36 轮好友协议、页面与可分享资料卡参考 Nightcord main@21b13ec14292c7ada34e30b6c53932bc8dbbd69d 的 `js/services/friends.js`、`js/ui/friends.js`、`js/ui/profile-card.js`、`css/friends.css`、`backend/src/social.ts`（AGPL-3.0-only）。好友导航 SVG 来自该 main 的 index.html。原生 Go／MyGo 实现，无 HTML／JS 运行时；原官方资源来源与许可证记录保留，仅更新 verified_reference。

Linux AppImage 使用 AppImage/type2-runtime 20251108，MIT 及其静态依赖许可说明见 `licenses/AppImage-type2-runtime-LICENSE.txt` 与 https://github.com/AppImage/type2-runtime/tree/20251108 。runtime SHA256 在 Linux 构建记录中；GTK／GL／Opus／字体等使用宿主系统安装的库。

## Go Bold（托盘角标）

托盘未读数字使用 `golang.org/x/image/font/gofont/gobold` 的内置 Go Bold 字体，以原生矢量字体栅格化高 DPI 角标。Copyright (c) 2016 Bigelow & Holmes Inc.，BSD 三条款，完整许可见 `licenses/GO-FONTS-LICENSE.txt`。不替换聊天正文的系统字体。

- Linux 原生语音通过 purego 调用宿主 PulseAudio 客户端库 `libpulse.so.0`（LGPL-2.1-or-later）；不复制或静态链接该库。接口依据 [PulseAudio 官方文档](https://www.freedesktop.org/software/pulseaudio/doxygen/)，源代码见 [freedesktop.org/pulseaudio](https://gitlab.freedesktop.org/pulseaudio/pulseaudio)。测试使用自生成 PCM 与隔离服务，不分发录音。
