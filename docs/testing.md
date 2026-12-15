# 测试与视觉对照

## 音频可视化（第 58 轮）

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium node scripts/generate-audio-analysis.mjs
go test ./internal/desktop -run 'TestAudioAnalysis|TestAudioVisual|TestLinuxAttachment' -count=1
go test -race ./internal/desktop -run 'TestAudio|TestLinuxAttachment|TestBackground|TestSystemNot' -count=1
```

lite 添加 `-tags=lite`。生成器使用固定干净 main 和 OfflineAudioContext，不向输出设备播放声音；提交的 JSON 保留实际 Chromium 版本。数值参考、不同采样率、预解码／可听位置、连续定位、并发／上限、两种卡片的实际像素变化、减少动画及暂停稳定性均有回归。Linux 真实输出回归沿用私有音频服务，另外检查音量／定位／重播后的波形；实体设备和浏览器余辉另计。


## 常规检查

先按[开发指南](development.md)构建 Opus。以下命令均在仓库根目录运行：

```powershell
./scripts/go.ps1 fmt ./...
./scripts/go.ps1 vet ./...
./scripts/go.ps1 test ./...
./scripts/go.ps1 test -race ./... -timeout=35m
./scripts/go.ps1 test -tags=lite ./... -timeout=35m -count=1
./scripts/go.ps1 test -tags=lite -race ./... -timeout=35m -count=1
python scripts/check-source.py
```

测试覆盖原生交互、任务状态、消息解析、缓存、OAuth、DPAPI、WebSocket、上传、AI SSE 和语音传输。网络协议使用本机服务，音频使用生成的 PCM，不采集实体麦克风或向公共房间发消息。

第 51 轮增加密集长消息性能样本和真实 main 相似度 oracle。`TestMainFoldSimilarityOracle` 同时验证正常缓存、缓存耗尽、重复和反向比较；`TestMainFoldGroupOracle` 在公共／用户房验证同一批分组。期望值由干净网页源码生成，不由原生算法生成。可复核：

```sh
NIGHTCORD_WEB_SOURCE=.qa/web-main node scripts/generate-fold-groups.mjs
go test ./internal/desktop -run 'TestMainFold|TestFoldSimilarity|TestUTF16Length' -count=1
go test ./internal/desktop -run '^$' -bench '^BenchmarkFoldLongHistory$' -benchtime=3x -count=1 -benchmem
```

两种构建运行相同测试，轻量版加 `-tags=lite`；可用 `-race` 验证既有折叠焦点、历史补页和长度校验路径。性能样本只说明本机夹具，缓存有明确数据预算，不能外推所有历史规模或平台帧率。第 51 轮的完整命令、退出码与样本结果在 PROGRESS。

## Linux 音频附件（第 57 轮）

```sh
go test ./internal/desktop -run 'TestLinuxAttachmentAudio|TestAudio' -count=1
go test -race ./internal/desktop -run 'TestLinuxAttachmentAudio|TestAudio|TestBackground' -count=1
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/cards/web node scripts/capture-cards.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/cards/native" go test ./internal/desktop -run TestAudioMainCardLayouts -count=1
```

lite 添加 `-tags=lite`。需要 `pulseaudio`／`pactl`，缺少工具时明确跳过；Linux CI 安装工具并执行普通测试和专项竞态。每个场景使用私有服务及独立测试子进程，ALSA 回退明确设为无效测试设备，避免操作宿主硬件。验证实际 PCM、音量、暂停、改变内容的定位、结束／重播、WAV／MP3、设备不可用后的恢复、服务断连、默认原生卡片入口、焦点与取消后的文件清理，并等待正常输出五秒空闲释放。不是实体设备、PipeWire 或 ALSA 实机验收。

## Linux 语音设备（第 56 轮）

```sh
# 开发／CI 测试工具；应用本身不执行这些命令。
sudo apt install libpulse0 pulseaudio pulseaudio-utils
go test ./internal/desktop -run 'TestLinuxVoice|TestVoice|TestOpus' -count=1
go test -race ./internal/desktop -run 'TestLinuxVoice|TestVoice|TestOpus|TestBackground|TestSystemNot' -count=1
```

lite 添加 `-tags=lite`。`TestLinuxVoice*` 创建私有服务、临时 Unix socket 与 null sink／remap source，生成 PCM 验证真实库输入／输出、四档增益与饱和、2.5ms 短包的持续 PCM、设备移除、空闲／握手中取消、服务器断开和资源释放。缺少 PulseAudio 工具时明确跳过，CI 安装工具执行；不录制或播放宿主设备。UI 按既有 `capture-voice.mjs`／`TestVoiceInput*` 验证 main 四宽度与原生焦点／动效，物理设备与 PipeWire 验收另计。

## 语音 FEC（第 55 轮）

```sh
go test ./internal/desktop -run 'TestVoiceJitter|TestVoiceReceive|TestOpusFEC' -count=1
go test -race ./internal/desktop -run 'TestVoice|TestOpus|TestBackground|TestSystemNot' -count=1
```

lite 添加 `-tags=lite`。固定合成语音包由 `python3 scripts/generate-opus-fec.py` 使用官方 libopus 编码，不依赖设备／联网。测试直接调用 C 解码 API 生成期望 PCM，并确认冗余恢复和 PLC 的样本不同，避免只测到回退路径。覆盖接收调度的回绕、乱序、重复、变长丢包、下一包保留、迟到、连续丢包／DTX、损坏数据、重启和 SDP。实际 Windows 音频与网络听感仍待验收。

## 语音接收连续性（第 54 轮）

```sh
go test ./internal/desktop -run 'TestVoiceJitter|TestVoiceReceive|TestVoiceRemoteTrack|TestOpus' -count=1
go test -race ./internal/desktop -run 'TestVoice|TestOpus|TestBackground|TestSystemNot' -count=1
```

lite 添加 `-tags=lite`。确定性时钟覆盖乱序／重复／迟到、两种 RTP 回绕、不同帧长、连续丢包、长静默与暂停恢复。真实 libopus 检查 PCM 输出；本机 Pion 连接在保持对端在线、没有后续 RTP 时验证输出失败释放读取。完整本地通话测试继续覆盖音量、设备选择、静音、说话状态与离开，不使用实际麦克风或扬声器。

## 语音成员音量（第 52 轮）

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_SOURCE=.qa/web-main NIGHTCORD_WEB_OUT=.qa/voice/web node scripts/capture-voice.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/voice/native" go test ./internal/desktop -run 'TestVoice|TestOpus' -count=1
go test -race ./internal/desktop -run 'TestVoice|TestOpus|TestBackground|TestSystemNot' -count=1
```

轻量版同样运行，添加 `-tags=lite`。浏览器加载实际 main 的 VoiceUI，并注入本机状态／音量管理夹具，验证成员音量的 5% 步长、端点、独立值、Escape／返回及离开焦点；四宽度保存成员音量与长姓名截图。原生另验证 320×320 触控和焦点滚动、150ms 淡入中间态／减少动画、PCM 饱和、UI 到播放增益绑定及并发。既有真实本地 WebRTC／Opus 测试在接收音频时检查多个成员／总音量组合的回调值，不使用实体麦克风或扬声器，不代表 Windows 听感验收。

## 真实 Windows 窗口

```powershell
python scripts/verify-window.py
python scripts/verify-window.py --panel settings --width 760
```

脚本用临时数据启动离线窗口，验证标题栏、图标、圆点、缩放和退出保存；结果在 `.qa/window`。`--pointer` 会短暂移动鼠标来检查拖动和双击。`--panel login` 只指向本机不可用端口。

独立 WebView2 流程测试需要桌面会话和 WebView2 Runtime：

```powershell
$env:NIGHTCORD_LINK_BROWSER_PROBE = '1'
./scripts/go.ps1 test -v -count=1 ./internal/desktop
Remove-Item Env:NIGHTCORD_LINK_BROWSER_PROBE
$env:NIGHTCORD_AUTH_BROWSER_PROBE = 'fixture'
./scripts/go.ps1 test -v -count=1 ./internal/desktop
Remove-Item Env:NIGHTCORD_AUTH_BROWSER_PROBE
```

普通浏览测试验证历史、新窗口链接、下载内容、会话保留和退出清理。授权 `fixture` 验证本机跳转、交换和保存；`protocol` 通过 ShellExecute 验证应用协议转交并恢复注册表；`production` 只查看公开登录表单，不输入真实账号。常规 CI 不运行依赖交互桌面的流程。

设置 `NIGHTCORD_LINK_BROWSER_SCREENSHOT` 或 `NIGHTCORD_AUTH_BROWSER_SCREENSHOT` 可保存截图。普通浏览器原生窗口截图不包含 WebView2 合成层，后者另存为路径加 `.web.png`。运行普通测试前清除探针环境变量。

## 重构前后原生对照

要检查控件拆分是否影响布局，可在两个源码目录分别执行以下命令。使用不同的空输出目录、相同的字体和构建标签。两版分别比较，不用 embed 的表情截图作为 lite 的期望值。

