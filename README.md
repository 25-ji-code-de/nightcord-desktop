# Nightcord Desktop

<div align="center">

![License](https://img.shields.io/badge/license-AGPL--3.0--only-884499?style=flat-square)
![Platform](https://img.shields.io/badge/platform-Windows_Linux_x64-884499?style=flat-square)
![Go](https://img.shields.io/badge/Go-1.27.4-884499?style=flat-square)
[![CI](https://img.shields.io/github/actions/workflow/status/25-ji-code-de/nightcord-desktop/ci.yml?branch=main&style=flat-square&label=CI&color=884499)](https://github.com/25-ji-code-de/nightcord-desktop/actions/workflows/ci.yml)

</div>

使用 Go + [MyGo](https://github.com/egoist/mygo) 实现的 Nightcord 原生桌面客户端，参考 [Nightcord 网页版](https://github.com/25-ji-code-de/nightcord) 的布局、图标和交互。

Native Windows and Linux client for Nightcord, built with Go and MyGo.

**当前为开发预览，尚未达到完整 1:1。** 当前以线上 `main@21b13ec` 为界面基准，提供公共聊天、房间大厅与用户房、任务、表情／贴纸、SEKAI Pass 登录和基础语音；动态媒体、部分动效、语音质量及生产功能验证仍在推进，见[路线图](docs/roadmap.md)与[本轮进度](PROGRESS.md)。

提供默认**完整版**与 **lite 轻量版**：完整版内置官方图片和贴纸目录，首次离线可用；轻量版使用联网／缓存路径，体积更小，两版 UI 与发送协议相同。轻量构建使用 `go build -tags=lite` 或 `./scripts/build.ps1 -Lite`，产物带 `-lite` 后缀。适用场景、打包命令和验证范围见[构建版本说明](docs/build-variants.md)。

Linux amd64 已提供 `.deb`／AppImage 构建、托盘、后台、自启、全局唤回、通知、系统钥匙串和原生语音设备支持；安装与验证范围见 [Linux 指南](docs/linux.md)。Linux 默认使用系统浏览器完成授权和打开外链。

## 🚀 快速开始

支持 Windows x64。发布后可从 [Releases](https://github.com/25-ji-code-de/nightcord-desktop/releases) 获取便携包；解压后运行 `nightcord-desktop.exe`，将 `opus.dll` 保留在同一目录。内置登录和网页浏览需要 [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。

- 设置包含外观、声音与免打扰、消息提醒、成员动态分类；支持原版提示音、应用内提醒、公共房成员关注。
- 主聊天和工具界面使用 Go 原生控件，窗口右上角圆点控制最小化、最大化和关闭。默认关闭即退出；“应用与推送通知”中可改为后台运行，从原生托盘恢复或退出。后台保留聊天、私信与已加入语音，暂停图片动画和附件音频。
- 托盘显示在线／离线／免打扰和未读角标；左键显隐，右键菜单提供恢复、暂停通知与退出。系统通知仍需自行启用，点击通知直达对应会话；退出应用后不能收到推送。
- 最新 main 的长消息／密集表情／字符画和相似消息折叠、已登录公共历史分页及重连补齐已接入。
- 公共房消息支持悬停或键盘回复、点击用户名查看资料；引用定位以短暂高亮提示，窄窗口按网页版调整头像、字号和输入栏。
- 成员栏按线上 main 显示频道、移动端在线、语音及离线成员，离线头像使用半灰度与透明度；欢迎与系统提示直接显示在聊天中。
- 私信入口按线上 main 的运行时模式启用：on 可发送、read-only 可浏览、off 才显示禁用占位；支持会话／请求筛选、未读数、后台提醒、隐藏／拒收与消息同步。房间大厅、用户房及连接管理保持可用，没有消息／动态页签。见[基准核对报告](docs/latest-web-audit.md)。
- 语C公共频道支持四个默认角色及本地自定义角色，消息保留真实转发者资料，角色名不能冒充 AI 或系统。
- 公共房记住阅读位置，提供返回旧锚点、新消息数量和跳到最新消息；窄窗设置先展示分类列表，返回与 Escape 分层关闭。
- 大厅支持游客公开目录、官方频道和我的房间；用户房提供显示规则确认、独立任务、搜索和收件箱，详情见[账号与房间](docs/account-features.md)。
- 支持访客和 SEKAI Pass。授权采用 PKCE 与应用协议回调，不监听固定 TCP 端口；凭据由 Windows DPAPI 加密保存并在启动时恢复。
- 默认服务下，聊天中的 Nightcord 房间／邀请和资料卡链接直接打开原生页面；也可将完整链接作为启动参数传入已有窗口。其他网页链接在独立内置浏览器打开，可切换到系统浏览器。默认完整版的官方表情与贴纸目录和图片随二进制内置，首次离线即可选择和显示；未收录的新资源才回退联网。轻量版不内置官方资源，使用原联网与缓存路径。另有按用户与服务器隔离的本地媒体库，可离线使用已有代码、导入图片、分组、更新和删除。导入图片只有明确上传后才分享给其他人，见[本地数据](docs/data-storage.md)。
- 公共房和用户房图片、自定义整块贴纸支持可见时自动播放 GIF／APNG／WebP（最多四个），查看器支持首帧预览、原尺寸、旋转和缩放，遵循系统减少动画设置。详见[媒体与附件](docs/media-uploads.md)。
- WAV／MP3 附件提供独立音频卡片：播放、暂停、重播、进度定位与取消下载。Windows 使用 WASAPI，Linux 使用 PulseAudio／ALSA；实体设备验收仍待进行。
- 语音使用 Pion WebRTC、Windows WinMM／Linux libpulse 和 Opus，加入后默认关闭麦克风；标题栏提供状态、人数和快捷麦克风，面板显示实际音频活动与本人标记，支持取消接通、通话计时、恢复原收听音量与键盘焦点往返。
- 文本格式弹层随输入栏宽度收缩，支持矮窗口键盘滚动、分层 Escape 和返回入口焦点；错误提交定位到对应字段，TrueColor 提供说明，触控偏好扩大操作目标；选项箭头及悬停反馈遵循减少动画设置。
- 格式表单的单行字段按当前字体保持稳定高度，输入中日文、emoji 或输入法预编辑时不再推移相邻字段；长网址继续横向滚动并保持光标可见。
- 公共消息输入栏随草稿增高至 140 DIP，继续输入时滚动保持光标可见；聚焦时突出整个输入栏，窄窗口或粗指针偏好使用 44 DIP 操作按钮，按压与悬停反馈遵循减少动画设置。
- 搜索／收件箱按 50 条分页显示，加载更多后定位新增结果；预览去除 Markdown 格式标记，筛选栏随宽度换行；工具页支持内侧键盘焦点框，筛选／房间变化回到顶部，新消息保持阅读位置。收件箱按 main 保留最近 2,000 条提醒，全部已读使用相同窗口。帮助页采用 main 的 9 个主题／50 篇文章，支持搜索、内部引用、表格和文字选择。
- 公共消息、搜索／收件箱按本地日期显示今天、昨天、星期或月日，凌晨补充 24–29 时读数；午夜自动更新日期标签，兼容已有聊天记录。

```powershell
./build/nightcord-desktop.exe
# 使用固定数据预览，不连接聊天室
./build/nightcord-desktop.exe -demo
./build/nightcord-desktop.exe -demo -panel tasks
```

窗口默认为 1200×780，最小 320×320。可用 `-server`、`-room` 指定服务与房间，用 `-palette indigo` / `-palette plum-orchid`、`-square` 调整外观。登录和回调细节见[账号说明](docs/authentication.md)，保存位置见[本地数据](docs/data-storage.md)。

## 🔧 从源码构建

需要 Go 1.27.4 或更新的兼容版本、Python 3、Git、CMake、Ninja 和 MinGW GCC（含 windres），相关命令需在 PATH 中。

```powershell
python -m pip install -r scripts/requirements.txt
./scripts/build.ps1
./scripts/go.ps1 test ./...
# 生成 EXE、Opus DLL、对应源码、许可及校验清单
./scripts/release.ps1
```

构建输出在 `build/`；便携包在 `dist/nightcord-windows-amd64.zip`，独立源码包在 `dist/nightcord-desktop-source.zip`。主程序使用 `CGO_ENABLED=0` 构建，完整测试和 Opus 构建需要 C 编译器。`scripts/go.ps1` 是可选工具包装，从仓库根目录执行 Go 命令；也可直接使用系统 Go。

更多构建选项、工具链说明和发布步骤见[开发指南](docs/development.md)。

## 📁 项目结构

```text
cmd/nightcord/          程序入口与生成的 Windows 图标资源
internal/desktop/      原生 UI、业务逻辑、协议、测试及嵌入资源
docs/                  开发、测试、账号、数据和路线图
scripts/               构建、打包、校验和截图工具
licenses/              第三方资源和编解码器许可
.github/               CI、Issue 和 PR 模板
```

`build/`、`dist/`、`.tools/`、`.qa/` 是忽略的本地输出或缓存，不进入仓库。Go 模块为 `github.com/25-ji-code-de/nightcord-desktop`。

## 📚 文档

- [开发指南](docs/development.md) · [测试与视觉对照](docs/testing.md) · [字体度量差距](docs/font-metrics.md)
- [登录与网页浏览](docs/authentication.md) · [本地数据](docs/data-storage.md)
- [媒体与附件](docs/media-uploads.md) · [任务台](docs/tasks.md) · [路线图](docs/roadmap.md)

## 🌐 SEKAI 生态

本项目是 [25時、コードで。](https://github.com/25-ji-code-de) 的 SEKAI 生态应用。

| 项目 | 与桌面端的关系 |
| --- | --- |
| [Nightcord](https://github.com/25-ji-code-de/nightcord) | 网页版、协议与界面对照 |
| [SEKAI Pass](https://github.com/25-ji-code-de/sekai-pass) | 统一身份与授权 |
| [Gateway](https://github.com/25-ji-code-de/gateway) | 生态 API |
| [Nako](https://github.com/25-ji-code-de/nako) | AI 对话服务 |
| [SEKAI Design](https://github.com/25-ji-code-de/sekai-design) | 设计语言与视觉约定 |

更多项目见[组织主页](https://github.com/25-ji-code-de)，生态文档见 [docs.nightcord.de5.net](https://docs.nightcord.de5.net)。

## 🤝 贡献

欢迎提交问题和改进。请先阅读[贡献指南](CONTRIBUTING.md)与[行为准则](CODE_OF_CONDUCT.md)，提交信息使用 Conventional Commits。CI 在 Windows 上执行格式、静态检查、测试、构建和便携包检查。

## 🔒 安全

漏洞请通过 GitHub Security Advisories 私下报告，具体渠道与所需信息见[安全政策](SECURITY.md)。普通问题使用 [Issues](https://github.com/25-ji-code-de/nightcord-desktop/issues)。

## 📄 许可证与致谢

本项目采用 [GNU AGPL-3.0-only](LICENSE)，沿用 Nightcord 派生代码及资源的许可。上游版权和修改说明见 [NOTICE](NOTICE)，第三方许可见 [THIRD_PARTY.md](THIRD_PARTY.md)。发行包包含对应源码和依赖许可。

感谢 Nightcord、MyGo、Pion、Opus 和资源作者。部分通过网络展示的贴纸等素材来自 *Project SEKAI: Colorful Stage!*，相关权利归 SEGA、Colorful Palette Inc.、Crypton Future Media, INC. 等权利人所有；本项目与其无关联。

---

<div align="center">

Made with 💜 by the [25-ji-code-de](https://github.com/25-ji-code-de) team

**25時、コードで。** — Coding at 25 o'clock

</div>
