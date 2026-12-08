# Linux 桌面与发布

Linux amd64 为开发预览，与 Windows 共用 MyGo 原生 UI 和线上 main@21b13ec 基准。聊天、贴纸、媒体与设置不使用 WebView；Linux 的外链和默认 OAuth 授权使用系统浏览器，官方房间／资料链接仍直接进入原生页面。没有全平台像素一致或真实生产账户验收声明。

## 安装与运行

Ubuntu 24.04 / Debian 的 GTK 3 环境：

```sh
sudo apt install ./dist/nightcord-desktop_0.1.0_amd64.deb
nightcord-desktop
# 固定离线演示
nightcord-desktop -demo
# 有托盘宿主才隐藏，否则保留可见窗口
nightcord-desktop -background
```

lite 包名是 `nightcord-desktop-lite_0.1.0_amd64.deb`。两版安装同一个 `nightcord-desktop` 命令与 desktop ID，互斥安装并复用配置。默认 embed 包内置全部既有官方资源；lite 不包含官方图片包。

AppImage 依赖宿主 GTK 3、GL/EGL、Opus、Ayatana AppIndicator 和 libsecret。它没有打包 glibc、显卡驱动、字体或浏览器，不是任意 Linux 发行版的零依赖静态程序。Ubuntu 可先安装：

```sh
sudo apt install libgtk-3-0t64 libgl1 libegl1 libopus0 libayatana-appindicator3-1 libsecret-1-0 gnome-keyring fonts-noto-cjk fonts-noto-color-emoji
chmod +x dist/nightcord-desktop-0.1.0-x86_64.AppImage
./dist/nightcord-desktop-0.1.0-x86_64.AppImage
# FUSE 不可用的容器／系统
./dist/nightcord-desktop-0.1.0-x86_64.AppImage --appimage-extract-and-run
```

将 AppImage 放在固定位置后开启自启／系统浏览器登录。MyGo 注册持久路径时使用 `APPIMAGE`，不保存临时挂载路径。Wayland 快捷键 portal 要求已安装的 desktop entry，优先使用 deb；仅运行 AppImage 不会自动往用户应用目录安装启动器。

## 桌面行为

- 托盘永久导出“显示主窗口／暂停通知一小时或恢复／退出”。支持 Activate 的宿主可直接显隐，旧 AppIndicator 或 GNOME 的单击行为由面板决定，常驻菜单始终有恢复入口。原生托盘提供 64px 重采样图标与 Go Bold 矢量未读角标，供 200% 面板显示；保留在线／离线／免打扰颜色。
- 默认关闭窗口即退出。开启后台选项后，只有 `org.kde.StatusNotifierWatcher` 的 `IsStatusNotifierHostRegistered` 为 true 才隐藏；没有托盘扩展的 GNOME 保留安全退出行为。宿主消失后约两秒恢复窗口；Watcher 仍在但面板退出同样会恢复，重连后可再次隐藏。旧 XEmbed-only 面板尚未接入可见性检测，因此采取保守不隐藏策略。
- “应用与推送通知”设置提供登录自启与可选 `Ctrl+Shift+Space` 全局唤回。自启由 XDG autostart 管理；系统启动时尝试进托盘，无宿主则显示窗口。用户主动开启后才注册快捷键，退出时注销。X11 使用系统快捷键，Wayland 使用 GlobalShortcuts portal；拒绝／未分配会显示状态，系统更换绑定后显示实际按键；拒绝或未绑定时可直接“重试快捷键授权”，旧授权与按键回调在关闭／重试后失效。
- 桌面通知经 Freedesktop D-Bus 发送，附启动器身份、64px 图标和中文打开操作，禁止系统额外发声，避免与应用声音偏好冲突。支持服务提供的 Wayland 激活令牌，在 UI 线程同步恢复窗口；服务重启、通知关闭和取消后旧事件不再导航，旧 ID 不用于新服务。内容继续匿名脱敏；关闭、换账号和权限撤销时取消。仅运行并连接时收消息，完全退出后无远程推送。
- Linux OAuth 凭据以 AES-256-GCM 密文保存在配置旁；随机密钥保存在 Secret Service 的 `net.de5.nightcord.desktop / oauth-file-key-v1`。支持 GNOME Keyring／兼容 Secret Service 的 KWallet 等；缺失或锁定时不退回明文。加密、改密与刷新采用文件锁防止多进程覆盖。

## X11、Wayland、字体与 DPI

保持 GTK 的后端、IME 和缩放选择，不强制 X11，也不修改用户的字体设置。可用 `GDK_BACKEND=x11`／`wayland` 定位问题；`GDK_SCALE=2` 可核查 X11 整数高 DPI；Wayland 以 compositor 输出缩放为准，探针会同步设置 Weston `--scale=2` 并断言截图为 1520×1080。字体沿用网页族顺序与已有 Arial 后备；deb 推荐 Noto CJK、彩色 emoji，AppImage 使用系统 fontconfig。未通过拉伸位图或强裁剪行框掩盖字体差异。