```sh
out="$PWD/.qa/native-check"
mkdir -p "$out"
NIGHTCORD_SNAPSHOTS="$out" NIGHTCORD_CAPTURE_DIR="$out" go test ./internal/desktop -count=1 \
  -run '^Test((Core|Task|Format)ReferenceSnapshots|PanelLayouts|Round3Layouts|ComposerLayoutAndCaret|FriendsNativeNavigationAndCapture|AccountPanelsNavigationAndLayout|InviteControlsNativeLayout|PrivateTypingCompletion|PrivatePickerReplyAndFocus|DMBackgroundRevisionsHideAndNavigation|VisibilityRosterSilentChangesAndSelfIdentity|ChatMessageLayoutAndActions|ToolVisualLayoutAndKeyboard|AlertSettingsCategoriesFocusAndCards)$'
```

用 `diff -qr` 比较两目录中的 PNG 和布局 JSON。任务钟和部分私信时间来自系统时钟，用户房消息还会显示秒数。可先在两个版本分别 `go test -c -o <绝对路径> ./internal/desktop`，再从各自的 `internal/desktop` 目录同时运行测试程序，设置同样的两个输出环境变量并使用 `-test.run` 传入上述表达式。lite 在编译时加 `-tags=lite`。如果差异集中在用户房时间，单独同步启动两份程序，使用 `-test.run '^Test(PrivateTypingCompletion|PrivatePickerReplyAndFocus)$'` 重拍并重新比对，不遮挡或排除时间区域。只比较相同场景；这项检查不替代真实网页或操作系统窗口验证。

私信、资料和附件的补充场景使用相同的输出环境变量，表达式为 `^Test(DMMainSelectionCapture|ProfileCaptureAndShortWindow|ProfileAvatarMainCapture|FileDownloadStatusSnapshots|MainDMModeNavigationAndSurface|LatestFoldControlsCapture|AudioMainCardLayouts)$`。共用连接的本地回环测试可单独运行 `go test -race ./internal/chatstream`，覆盖收发、断连、阻塞读取和队列满时取消。

语音及图片补充场景使用 `^Test(VoiceMemberVolumeNavigation|VoiceInputNavigation|ImageViewerMainLayoutAndCapture|ImageViewerLoadingAndReducedMotion|InlineImagePlaybackAndSharedPreview|WebPFirstPreviewWithReducedMotion)$`。批量渲染应与虚拟音频连续性测试错开，避免挤占 2.5ms 发送时钟。出现 PCM 连续性失败时，可先单独运行 `go test ./internal/desktop -run '^TestLinuxVoicePCMThroughNativeServer$' -count=3`，再按原参数复跑全量。

房间管理、导航与提及补充场景使用 `^Test(RoomAdminMenuBoundsAndLongConfirmation|RoomAdminPagesGuardAndConnection|RoomAdminSavebarBoundsAndReadonly|RoomAdminMembersSearchMenuAndInvites|MentionChipScreenshots|ManagedMentionCompletionIdentity|RoomNavigationLayoutAndDestinations)$`。若 `identity-mention-*.png` 中消息时间跨秒，单独同秒启动两份测试程序运行 `^TestManagedMentionCompletionIdentity$` 并重新比较完整图片。

## 网页对照

需要 Node.js、独立安装的 Playwright，以及完整上游网页检出。当前统一基准为线上 `main@21b13ec14292c7ada34e30b6c53932bc8dbbd69d`，默认读取 `.qa/web-main`；所有截图脚本校验完整 SHA、main／detached 分支和干净工作区，包括未跟踪文件。`NIGHTCORD_WEB_SOURCE` 可指定同一提交的独立检出；同 SHA 的 dev 也不接受，不借用上游的 node_modules。首次可执行 `git -C ../nightcord-work worktree add --detach ../nightcord-desktop/.qa/web-main 21b13ec` 建立本地快照；不要覆盖已有未保存的参考目录。下文有轮次标识的旧基准／结果为历史证据，当前命令以本节及文末为准。

```powershell
npm ci --prefix scripts
npx --prefix scripts playwright install chromium
$env:NIGHTCORD_WEB_SOURCE = (Resolve-Path .qa/web-main).Path
node scripts/capture-web.mjs
node scripts/capture-media.mjs
$env:NIGHTCORD_SNAPSHOTS = Join-Path (Get-Location) '.qa/native'
./scripts/go.ps1 test -run 'Test.*ReferenceSnapshots' ./internal/desktop
Remove-Item Env:NIGHTCORD_SNAPSHOTS
python scripts/compare-screenshots.py
```

普通网页截图拦截外网请求；媒体脚本仅下载公开贴纸和表情作为夹具，不发送聊天消息。若需系统 Chrome，可设置 `NIGHTCORD_BROWSER_CHANNEL=chrome`。`NIGHTCORD_WEB_SCALE` 和 `NIGHTCORD_WEB_OUT` 控制普通网页截图缩放与输出位置。

`.qa/comparison.html` 提供并排与叠加对照。150% DPI 的真实窗口比较使用网页缩放 `1.5` 和输出 `.qa/web-150`，再运行 `python scripts/compare-window.py`。软件截图、真实窗口和线上功能是不同验证范围，不能将某一组截图通过视为完整 1:1。

公共房消息的独立对照使用相同姓名、内容、时间和 360／760／1200px 视口，拦截全部外网请求。网页截图另外保存布局尺寸和 Chromium 实际使用的字体；原生测试保存相同消息的边界及悬停／键盘状态：

```sh
NIGHTCORD_WEB_SOURCE=.qa/web-main NIGHTCORD_WEB_OUT=.qa/chat/web node scripts/capture-chat.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/chat/native" go test ./internal/desktop -run TestChatMessage -count=1
python scripts/compare-screenshots.py --root .qa/chat
```

回归覆盖鼠标／Tab／Enter 回复、保留 Unicode 草稿与输入焦点、点击作者打开对应资料、长姓名布局、提及悬停反馈，以及定位高亮结束、重复定位重启和减少动画。字体候选顺序对齐 Segoe UI／Noto Sans JP，并以 Arial 匹配 Chromium 无对应字体时的拉丁后备字体；不分发系统字体。Linux Pango 与 Chromium 仍有自然行高／像素取整差异，Windows DirectWrite 与实际显示缩放需另行验收。

格式面板另用 320／360／760／1200×640 和 760×320 的聊天夹具，对照首页、代码编辑、展开选项及键盘插入按钮。网页脚本使用上游原样 CSS，记录面板尺寸、字段字体和实际焦点；所有外网请求均被拦截：

```sh
NIGHTCORD_WEB_SOURCE=.qa/web-main NIGHTCORD_WEB_OUT=.qa/format/web node scripts/capture-format.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/format/native" go test ./internal/desktop -run 'TestFormatNavigation|TestFormatDismissal|TestFormatOptionsMotion' -count=1
python scripts/compare-screenshots.py --root .qa/format
```

回归通过实际 Tab／Shift+Tab／Enter 验证打开时聚焦加粗、进入编辑器、矮窗口滚动到新增字段和插入按钮、返回原入口、Unicode 插入及草稿焦点。另验证内外弹层分层 Escape、关闭按钮、点击／Tab 离开、切换搜索时保留目标焦点，以及 120ms 箭头动画在减少动画偏好下直接完成。文本框保留自然字体行高和 52px 最小多行高度，字体取整的剩余差异仍按平台验证。

