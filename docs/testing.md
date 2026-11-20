# 测试与视觉对照

## 常规检查

先按[开发指南](development.md)构建 Opus。以下命令均在仓库根目录运行：

```powershell
./scripts/go.ps1 fmt ./...
./scripts/go.ps1 vet ./...
./scripts/go.ps1 test ./...
./scripts/go.ps1 test -race ./...
python scripts/check-source.py
```

测试覆盖原生交互、任务状态、消息解析、缓存、OAuth、DPAPI、WebSocket、上传、AI SSE 和语音传输。网络协议使用本机服务，音频使用生成的 PCM，不采集实体麦克风或向公共房间发消息。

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

## 网页对照

需要 Node.js、独立安装的 Playwright，以及完整上游网页检出。默认寻找相邻 `../nightcord`，也可用 `NIGHTCORD_WEB_SOURCE` 指定其他位置；不借用上游的 node_modules。

```powershell
npm ci --prefix scripts
npx --prefix scripts playwright install chromium
$env:NIGHTCORD_WEB_SOURCE = (Resolve-Path ../nightcord).Path
node scripts/capture-web.mjs
node scripts/capture-media.mjs
$env:NIGHTCORD_SNAPSHOTS = Join-Path (Get-Location) '.qa/native'
./scripts/go.ps1 test -run 'Test.*ReferenceSnapshots' ./internal/desktop
Remove-Item Env:NIGHTCORD_SNAPSHOTS
python scripts/compare-screenshots.py
```

普通网页截图拦截外网请求；媒体脚本仅下载公开贴纸和表情作为夹具，不发送聊天消息。若需系统 Chrome，可设置 `NIGHTCORD_BROWSER_CHANNEL=chrome`。`NIGHTCORD_WEB_SCALE` 和 `NIGHTCORD_WEB_OUT` 控制普通网页截图缩放与输出位置。

`.qa/comparison.html` 提供并排与叠加对照。150% DPI 的真实窗口比较使用网页缩放 `1.5` 和输出 `.qa/web-150`，再运行 `python scripts/compare-window.py`。软件截图、真实窗口和线上功能是不同验证范围，不能将某一组截图通过视为完整 1:1。