本机 Xvfb 与 Weston headless 的 760×540 DIP 窗口分别产生 760×540 和 1520×1080 PNG，已检查中日文、输入框和窗口控制。Weston 无输入 seat 的警告、退出时 GTK scale-factor 警告保存在日志；没有作为 GPU 或输入法实测证据。真实 GNOME／KDE、分数缩放、跨显示器 DPI、IME 候选窗、Wayland portal 同意／重绑定与实际音频设备仍待验收。

## 构建与验证

```sh
# 只生成 deb 与对应源码
python3 scripts/package-linux.py
python3 scripts/package-linux.py --lite
# AppImage 固定官方 runtime，要求 SHA256 一致；脚本不隐式联网取 runtime
mkdir -p .tools/appimage
curl -fL https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64 -o .tools/appimage/runtime-x86_64
python3 scripts/package-linux.py --runtime .tools/appimage/runtime-x86_64 --runtime-sha256 2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d
python3 scripts/smoke-linux-package.py
```

同样加 `--lite` 构建／校验轻量包。源 ZIP、模块许可和构建记录随包交付，SHA256 清单在 `dist/`。AppImage runtime 来源为 [20251108 官方发布](https://github.com/AppImage/type2-runtime/releases/tag/20251108)，许可随源码保存于 `licenses/AppImage-type2-runtime-LICENSE.txt`。依赖宿主库的包不会混入本机凭据、缓存或工具链。

```sh
go test -c -o /tmp/nightcord-linux.test ./internal/desktop
scripts/probe-linux.sh /tmp/nightcord-linux.test x11
GDK_SCALE=2 scripts/probe-linux.sh /tmp/nightcord-linux.test x11
scripts/probe-linux.sh /tmp/nightcord-linux.test wayland
```

探针使用临时配置、数据目录、D-Bus、钥匙串与通知／托盘宿主夹具，验证真实 GTK 窗口、XDG 自启创建和移除、Secret Service 加解密、X11 按键唤回、D-Bus 导出菜单／通知图像／动作、隐藏恢复与宿主退出恢复。它不会向生产账号发消息，也不会改现有登录自启配置。工具依赖见 `.github/workflows/linux.yml`；流水线覆盖 embed/lite 两版构建、测试和打包。


## 第 47 轮追加验证

隔离 D-Bus 覆盖 Watcher 存在而面板缺失、面板掉线／恢复、Watcher 退出、错误属性类型与失败返回。Xvfb／Weston 原生探针覆盖 100%／200%；新增测试 GlobalShortcuts portal 通过真实 D-Bus 验证拒绝、重试、改键、激活与会话关闭。测试服务不具备真实桌面授权 UI 或有效 compositor activation token，不能替代 GNOME／KDE 实机。

```sh
NIGHTCORD_PROBE_MODE=watcher-only scripts/probe-linux.sh .qa/linux.test x11
NIGHTCORD_PROBE_MODE=no-panel scripts/probe-linux.sh .qa/linux.test x11
NIGHTCORD_PROBE_PORTAL=1 GDK_SCALE=2 scripts/probe-linux.sh .qa/linux.test wayland
python3 scripts/smoke-linux-package.py --desktop
python3 scripts/smoke-linux-package.py --lite --desktop
```

`--desktop` 另需 `xvfb`、`xauth`、`xdotool`、`x11-utils` 与 `dbus-run-session`，实际启动两种包的离线演示窗口，核对窗口身份并点击原生关闭按钮。源码 ZIP 可解压后执行相同 package-linux.py；缺少 Git 元数据时 build.json 的 source／dirty 为 null，不把未知来源标成干净提交。Linux 包不再推荐安装 WebKit，外链与默认 OAuth 继续使用系统浏览器。

协议依据：[StatusNotifierWatcher 属性](https://wiki.freedesktop.org/Specifications/StatusNotifierItem/StatusNotifierWatcher/)、[GlobalShortcuts 请求与绑定回调](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.GlobalShortcuts.html)。


## 第 48 轮追加验证

通知按 [Freedesktop 通知协议](https://specifications.freedesktop.org/notification/latest/protocol.html) 的 ActivationToken／ActionInvoked 顺序处理；desktop-entry 和 RGBA 图片遵循[标准 hints](https://specifications.freedesktop.org/notification/latest/hints.html)。私有总线回归覆盖重复操作、伪造来源、错误 ID、取消时排队激活、服务重启与 ID 复用、已关闭通知和缺少服务。系统通知仍使用 main 的匿名文案，用户的通知与声音偏好继续生效。

原生会话探针通过真实 D-Bus 菜单事件恢复托盘窗口，接收带令牌通知后恢复隐藏窗口；令牌是测试数据，实际 GNOME／KDE 的前台激活授权仍需实机。包 smoke 的 `--desktop` 现在同时测试普通启动和系统登录标记入口，验证没有托盘时窗口可见且关闭能退出。详细最终结果见 PROGRESS 第 48 轮。