`TestFormatSelectionFocusAndValidation` 通过真实选区和提交验证网址／普通标题的不同入口焦点，覆盖 10 类字段错误、自动展开隐藏选项、矮窗口滚入错误字段和编辑后清除错误；保留 Unicode 草稿与编码结果。媒体测试操作真实下拉菜单，检查类型切换保留输入、隐藏字段不写入当前类型，以及强调色禁用时退出 Tab 顺序、启用后可打开并分层返回。

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/format/native" go test ./internal/desktop -run 'TestFormatSelectionFocus|TestFormatMediaSwitch|TestFormatEditorThemes|TestFormatCoarse' -count=1
```

格式脚本另生成 `format-editor-*`：灰紫／靛蓝／梅兰三套主题、320／1200px 下的链接标题焦点、TrueColor 说明、音乐表单，共 18 组。原生回归检查说明边界和分层 Escape，以及粗指针偏好与 100%／150%／200% 缩放下的 44 DIP 目标和键盘定位。说明使用原生 tooltip 的点击关闭行为；Windows 触控设备与 DPI 仍需实机验证。

公共消息输入栏另用相同五种视口，输入短网址、长网址、中日文／emoji 混排和十行草稿，分别定位开头、末尾，再将网址选区带入链接编辑器，共 45 组截图：

```sh
NIGHTCORD_WEB_SOURCE=.qa/web-main NIGHTCORD_WEB_OUT=.qa/composer/web node scripts/capture-composer.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/composer/native" go test ./internal/desktop -run TestComposer -count=1
python scripts/compare-screenshots.py --root .qa/composer
```

网页脚本触发实际 `input` 事件，记录高度、换行规则、滚动和选区；原生记录输入栏边界与光标位置。回归验证 140 DIP 高度上限、首尾光标可见、草稿缩短及发送后恢复单行、Shift+Enter、输入法预编辑／提交、缩放和窗口尺寸变化后的选区与插入位置。另检查整栏焦点边框、Tab 进入操作按钮、768px 断点及粗指针的 44 DIP 目标。按钮画面回归比较按压过渡中间帧、稳定帧与取消后恢复；减少动画时直接显示目标透明度。

早期格式截图直接赋值却未触发 `input`，没有运行网页自动增高，造成“网址单行横向滚动”的误判；现已修正。网页实际采用 `pre-wrap`／`break-word`，超过 140px 后纵向滚动。在当前 Linux 环境，320px 窗口的短网址因 Pango 与 Chromium 断行规则不同仍为三行／两行；360px 及更宽视口对应短网址高度一致。MyGo 当前公开编辑器接口没有对应的局部断行策略，后续需要在文本引擎层处理并复核 Windows；不通过改写草稿或禁用换行绕过。

`TestFormatSingleLineMetrics` 验证链接与音乐表单的单行字段：320／1200px、100%／150%／200% 缩放下输入拉丁、中日文、emoji、组合音标、阿拉伯文、印地文和长网址，字段及表单高度稳定；首尾光标保持可见且垂直居中，输入法预编辑不改变高度、提交不改写原文，清空及 Escape 返回保持草稿安全。当前 Linux 原生字段统一为 35 DIP，网页为 34px；原生此前随中日文字形增高至 40px 的问题已消除。高度根据实际字体度量计算，多行代码／文字字段保持自然行高。标签和选择控件的自然字体累计差异、Windows 字体与实际输入法候选窗仍需实机对照。

`TestToolReadingPosition` 验证搜索／收件箱在关键词、未读筛选、房间、身份及页面变化后回到顶部；新消息与已读刷新保留滚动偏移和聊天草稿。原有分页键盘定位继续验证加载更多后聚焦新增行。日期弹层 Escape 返回对应日期输入框，再按 Escape 返回聊天。

导航与成员栏对照包含 320／360／760／1200px、classic/current 两种成员栏、移动端在线、语音和离线成员，以及聊天内系统提示：

```sh
NIGHTCORD_WEB_SOURCE=.qa/web-main NIGHTCORD_WEB_OUT=.qa/navigation/web node scripts/capture-navigation.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/navigation/native" go test ./internal/desktop -run '^TestMain' -count=1
python scripts/compare-screenshots.py --root .qa/navigation
```

默认界面回归验证大厅、私信按模式启停、两种成员栏、资料卡与设置、登录后绑定房间并启动账号级 DM，以及欢迎提示去重与临时消息不占历史容量。既有测试继续覆盖抽屉、焦点、尺寸变化与减少动画；独立动态记录测试只属于归档实验夹具。

离线头像使用 MyGo `ui/shader` 的颜色效果，按 CSS `grayscale(.5)` 计算后再应用 45% 透明度。`TestOfflineAvatar` 验证红／绿／蓝、白色、半透明与全透明图片的合成、圆角边缘、100%／150%／200% 比例，以及上线恢复颜色与头像点击资料；不增加图片下载或修改缓存。软件渲染可覆盖颜色矩阵，Windows D3D11 的实际驱动输出仍需实机验证。

搜索、收件箱、帮助和筛选焦点另有四种宽度的独立夹具，使用长中日文昵称验证换行、信息行与正文边界：

```sh
NIGHTCORD_WEB_SOURCE=.qa/web-main NIGHTCORD_WEB_OUT=.qa/tools/web node scripts/capture-tools.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/tools/native" go test ./internal/desktop -run TestToolVisualLayoutAndKeyboard -count=1
python scripts/compare-screenshots.py --root .qa/tools
```

测试通过真实 Tab／Enter 操作筛选、帮助折叠和搜索结果，检查 Escape 返回后保留草稿与输入焦点，并覆盖减少动画。宽窗口收件箱筛选同行排列，窄窗口自动换行保证可达；网页版同宽度部分筛选溢出，因此保留这项适配差异。帮助文案使用当前 main 的 9 主题／50 篇文章；私信按运行时模式开放，包含用户房，不开放独立动态页。

分页专项使用 105 条本地消息，验证 50／100／105 条边界、加载按钮消失、筛选／房间／身份切换重置、刷新保留展开数量，以及新消息挤出焦点行后的恢复。通过 Tab 滚动到加载按钮，Enter 加载后核对新增第一条及其可视位置；搜索跳转不清除未读，收件箱跳转标为已读，返回原消息后焦点落在消息行，继续 Tab 进入该消息的操作。未读筛选移除末行会定位补入的下一条，空结果继续恢复到筛选入口。

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/tools/native" go test ./internal/desktop -run 'TestToolPagination|TestToolPageChanges|TestToolBoundary|TestToolMessagePreview' -count=1
```

`capture-tools.mjs` 另生成 360／1200px 的 `tools-page-*` 截图，并记录网页加载数量及实际焦点文本。预览测试覆盖嵌套 Markdown、引用、中文／emoji、格式与提及组合、base64、附件名称、未知标记和代码。预览与搜索匹配共用转换，但不改写消息正文或复制文本；只含回复标记时回退到可读占位。附件和代码继续采用桌面端已有摘要，避免网页的原始标记回退。

第 16 轮重新测量了公共消息：Linux 原生作者行 15px 拉丁／CJK 高度为 18／23px，Chromium 为 17／21px；14px 时分别为 17.5／22px 与 16／20px。差异来自 Pango hinted ascent／descent 向上取整及字体后备，四条夹具消息累计约 6–7px；正文 1.6 倍行高已基本一致。当前保留自然字体高度，不用针对 Linux 的固定裁切或负边距影响 Windows／不同字体的内容。Windows DirectWrite、认证徽标基线与 DPI 对照仍待完成。

语音标题栏与面板使用离线状态夹具，覆盖 320／360／760／1200px、长房间名称、接通中／仅收听／开麦／错误、原生窗口按钮和矮窗口滚动。网页脚本调用真实 `VoiceUI`，拦截外网，不调用媒体设备：

```sh
NIGHTCORD_WEB_SOURCE=.qa/web-main NIGHTCORD_WEB_OUT=.qa/voice/web node scripts/capture-voice.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/voice/native" go test ./internal/desktop -run 'TestVoice|TestRoomTime' -count=1
python scripts/compare-screenshots.py --root .qa/voice
```

回归验证快捷开麦只提交一次请求并等待后端确认，取消连接、设备页分层 Escape、接通／离开后的焦点迁移、返回标题栏／账号栏／移动抽屉、音量端点与静音恢复、减少动画，以及矮窗口通过 Tab 滚动到操作按钮。计时仅在面板打开时每秒刷新，另覆盖未知起点、未来起点和超过一小时。日期测试覆盖凌晨边界、昨天／一周／跨年／未来、旧格式和服务器时间戳、夏令时与午夜刷新。实际麦克风、输出设备和通话质量需另行实机验收。

窄窗口原生版保留窗口控制并收起语音文字，网页原版保留完整语音文字；这项适配会计入截图差分。语音设备页、每成员音量、阴影与自然字体高度仍需后续对照。

说话指示测试使用本地合成 PCM 与真实 Opus／Pion WebRTC：验证服务端 MID 对应成员、本地与远端同时活动、停止收包后的到期清除、恢复收包与静音；不依赖真人讲话。检测按每帧 PCM 的归一化 RMS 大于 0.02 点亮，保留 350ms，约每 100ms 更新；它显示音量活动，不区分人声、音乐和背景噪音。并发回归验证 PCM 写入、界面读取和连接代际替换，覆盖成员静音／离开、取消、未知与重复 MID、控制请求等待期间活动到期。

新增四组 `voice-speaking-*` 网页／原生截图（320／360／760／1200×640），验证两名成员的光圈、“您”标记、12px 标签、头像配色与设备入口。头像颜色沿用网页的 Unicode 码点哈希，包含非拉丁名字与大写展开测试；普通成员栏头像保持原有配色。第 52 轮已将其他成员行改为音量入口与右箭头，接入独立音量页。

## 账号功能本地联调

**私信和用户房均为当前 main 功能。** 私信、用户房 HTTP 与用户房 WebSocket 的内部代码测试随 `go test ./...` 执行，包含原生控件、重试编号、分页、身份校验、取消与账号隔离。

已安装依赖的 Nightcord backend 与 SEKAI Pass checkout 可启动本地真实 Worker 测试。脚本只执行 dry-run 编译、临时数据库和 loopback 请求：

```sh
node scripts/account-backend-smoke.mjs ../nightcord-work/backend /path/to/sekai-pass --dm # 含显示状态多连接同步
node scripts/account-backend-smoke.mjs ../nightcord-work/backend /path/to/sekai-pass --rooms
node scripts/account-backend-smoke.mjs ../nightcord-work/backend /path/to/sekai-pass --room-chat
```

Linux 开发机需安装 `libopus0`，以执行真实 Opus 编解码与注入 PCM 的 WebRTC 回归；Linux 语音和附件播放现已接入，实体设备验收另计。测试夹具在内存中保留授权令牌，生产 Windows 登录继续使用 DPAPI，未引入明文凭据回退。未设置本地后端环境时，可选 `*Miniflare` 集成测试自动跳过。

可选界面捕获（760 / 1200 宽）只读离线夹具：

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/account-panels" go test ./internal/desktop -run TestAccountPanelsNavigationAndLayout -count=1
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/conversation-media" go test ./internal/desktop -run 'TestPrivateTypingCompletion|TestPrivateHistoryAnchorAndGroups|TestImageViewerRetryZoomAndNaturalSize|TestManagedMentionCompletionIdentity|TestPrivateQuoteHistoryLookup' -count=1
```

会话与媒体回归覆盖 Unicode／光标范围、候选键盘与鼠标操作、回复保留、账号隔离、历史插入后的滚动锚点、分组复制、图片失败重试、自然比例校正，以及缩放／滚轮／捏合／拖动／键盘／Escape。图片测试通过 loopback HTTP 服务返回 PNG，不依赖生产图片上传；可选截图路径请使用绝对路径。

用户房提及回归使用本地分页成员接口，验证同名账号、在线排序、排除封禁／自己、旧请求取消、读取失败与 Enter 等待行为。引用定位测试分别覆盖 HTTP 私信和用户房 WS 事件，验证连续历史页、停止条件、取消后的响应、返回阅读位置和查找期间暂停已读。真实 `--room-chat` 联调另验证正式成员读取、身份提及消息保存及历史回读。

## 上传与媒体任务回归

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/upload-media" go test ./internal/desktop -run 'TestUpload|TestViewerOriginalPixels|TestFileCardMetadataAndCopy' -count=1
```

本地 TLS 服务覆盖上传初始化、签名传输、保存确认三个阶段，验证传输计数、取消与管道退出、失败重试、Unicode 选区插入、期间编辑草稿、256 字符限制和身份切换后的迟到响应。测试不上传生产文件。大图夹具验证 3200 像素原尺寸解码、旋转／复位与平移，文件卡片验证 360px 下长文件名和链接复制。

动态图片与工具焦点回归：

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/animated-tools" go test ./internal/desktop -run 'TestAnimat|TestToolsFocus' -count=1
```

测试生成 GIF / APNG 并通过本机 HTTP 提供，检查画面实际换帧、暂停后静止、原尺寸与旋转、循环开关、重播、减少动画、取消请求、迟到结果和失败重试；另外覆盖文件／画布／帧数限制与损坏输入。工具页测试覆盖 760px／1200px 下提醒类型筛选、已读后的焦点恢复、搜索自动聚焦、日期弹层 Escape 和任务编辑的分层退出。

WebP 与任务导航回归：

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/webp-tasks" go test ./internal/desktop -run 'TestWebP|TestAnimatedViewer|TestTaskFocus|TestTaskRailKeyboard|TestTaskEditKeeps|TestTaskPrinterConflict' -count=1
```

WebP 使用自行生成的纯色有损／无损数据，覆盖实际换帧、透明通道、偏移帧、背景清除、重播、停止首帧，以及截断文件、越界尺寸和帧数上限。任务交互验证保存到取单、打卡、归档、删除及撤销的键盘焦点往返，另覆盖出纸口占用、红单取下、子项重排保留勾选、任务已删除时保留编辑内容、轨道方向键与减少动画。

列表播放与首帧／缓存回归：

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/list-media" go test ./internal/desktop -run 'TestInlineImage|TestWebPFirst|TestImageSpoiler|TestImageCache|TestImageMedia' -count=1
```

使用不带扩展名的 loopback 地址验证 GIF／APNG／WebP 实际换帧、暂停／继续、点击放大、关闭后重新播放、减少动画、滚出虚拟列表及切换页面释放。下载计数验证列表／查看器／动画原尺寸共用数据。另覆盖 WebP 首次在减少动画状态下直接显示、剧透图片揭开前不下载、身份切换取消、304 条件刷新、断网缓存、旧缓存兼容读取、私有／禁止缓存响应及损坏／过大画布不落盘。

音频附件回归：

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/audio" go test -race ./internal/desktop -run TestAudio -count=1
```

普通测试解码生成的 WAV／MP3，检查 PCM 输出、暂停定位、损坏文件拒绝和文件句柄释放；注入设备夹具验证原生卡片播放／暂停／重播、真实时长覆盖描述、进度拖动与 Home／End、停止后的焦点、重试、点击前不读取、取消请求、迟到打开、切换身份／页面及虚拟列表卸载。普通测试不连接实体输出设备。

可选 Windows 实机静音探针（本轮 Linux 环境未执行）：

```powershell
$env:NIGHTCORD_AUDIO_PROBE = '1'
./scripts/go.ps1 test ./internal/desktop -run TestAttachmentWindowsAudioProbe -count=1
Remove-Item Env:NIGHTCORD_AUDIO_PROBE
```

探针生成一秒静音 WAV，实际打开输出设备，验证播放位置前进、暂停定位和自然结束；仍需手工听检 MP3、设备拔插／默认设备切换及与语音同时播放。本轮未进行这些实机验证。


## 指定最新版复核

第 23 轮 dev 对照已撤销；以下第 25–29 轮记录使用当时线上 `main@336554a`，当前基准见本文开头。`capture-navigation.mjs` 检查真实默认 classic，覆盖 classic/current 两种成员栏，断言大厅可见、尚未初始化私信管理器时的占位禁用、没有消息／动态页签，并将欢迎提示添加到聊天。普通应用构造器启用用户房和私信服务；运行后的 DM 模式由 `capture-dm.mjs` 对照，不能用初始 HTML 占位判断功能关闭。

```sh
NIGHTCORD_WEB_OUT=.qa/round25/web node scripts/capture-navigation.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round25/native" go test ./internal/desktop -run '^TestMain' -count=1
```

预装 Chromium 可用 `NIGHTCORD_TEST_CHROMIUM` 指定。默认界面测试在 `main_reference_test.go`；归档实验回归使用 `newDevDesktop`，不作为主界面对照。详细结论见[核对报告](latest-web-audit.md)。

## 第 25 轮新增覆盖

`capture-rooms.mjs` 用 main 实际 RoomsView／ManagedChatView 和虚构管理器截图大厅、游客“我的房间”和用户房；`capture-settings.mjs` 对照紧凑设置导航及声音／消息／成员分类，拦截启动、外部请求，不调用真实媒体设备。

`chat_reading_test.go` 覆盖阅读锚点、首次打开保留旧位置、新消息首条跳转、重复消息和免打扰计数、输入栏浮层；`alert_controls_test.go` 覆盖设置分类返回、Escape、键盘与布局。`rooms_directory_test.go`、`managed_main_test.go` 覆盖游客请求不携带令牌、用户房默认界面、格式草稿隔离、工具与任务作用域、显示规则显式确认及无请求 ID 的 ready 恢复。全部使用本机虚构服务。图片查看器测试使用独立缓存，防止本机临时端口复用读到旧图片。

## 第 26 轮私信恢复

第 26 轮使用当时基准 `main@336554a`，实际调用 `DirectMessageView.render()` 核查 on／read-only／off 模式。`dm_surface_test.go` 覆盖匿名能力、动态入口、宽窄布局、请求／隐藏／只读状态和保留用户房连接；`dm_main_flow_test.go` 使用本机 HTTP 服务验证请求拒绝与重新允许、带回复发送、已读、历史分页、拒收及隐藏／恢复，并验证后台提醒、修订去重与作用域。原有协议身份、取消、重试与 WebSocket 测试继续执行。

```sh
NIGHTCORD_WEB_OUT=.qa/round26/web node scripts/capture-dm.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round26/native" go test ./internal/desktop -run '^TestMainDMModeNavigationAndSurface' -count=1
```

网页截图使用当前 main 的真实 DirectMessageView、虚构 manager 并拦截外部请求，覆盖 320／360／760／1200px 的列表、会话、请求、隐藏、只读、菜单和关闭模式；没有真实账号或媒体设备调用。


## 第 27 轮队列、已读与书签

新增 `dm_outgoing_test.go` 和 `dm_reads_test.go`，以本机 HTTP 验证连续提交、乱序确认、缺口分页、编号重试、后台草稿／焦点保持、350ms 已读合并、在途目标提升、隐藏／退出取消与关窗提交。`dm_picker_test.go` 验证 320／360／760／1200px 和 760×320 的弹层边界、分类方向键与 Escape 焦点。

`managed_reading_test.go` 使用临时状态文件和虚构房间连接，覆盖重启恢复、偏移校正、账号／房间／服务器隔离、正文不落盘、旧消息补查、网络失败、历史耗尽及权限变化。`rooms_form_test.go` 覆盖字段高度、策略单选键盘顺序、新建默认值与只读禁止编辑。

```sh
NIGHTCORD_WEB_OUT=.qa/round27/web node scripts/capture-dm.mjs
NIGHTCORD_WEB_OUT=.qa/round27/web node scripts/capture-rooms.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round27/native" go test ./internal/desktop -run '^TestDMOptimistic|^TestMainDM|^TestManagedReading|^TestMainRoom|^TestMainManaged' -count=1
python3 scripts/compare-screenshots.py --root .qa/round27
```

当时网页参考严格校验 main@336554a，现有脚本统一校验本文开头的 21b13ec；截图不是全像素一致的自动判定。公共 CDN 图像也被网页脚本拦截，缺图区域不参与人工图片一致性判断。

若未安装 Playwright 对应浏览器，可在命令前设置 `NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium` 使用本机已安装的 Chromium。

## 第 28 轮管理页

`rooms_admin_test.go` 验证详情／设置／成员／邀请页面、未保存离开确认、导航取消／迟到响应、保存失败与服务器确认、权限撤销、成员分页去重和邀请撤销重试。四种宽度和矮横窗覆盖保存栏、菜单与长名称确认框，保留同房连接及草稿。

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round28/web node scripts/capture-rooms.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round28/native" go test ./internal/desktop -run '^TestRoomAdmin|^TestMainRoom|^TestMainManaged|^TestManagedReading' -count=1
python3 scripts/compare-screenshots.py --root .qa/round28
node scripts/account-backend-smoke.mjs ../nightcord-work/backend /path/to/sekai-pass --room-admin
```

最后一项运行 `TestMainRoomAdminMiniflare`，通过默认原生 UI 创建房间、进入聊天、保存资料、查看成员、生成／撤销邀请并返回聊天。两个真实 Worker 仅在本机运行、账号为虚构测试数据；OAuth 和聊天地址在发送身份前强制检查 loopback。后端构建仅为 dry-run，不部署生产。媒体及音频设备不参与此验收。


## 第 29 轮原生文件保存

`file_download_test.go` 只连接 httptest 本机服务，系统保存／显示文件夹使用注入的模拟函数。测试覆盖暂存后提交、已有目标保护、无凭据重定向、取消竞争、保存错误与重试、四项并发上限、目标路径冲突，以及账号／用户房隔离。`TestFileDownloadStatusSnapshots` 生成原生状态截图；系统文件对话框和媒体设备不参与测试。

```sh
go test -race ./internal/desktop -run 'TestFileDownload|TestFileSaveNames|TestManagedFileDownload' -count=1
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round29/native" go test ./internal/desktop -run 'TestFileDownloadStatusSnapshots|TestCardPalette' -count=1
```


## 第 29 轮资料卡

`profile_test.go` 覆盖资料身份解析、历史快照、用户房隔离、独立关注开关与保存失败、响应式／短窗／键盘，以及本机公共／用户房认证刷新和访客 Cookie 改名重连。不会使用真实账号或播放媒体。

```sh
go test -race ./internal/desktop -run 'TestProfile|TestGuestProfile' -count=1
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round29/web node scripts/capture-profiles.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round29/native" go test ./internal/desktop -run 'TestProfileCaptureAndShortWindow' -count=1
```

## 2026-11-29 main 夜间对照复现

第 29 轮始终使用 `main@336554a`，证据索引见 [核对报告](latest-web-audit.md)，每阶段测试结果见 [PROGRESS.md](../PROGRESS.md)。`.qa/round29/comparison.html` 包含本轮 452 组软件截图对照；文件未纳入发布源码。并排图、叠加图和误差数值用于定位差异，不代表通过像素验收。

本轮新增的提醒和私信场景可独立复现：

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round29/native" go test ./internal/desktop -run 'TestMainNotice|TestDMToast|TestDMMainSelectionCapture|TestDMMainFeedback' -count=1
NIGHTCORD_WEB_OUT=.qa/round29/web node scripts/capture-main-notices.mjs
NIGHTCORD_WEB_OUT=.qa/round29/web node scripts/capture-dm-toasts.mjs
NIGHTCORD_WEB_OUT=.qa/round29/web node scripts/capture-dm-selection.mjs
NIGHTCORD_WEB_OUT=.qa/round29/web node scripts/capture-dm-feedback.mjs
python3 scripts/compare-screenshots.py --root .qa/round29
```

这些脚本运行原样 main 组件，拦截外部请求并阻止 Service Worker；会话、姓名、消息和时间均为夹具。私信提醒脚本还用浏览器模拟时钟验证计时重置和关闭焦点。原生使用 UI 软件渲染、模拟手指／键盘和本机传输替身；未启动真实媒体／音频设备。

纯文本规则的预期值由固定 main 的真实函数生成，避免按桌面实现自证：

```sh
node scripts/generate-spacing-fixture.mjs
node scripts/generate-reply-preview-fixture.mjs
node scripts/generate-notice-preview-fixture.mjs
go test ./internal/desktop -run 'Test.*Spacing|Test.*Reply.*Oracle|TestMainNoticePreviewOracle' -count=1
```

查看器和头像捕获需要先生成本机 PNG：先运行 `TestImageViewerMainLayoutAndCapture` 或 `TestProfileAvatarMainCapture` 并设置 `NIGHTCORD_CAPTURE_DIR`，再运行相应 `capture-image-viewer.mjs`／`capture-profile-avatars.mjs`；输出的网页目录必须与原生目录同级。夹具图片不包含真实用户素材。

第 29 轮当时完整竞态使用 `-timeout=20m`；当前两版完整竞态一律使用 `-timeout=35m`。当时完整竞态覆盖到 `b29a6c0` 的 1,048 个测试及子用例，之后私信选中、错误布局和提醒刷新使用相应专项竞态及最终全量普通测试验证；不将中途停止的旧修订运行或默认超时记为通过。Windows 主程序与测试程序为交叉编译验证，不能替代 Windows／DPI／输入法或媒体设备验收。

参考校验以固定完整提交和干净源码为准；远端 `origin/main` 在 fetch 后前进不会改变基准，也不会阻止旧固定提交的复现。若要改用新基准，必须显式更新校验和核对报告，本轮没有这样做。

## 第 30 轮：最新 main、后台与本地媒体

第 30 轮参考更新为当时的 `main@b8d90c7055f7a7c58c3bb8e8db2ccec4869a0767`。上文 `336554a` 的第 29 轮命令／结果是历史记录；现有捕获与生成脚本现在验证新基准。

```sh
node scripts/generate-message-policy.mjs
node scripts/generate-spacing-fixture.mjs
node scripts/generate-reply-preview-fixture.mjs
node scripts/generate-notice-preview-fixture.mjs
gofmt -w internal/desktop/message_policy_emoji.go
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round30/web node scripts/capture-latest-main.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round30/native" go test ./internal/desktop -run 'TestLatest|TestBackgroundSettingsCapture|TestLocalMediaSettingsCapture' -count=1
python3 scripts/compare-screenshots.py --root .qa/round30
go test ./...
go test -race ./... -timeout=35m -count=1
go vet ./...
go build ./cmd/nightcord
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o .qa/round30/nightcord.exe ./cmd/nightcord
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o .qa/round30/desktop.test.exe ./internal/desktop
```

- `TestLatestSignedHistoryProtocol` 使用 loopback WebSocket 验证已登录握手与请求关联；不会连接生产账户。
- `TestBackground*` 使用窗口、托盘和系统通知替身，直接推进后台泵，验证无渲染仍能处理事件、关闭策略、退出清理、角标、通知点击和设置保存；不调用真实托盘／通知中心。
- `TestLocalMedia*` 使用临时目录与生成 PNG，覆盖按用户／服务器隔离、离线读取、原图查看、导入限制、完整性校验、删除、容量限制及迟到任务。自动资源缓存仅在应用运行入口启用，单测不会因选择表情而请求生产 CDN。
- 参考保护另用临时 checkout 检查 main 固定 SHA 可用、旧提交／dev 分支／被修改及未跟踪源码均拒绝；即便 dev 指向相同 SHA 也拒绝。
- 真实 Windows 托盘／Explorer、系统关机、实际通知权限与点击、生产账号、音频和媒体设备均未验收；交叉编译及替身回归不能替代这些验收。


## 第 31 轮：内置官方表情与贴纸（2026-12-01）

第 31 轮当时的网页基准为 `main@b8d90c7`；当前资源兼容性与脚本基准为 21b13ec。构建和发布脚本默认先离线校验已提交资源包；更新资源时显式指定 `-RefreshOfficialMedia`，或先运行下列刷新命令。刷新要求原有完整 SHA／main 分支／干净参考保护通过，不切换到 dev。发布不依赖运行时下载或用户已用过的缓存。

```sh
# 仅维护资源包时访问公开 CDN；不使用账号、Cookie 或授权头。
python3 scripts/bundle-official-media.py --refresh
# 被中断的下载可显式复用本机已完成的公开资源；正常 refresh 重新抓取。
python3 scripts/bundle-official-media.py --refresh --resume
# 普通离线构建只校验固定清单和每项内容哈希。
python3 scripts/bundle-official-media.py --check
go test ./internal/desktop -run '^TestOfficial|^TestPublicMediaCachePolicy|^TestLocalMedia' -count=1
go test -race -json ./... -timeout=35m -count=1
```

`TestOfficialBundleIntegrityAndCoverage` 完整检查两份目录覆盖、SHA256、全部 PNG 解码和去重体积；离线测试使用禁网 transport，验证全新无缓存的选择器、消息图片和原图查看，发送保留公共／私信／用户房的原始代码。未知资源回退只访问 loopback 夹具。内置包不承诺离线送达聊天消息：真实发送仍需聊天连接；这里验证的是内容生成及模拟发送。

之前 `verified-race.jsonl`（969 个通过事件）和 `closing-race-35m.jsonl`（停在约 402）均被 API 429 中断，没有最终包 PASS，均不计作完整竞态通过。本轮结果必须以最终代码重新运行的完整日志与退出码为准，见 PROGRESS 文末。托盘、系统通知、Windows 输入法／DPI 和真实媒体设备仍需实机验收。

本轮完整测试默认有 11 项显式跳过：5 项需另行启动 Miniflare 的集成夹具、4 项需显式启用的旧截图捕获、1 项缓存子进程入口、1 项真实 CDN 只读检查；不把跳过当作通过，也不启用真实 CDN 测试。普通软件截图、离线完整资源解码和本机协议夹具仍正常执行。

最终代码 `099c8bd`：普通全量 1,105 pass／11 skip／0 fail，包耗时 81.868s、命令总耗时 83.057s；完整竞态同样 1,105 pass／11 skip／0 fail、无数据竞态，包耗时 799.857s、命令总耗时 813.291s（13 分 33.291 秒），退出码 0。所有启动事件均有完成事件；原始日志 `.qa/round31/{full,race}.jsonl` 和 `validated-results.json`。Linux／Windows 主程序、Windows 测试交叉构建、`go vet` 通过。初次普通全量的旧引用表情测试把网络占位图当作绘制证据，已改为禁网验证内置原图与复制语义后重跑；失败记录 `first-full.jsonl` 保留，不计通过。


## 第 32 轮：embed／lite 双版本

两版分别执行全量普通测试及 `go test -race ./... -timeout=35m -count=1`，lite 增加 `-tags=lite`。专项测试包含 `TestOfficial*`、`TestQuotedEmoji*`、`TestStickerCatalog*`；默认 HTTP transport 限制为 loopback，真实 CDN 检查仍须显式启用，本轮没有启用。`python3 scripts/test-package.py` 使用临时虚构文件检查发布命名、哈希和 lite 源码归档不含官方 ZIP。

另在临时源码副本删除整个 `assets/official` 目录，验证 lite 的 Linux／Windows 构建及专项仍成功，默认完整版明确拒绝缺资源构建。两版构建／测试命令和限制见[构建版本说明](build-variants.md)，本轮原始结果位于 `.qa/round32`，最终数字见 PROGRESS；Windows PowerShell／完整 ZIP 启动与真实设备未在本 Linux 环境执行。

第 32 轮最终验证（`47a22b9`）：

| 版本／验证 | 通过／跳过／失败 | 包耗时 | 命令总耗时 |
| --- | --- | ---: | ---: |
| 完整版普通全量 | 1105／11／0 | 106.954s | 108.313s |
| 完整版完整竞态 | 1105／11／0 | 855.639s | 870.158s |
| 轻量版普通全量 | 1105／11／0 | 105.627s | 106.817s |
| 轻量版完整竞态 | 1105／11／0 | 834.741s | 848.492s |

两版完整竞态均使用 35 分钟超时，退出码 0、无数据竞态、所有启动用例均完成。Linux／Windows 主程序、Windows 测试交叉构建及两版 `go vet` 通过；lite 在整个官方资源目录不存在时仍构建和专项测试通过。Windows 主程序为完整版 95,327,744 字节、轻量版 36,342,272 字节，减少约 61.88%；详细产物、命令和未验收范围见构建版本说明与 PROGRESS。跳过项不计通过，也不把软件验证当作实机验收。


## 第 33 轮：main@acaddf5

当时参考为干净的 `acaddf56f8d8cea00ca96253a080f7d7258f2386`，之前 b8d90c7／336554a 结果为历史记录。新增 `node scripts/generate-help.mjs` 提取 9 主题／50 篇固定 main 帮助内容，`scripts/capture-help-main.mjs` 在拦截外部网络的浏览器夹具验证搜索与内部引用，并捕获 375／812／1200px 六组截图。原生 `TestLatestHelpTopicsSearchLinksAndReset` 和 `TestLatestReadingVisibilityPreservesSession` 验证新帮助交互与失焦／托盘恢复阅读；两版均执行。基准保护临时 checkout 验证正确 main 通过，dev（即使同 SHA）、旧 SHA、脏文件及未跟踪文件拒绝。

官方资源图片与来源时间不变，原始 `baseline=b8d90c7` 保留，另记 `verified_reference=acaddf5`。构建验证按已核查基准检查，同时继续校验目录覆盖、SHA256 和体积，不因换 UI 基准重新联网抓图片。最终验证命令仍是两版 `go test ./...` 与 `go test -race ./... -timeout=35m -count=1`，lite 额外 `-tags=lite`；详见 PROGRESS。

最终四组完整验证均基于代码提交 `1df3e7952401480c1db3ab21f1c143e18b2ab0e3`，使用 `-timeout=35m -count=1`，竞态加 `-race`、轻量版加 `-tags=lite`。以下只统计完整退出的运行：

| 版本／验证 | 通过／跳过／失败 | 包耗时 | 命令总耗时 |
| --- | --- | ---: | ---: |
| 完整版普通全量 | 1114／11／0 | 86.849s | 88.723s |
| 完整版完整竞态 | 1114／11／0 | 849.279s | 858.412s |
| 轻量版普通全量 | 1114／11／0 | 84.495s | 86.195s |
| 轻量版完整竞态 | 1114／11／0 | 826.163s | 827.444s |

两版退出码均为 0，所有 run 均完成，无数据竞态；之前 SIGTERM 中断和缓存污染失败不计通过。详细中断说明、跳过原因与实机／视觉缺口见 PROGRESS 第 33 轮。


## 第 34 轮：帮助、工具与长历史

本轮继续使用 acaddf5，没有变更网页快照或官方媒体资源。最终代码为 `7a3c3af`；阶段顺序、失败定位和每组两版竞态结果见 PROGRESS 第 34 轮。新增网页捕获使用真实 main 入口及本机虚构状态，拦截外网并禁用 Service Worker：

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round34/help-web node scripts/capture-help-main.mjs
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round34/tools-web node scripts/capture-tools.mjs
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round34/palettes-web node scripts/capture-tool-palettes.mjs
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round34/history-web node scripts/capture-history-main.mjs
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round34/fold-web node scripts/capture-fold-focus.mjs
node scripts/generate-fold-groups.mjs
```

系统 Chromium 路径按环境调整。`generate-fold-groups.mjs` 在隔离的 Node VM 运行固定 main 的原始函数，生成 8 组分组 oracle，不连接聊天服务。来源保护仍拒绝 dev、错误 SHA、脏文件和未跟踪文件；现有离线导出 136 个文件哈希及 128 个真实入口资源再次核对一致。

```sh
# 两版均执行；lite 在 go test 后添加 -tags=lite。捕获路径必须为绝对路径。
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round34/native" go test ./internal/desktop -run '^TestToolPaletteFocusAndStatus|^TestHelpInlineTypographyAndSelection|^TestLatestHelpTopicsSearchLinksAndReset|^TestPublicHistoryPreservesViewportAndEditing|^TestRepeatedFoldRetainsActiveMessage|^TestManagedRepeatedFoldRetainsFocusAndResetsRoom|^TestPublicHistoryCatchUpRetryKeepsDirection$' -count=1
go test ./internal/desktop -run '^TestMessageFrame|^TestMainInbox|^TestPublicHistory|^TestFold|^TestManagedFold' -count=1
go test ./internal/desktop -run '^$' -bench 'BenchmarkToolHistoryFrame|BenchmarkFoldHistoryArrival' -benchmem -count=1
```

回归使用真实点击、键盘、选择复制与滚轮，验证帮助代码／表格选择、引用留白、三主题颜色及状态播报；2,000 条收件箱边界、全部已读窗口和帧缓存作用域；重复／100／1,200 条补页、连续 12 页、输入选区、底部跟随；相似消息折叠保留正在操作的内容、用户房切换清理，以及修订时间戳／系统分类后的缓存失效。`TestPublicHistoryCatchUpRetryKeepsDirection` 通过本机 WebSocket 首次失败、点击重试、成功补齐，验证错误恢复后不丢 forward 游标、不改草稿或未读；对应网页脚本也验证 syncing 清除后的可点击状态。原生两版最终各 47 张截图逐文件 SHA256 完全一致；这只证明这些夹具的两版画面一致，不能代表和网页完全一致。

网页有 45 组对应场景（帮助 12、工具配色 24、补页 6、折叠 3），另有原生用户房折叠；工具既有多尺寸截图也刷新。折叠场景侧栏、日期与选择范围夹具有差别，不用整窗差分推断像素通过。原生帮助表格自然行高仍约 0.5px／行有差别，工具作者行 main 19.6px／当前 Linux MyGo 22px，四条结果累计约 8px；跨不可见消息选择、长时历史与 Windows／DPI／输入法仍未实机验收。

最终四组完整验证使用 `-timeout=35m -count=1`，两版分别隔离持久缓存、保留 Go 编译缓存；独立计时进程记录真实退出码。只有完整退出、所有 run 均有 pass／skip、包 PASS、零 fail／无竞态警告的运行才记通过，完整数值见 PROGRESS；早期 stage1／stage2 中止及夹具错误日志仍保留在 `.qa/round34`，不合并进最终结果。

修正前 `148b59a` 的四组完整通过记录单独保存在 `.qa/round34/before-retry/`；第八组修复补齐失败重试后，最终四组完整矩阵从 `7a3c3af` 重新运行，不混用前后结果。

最终四组完整验证统一基于代码提交 `7a3c3af7894ace9d068053c11298eeca18db692e`，使用 `-timeout=35m -count=1`，竞态另加 `-race`、lite 加 `-tags=lite`。计时包含命令启动／编译开销，测试包耗时单列；部分验证并行，不用来比较两版速度。

| 版本／验证 | 通过／跳过／失败 | 包耗时 | 命令总耗时 |
| --- | --- | ---: | ---: |
| 完整版普通全量 | 1157／11／0 | 112.283s | 122.500s |
| 完整版完整竞态 | 1157／11／0 | 959.256s | 968.151s |
| 轻量版普通全量 | 1157／11／0 | 113.341s | 122.524s |
| 轻量版完整竞态 | 1157／11／0 | 934.110s | 942.334s |


四组退出码均为 0、所有用例完成、零失败／无数据竞态；完整构建、实机边界及仓库收尾见 PROGRESS 第 34 轮。

## 第 35 轮：main@7883ba7 原图行为

`node scripts/generate-media-urls.mjs`、`generate-resource-urls.mjs`、`generate-image-download-names.mjs` 分别执行固定 main 的 URL、资源解析和文件名实现，生成 Go 对照夹具。`scripts/capture-image-originals.mjs` 通过真实 index 加载新版媒体组件，拦截一切外部请求，以本机 SVG 和不可解码 HEIC 字节捕获五宽度／四状态；原生 `TestImageOriginalLayoutAndCapture` 使用同一尺寸与图片。

`TestImageOriginal*`／`TestImageDownload*` 验证预览规格、解码完成后切换、失败与取消、私有清理、键盘／焦点、原文件单次 GET、响应文件名、HTTP 错误、重复请求、原子写入和交错修订。`TestResource*` 覆盖旧 UUID 身份和离线本地原图，不连接生产。真实保存窗口、HEIC 平台解码能力、Windows 设备与浏览器／原生自然字体差异没有因此视为通过；最终两版全量结果见 PROGRESS 本轮结尾。


## 第 38 轮：折叠窗口与响应式选择器

固定 main 的分组 oracle 包含 29 组原始输入与输出，公共／用户房同时核对分组编号、激活及摘要人数。性能基准包含 2,000／10,000 条历史、稀疏重复和单人密集消息。截图仍是本机软件验证。

```sh
node scripts/generate-fold-groups.mjs
go test ./internal/desktop -run 'TestMainFoldGroupOracle|TestManagedFold|TestRepeatedFold|TestMediaPickerResponsiveGrid|TestMainDMPicker' -count=1
go test ./internal/desktop -run '^$' -bench 'BenchmarkFoldHistoryArrival|BenchmarkFoldInactiveHistory' -benchmem -count=1
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round38/web NIGHTCORD_DM_PICKER_ONLY=1 node scripts/capture-dm.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round38/native" go test ./internal/desktop -run 'TestMediaPickerResponsiveGrid|TestMainDMPicker' -count=1
```

轻量版在 Go 命令中增加 `-tags=lite`。六个视口包括 520／521px 断点；点击第二行真实选项并核对草稿和输入焦点。浏览器使用 main 实际组件，在未启用减少动画时验证直接开合；外部图片请求被拦截，截图占位不作为图片像素一致证据。全量普通／竞态仍使用两版 `-timeout=35m -count=1`，结果见 PROGRESS。


## 第 39 轮：原生房间与资料卡链接

基准保持干净的 main@21b13ec。`TestNativeRoomLinksAndProtocolArguments` 通过实际消息链接／卡片点击及单实例参数入口检查原生分流、草稿和登录返回；`TestNativeLinksValidationAndServerIsolation` 覆盖域名、参数歧义与自建服务隔离。`TestNativeLinksGuardUnsavedRoom` 验证取消、放弃修改和退出账号清理。

```sh
# lite 版在 go test 后增加 -tags=lite。
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round39/native" go test ./internal/desktop -run 'TestNative.*Link|TestSharedProfileDestination|TestRoomDestination|TestFriends|TestWebLinks' -count=1
```

资料卡测试用 loopback HTTP 验证匿名查询、503 后实际按钮重试、缺失／错误目标响应、首次账号恢复、离开时取消以及已排队响应不重新弹出。既有房间目的地回归继续验证登录、邀请预览、明确确认加入与密钥不落盘。启动参数覆盖入口逻辑；Windows 真实第二进程 IPC、系统浏览器链接接管和实际账号未因此视为已验收。

本轮没有新增产品 WebView／HTML／JS；浏览器核对夹具只用于离线验证固定 main，输出在 `.qa/round39/web`。原生资料卡先经过好友查询页，网页直接打开资料弹层；不将这些截图描述为整窗像素相同。完整矩阵与构建以 PROGRESS 第 39 轮最终记录为准。


## 第 40 轮：保留原页面的资料分享弹层

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round40/web node scripts/capture-shared-profile.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round40/native" go test ./internal/desktop -run 'TestNative|TestSharedProfile|TestFriends|TestFriendProfile|TestProfile' -count=1
```

lite 版在 Go 命令后增加 `-tags=lite`。网页脚本加载固定 main 的真实入口和 `FriendsView`，拦截外网，核对匿名分享资料在原聊天弹出、查询目标清除、好友页保持隐藏以及关闭后不导航。原生覆盖三宽度与 360×240 矮窗、加载／错误／成功、503 后按钮重试、Escape 与关闭按钮、焦点返回、未保存房间表单、原页面／草稿／好友搜索保留；取消 HTTP、已排队响应、目标替换、换房／会话／服务器、退出和首次登录六状态有独立回归。公共资料 401 不会注销当前账号。

原生加载与错误弹层是可取消／可重试反馈，网页版查询阶段不出现同一弹层。成功资料截图可核对相同字段与按钮；背景内容、字体、徽标及模糊差异不视为像素一致。完整两版矩阵、构建和跳过项见 PROGRESS 第 40 轮。


## 第 41 轮：可见预览自动播放

实际 main 的图片／自定义贴纸使用预览 URL 的原生 img 动画；以下脚本在 360／760／1200px 拦截为本机夹具、连续截图确认换帧，并检查没有请求原文件：

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round41/web node scripts/capture-image-autoplay.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round41/native" go test ./internal/desktop -run 'TestAutoplay|TestInlineImage|TestImageSpoiler|TestCompressedPreview|TestManagedRich' -count=1
```

原生覆盖 GIF／APNG／WebP 的真实换帧、暂停／继续／停止、关闭查看器后恢复、离屏／卸载／切换页面释放、失焦时无需下一帧即可取消、四播放器上限、等待解码时取消、预览不冒充原图、用户房权限撤销与私有缓存。两版专项竞态与普通全量、构建结果见 PROGRESS 第 41 轮。本轮没有重新执行完整全量竞态，前轮结果不当作本轮结果。

截图仅证明软件渲染行为；原生图片仍保留额外播放控制条，行内富文本／私信贴纸仍静态，四播放器上限和后台／减少动画策略是桌面资源管理差异。Windows GPU、真实托盘／通知／IME／DPI 与生产附件没有新增实机验收。


## 第 42 轮：私信与图库整块贴纸

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round42/web node scripts/capture-image-autoplay.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round42/native-final" go test ./internal/desktop -run 'TestStickerAutoplay|TestAutoplay|TestImageViewer|TestImageOriginal' -count=1
```

lite 版加 `-tags=lite`。网页脚本加载实际 main 入口，拦截 CDN 为本机动态夹具，分别裁图验证图片、自定义贴纸、普通整块贴纸与私信独立贴纸自动换帧。原生使用 loopback HTTP 验证 GIF／APNG／WebP、120px 宽与 180px 高度限制、503 后实际按钮重试、查看器返回、后台／减少动画、隐藏／切换／退出及待加载取消；公共房转私信相同 URL 单独覆盖，私有文件不进入公共缓存。测试发现并修复关闭查看器后反复清理贴纸缓存的问题。

原生样本覆盖 360／760／1200px，软件截图的字体、时间区、头像和窗口控制差异不视为像素一致。官方包中目前全部为静态原图，动画夹具不加入发布资源；行内动态贴纸、真实 Windows GPU／托盘／通知／IME／DPI 继续待验证。完整普通测试、专项竞态与产物以 PROGRESS 本轮结果为准。


## 第 43 轮：文字中的动态贴纸

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round43/web node scripts/capture-image-autoplay.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round43/native" go test ./internal/desktop -run 'TestTextSticker|TestStickerAutoplay|TestAutoplay' -count=1
```

lite 版加 `-tags=lite`。新增回归检查公共／Markdown／用户房／私信行内 GIF／APNG／WebP 实际像素、播放中 Ctrl+A／Ctrl+C 保留原协议文本、查看器返回、公共／私有相同 URL、404 回退、退出取消下载、四播放器混用、长段落内离屏释放、减少动画／后台清理与 32 MiB 帧预算。尺寸覆盖 360、480、481、600、601、760、1200px。网页脚本额外验证实际 main 的公共／自定义／私信行内贴纸三宽度自然播放，不访问生产 CDN。

行内解码帧缩小至最长边 256px，以原生 RichText 位图绘制，布局不拆成独立视频控件；超过 300 帧／32 MiB RGBA 时保留静态首帧。完整测试结果见 PROGRESS 本轮，不将专项竞态描述为完整全量竞态。Windows 实机仍待验证。


## 第 44 轮：本地收藏更新

```sh
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round44/native" go test ./internal/desktop -run 'TestLocalMedia|TestResource|TestOfficial' -count=1
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round44/web node scripts/capture-image-autoplay.mjs
```

lite 在 Go 命令增加 `-tags=lite`。本机 HTTP 夹具验证 PNG 收藏更新成 GIF／APNG／WebP 后实际文字像素换帧、第二次更新释放旧播放器、动画更新回静态、离线原文件播放、503／损坏数据／索引写入失败后的保留和按钮重试。通过实际按钮删除／移动／取消，并验证换身份与旧任务晚于新任务返回；签名不同的资源和预览／原文件缓存有隔离回归。默认版另验证“恢复内置副本”只用原包字节；lite 不具备此入口。原生截图为 360／760／1200px 收藏管理，属于桌面扩展，不作为网页像素一致性证据。网页脚本另复核实际 main 三宽度消息自动播放。完整矩阵和限制见 PROGRESS 本轮。


## 第 45 轮：提醒触控与状态动效

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round45/web node scripts/check-notice-interactions.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round45/native" go test ./internal/desktop -run 'TestNoticeTouch|TestNoticeSwipe|TestNoticeMotion|TestNoticeEntrance|TestMainNotice' -count=1
```

lite 在 Go 命令增加 `-tags=lite`。网页脚本执行固定 main 实际入口，拦截外网，验证三宽度 × 八组滑动／取消／鼠标边界、兼容点击阻止、输入焦点及草稿，核对 CSS 过渡并保存卡片裁图。原生用 MyGo 的真实触点事件和按钮输入，额外覆盖多指、离卡片抬起、通知替换、弹层／抽屉／后台／换房、下一次手势恢复、过期按钮、正常点按与工具页锚点；像素采样检查悬停／按压中间态、取消恢复和减少动画，检查入场 180ms 终态与中途修改偏好。软件输入测试不能替代 Windows 触屏及 GPU 验收。最终两版全量、专项竞态与构建记录见 PROGRESS 第 45 轮。


## 第 46 轮：缩略图与 Linux

`node scripts/capture-thumbnail-autoplay.mjs` 运行固定 main 的 24 组选择器动画／插入／焦点对照；原生 `TestThumbnail` 覆盖三动画格式、三会话、离线收藏、更新、滚动释放、四播放器预算和私有下载取消。Linux 桌面探针、包校验与测试依赖见 [Linux 指南](linux.md)，使用隔离 D-Bus 与配置，不修改当前用户启动项。


## 第 47 轮：Linux 恢复与分发

`TestLinuxTrayWatcherRequiresLiveHost` 启动独立 dbus-daemon，检查真实 owner／属性读取、面板消失／恢复、无 Watcher、错误类型与查询失败。`TestDesktopIntegrationShortcut*` 验证同步授权答复、重试失败保留偏好，以及关闭／重试／退出后的过期回调。专项竞态包括后台、系统通知与凭据；不作为完整全量竞态。图形探针和包真实窗口入口见 [Linux 指南](linux.md)，最终矩阵及未覆盖边界见 PROGRESS 第 47 轮。


第 48 轮 Linux 通知新增 `TestLinuxNotice*` 私有 D-Bus 回归，纳入 Linux CI 专项竞态。`probe-linux-session.py` 通过 com.canonical.dbusmenu.Event 真正激活菜单，验证通知 desktop-entry、图片、静音、关闭和窗口恢复；`smoke-linux-package.py --desktop` 同时运行普通与登录标记入口。日志、截图和最终退出码汇总在 `.qa/round48/`，测试服务令牌不等于真实桌面授权。两版普通全量各 1,532 pass／11 skip，专项竞态各 53 pass，均零失败；本轮未运行完整全量竞态。


## 第 49 轮 Linux 托盘与窄窗口

`TestLinuxTrayDBusLifecycle` 使用真实私有 D-Bus 验证注册、面板掉线、拒绝／重试、Watcher 换 owner、图标激活及菜单完整查询／事件；`TestLinuxTrayPixmapAndSignals` 验证 32／64px、ARGB 顺序与透明度、更新信号；`TestLinuxTrayActivationTokenScope` 覆盖令牌发送方隔离、单次消费、过期与关闭。`TestWindowControlsAcrossRoutesAndDialogs` 覆盖 1200×780、760×780、360×780、320×540、320×320、760×320 的页面与弹层控制。两版共享测试，专项竞态不是完整全量竞态。

`probe-linux.sh` 在真实 GTK X11／Weston 窗口通过导出的 D-Bus 图标／菜单唤回，Watcher 更换连接后再次恢复；设置 `NIGHTCORD_PROBE_WIDTH=320` 验证窄窗，`GDK_SCALE=2` 验证物理尺寸翻倍。`smoke-linux-package.py --desktop` 同时验证宽窗正常启动和 320×320 登录入口、最小尺寸提示及关闭。


## 第 50 轮：AppImage 启动器

`TestLinuxLauncher` 覆盖原生按钮与 320／760／1200px 截图、Gio 实际执行的特殊字符路径与 URL／登录标记、移动后的更新、无效路径、第三方入口与符号链接保护、系统禁用自启、移除与 portal 身份。Gio 用例需要 `/usr/bin/python3` 和 `python3-gi`，缺失时明确跳过；Linux CI 已安装并执行。所有写入限制在测试临时 XDG 目录。

`smoke-linux-package.py --desktop` 额外将真实 AppImage 复制到中文／空格／百分号路径，经 runtime 运行菜单安装／移除并由 Gio 读取；继续核对两种包的普通窗口、320×320 登录入口、免 FUSE 渲染、主程序一致和源码资源变体。`probe-linux-portal.py` 现在检查 Registry 的应用身份，避免只验证快捷键事件而漏掉入口名称错误。

## 第 53 轮：语音输入设备

语音命令沿用上面的 `TestVoice|TestOpus` 与两版专项竞态。`TestVoiceInput*` 覆盖稳定身份／设备重排、失踪不回退、读取失败／迟到结果、窄窗触控、选择器分层 Escape、150ms 中间帧／减少动画和取消旧开启。`TestVoiceLocalPublishReceiveMuteLeave` 在真实本机 WebRTC／Opus 流中验证设备身份传递、等待采集启动时取消、设备失败与重新开启。`capture-voice.mjs` 增加实际 main 四宽度设备页、选择保留、切换静音、待开启取消和设备移除 oracle。平台限制及 API 来源见 [语音说明](voice.md)。


## 第 59 轮：音频余辉与磁带动效

`generate-audio-motion.mjs` 从固定干净 main 执行实际音频 renderer／Canvas 和音乐 CSS，生成 `testdata/audio-motion.json`；可设置 `NIGHTCORD_TEST_CHROMIUM` 指定本地 Chromium。夹具只注入合成分析值、假音频和确定性 RAF，不播放到设备、不访问外网。`TestAudioAfterglowBrowserOracle` 对照五种状态的真实 Canvas 像素，容许 5 个颜色单位的平台绘制差异。

`TestAudioAfterglowLifecycle` 在 1×／2× 验证暂停、减少动画、定位请求、无效采样及替换；`TestAudioReelPlaybackClock` 验证四秒周期、暂停复位、跳转及替换；`TestAudioTransportFeedback` 在 320／760 DIP 验证快退／快进的实际动作、150ms 高亮和到期。上述用例属于现有 `TestAudio` 专项竞态范围；`BenchmarkAudioAfterglow` 仅测软件绘制，不是设备帧率。


## 第 60 轮：附件拖放与粘贴

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round60/web node scripts/capture-attachment-input.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/round60/native" go test ./internal/desktop -run 'TestAttachment|TestUpload' -count=1
go test -race ./internal/desktop -run 'TestAttachment|TestUpload|TestBackground|TestSystemNot' -count=1
```

lite 加 `-tags=lite`。MyGo 实际 Ctrl+V、菜单和 DropFiles 事件覆盖首文件、PNG、Unicode 选区、文本／URL、表示优先级、读取失败、忙碌与页面／弹层隔离。TLS 夹具校验 PNG 文件名／类型／尺寸和上传原字节，逐阶段取消并核对临时目录释放；失败后改剪贴板再点击重试，仍上传原快照。三宽度软件画面与 CSS 五时间点对照，减少动画保持静态；不代表 Windows Explorer、Linux 桌面剪贴板或生产网络实机验收。


## 上传消息与音乐信息（第 61 轮）

```sh
node scripts/generate-upload-messages.mjs
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/upload-messages/web node scripts/capture-upload-messages.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/upload-messages/native" go test ./internal/desktop -run 'TestUpload|TestAttachment' -count=1
go test -race ./internal/desktop -run 'TestUpload|TestAttachment|TestBackground|TestSystemNot' -count=1
```

lite 添加 `-tags=lite`。45 组 oracle 直接运行 main 的消息生成器及实际注入的编码器，覆盖服务端优先级、编码预算、整数／小数舍入和标题回退；另在 Chromium 读取本地一秒 WAV 元数据后渲染真实 main 卡片。所有外部网络均拦截，不发声。原生回归包含真实 WAV／MP3、损坏／超限／取消／游标隔离，TLS 校验原始文件名和字节，并走真实草稿插入／复制和窄窗音乐卡。加号的无损编码单独验证，明确不复制 main 的加号转空格问题。


## 上传占位与编辑保持（第 62 轮）

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/round62/web node scripts/capture-upload-placeholders.mjs
go test ./internal/desktop -run 'TestUpload|TestAttachment' -count=1
go test -tags=lite ./internal/desktop -run 'TestUpload|TestAttachment' -count=1
```

浏览器直接执行干净 main 的 UploadView，上传服务与最终附件代码使用固定替身，禁止外部网络；两宽度覆盖前后编辑、当前选区、删除占位、失败及跨房迟到结果。原生使用本机 TLS 三阶段上传及 MyGo 键盘操作，验证当前选区复制、取消恢复、重复／删除占位、UTF-16 预算、磁盘草稿排除临时文本和身份隔离。`NIGHTCORD_CAPTURE_DIR` 用绝对路径可生成原生截图；进度 UI、字体及安全兜底差异详见媒体说明。
