# 开发指南

## 环境

当前提供 Windows x64 与 Linux amd64 开发预览。Linux 构建、运行依赖和桌面验证见 [Linux 指南](linux.md)。Go 最低版本由根目录 `go.mod` 指定；MyGo 自身要求 Go 1.27.3，项目使用 1.27.4。Python 依赖锁定在 `scripts/requirements.txt`。Go 依赖由 `go.mod` / `go.sum` 管理。

构建 Opus 与图标需要 MinGW GCC、windres、objdump、CMake、Ninja 和 Git。默认从 PATH 查找 GCC，也可传入 `-CompilerBin` 指定工具链目录。不依赖某个开发者的绝对路径。

```powershell
python -m pip install -r scripts/requirements.txt
./scripts/go.ps1 mod download
./scripts/build.ps1
./build/nightcord-desktop.exe -demo
```

`scripts/go.ps1` 优先使用可选的 `.tools/go`，否则使用 PATH 中的 Go；工作目录始终为仓库根目录。直接调用 `go` 也可以。

## 构建与资源

`scripts/build.ps1` 生成图标，检出固定提交的 Opus 1.5.2 并构建 DLL，再构建 `./cmd/nightcord`。生成文件不提交到 Git。

```powershell
python scripts/build-icon.py
./scripts/build-opus.ps1
./scripts/go.ps1 build -o build/nightcord-desktop.exe ./cmd/nightcord
```

应用入口只有 `desktop.Run()` 调用，主实现位于 `internal/desktop`。资源与使用它们的 Go 包相邻，便于 `go:embed`；Windows `.syso` 位于 `cmd/nightcord`，由 Go 链接进最终 EXE。生成脚本使用原始 PNG，因此全新检出也能构建图标。

语音加载 EXE 旁的 `opus.dll`。开发运行和包测试可使用当前模块根目录下的 `build/opus.dll`。测试不依赖发行目录中的旧二进制。

## 打包

```powershell
./scripts/go.ps1 vet ./...
./scripts/go.ps1 test -race ./...
./scripts/release.ps1
```

发行脚本构建并运行测试，按明确的源码文件集合生成独立源码 ZIP 和便携 ZIP，收集 Go 模块、Opus 与编译器运行库许可，生成 SHA256 清单，并在临时目录验证图标、原生截图和 Opus 编解码。工具链版本写入清单。不要与正在使用 `build/opus.dll` 的测试同时执行打包。

源码包不含 EXE、DLL、`.syso`、缓存、凭据或个人配置；包含重建所需的脚本、图标原图和许可。`scripts/smoke-source.py` 可从独立源码包解压重建，验证没有依赖工作目录的隐藏文件。

## 仓库地址

项目地址为 <https://github.com/25-ji-code-de/nightcord-desktop>，模块路径与之相同。若发布到其他仓库，修改 `go.mod` 的 module 行和 `cmd/nightcord/main.go` 的导入路径，再运行 `go mod tidy` 和测试。

## 上游对照

网页源码在独立的 Nightcord 检出中读取；本仓库只保留应用需要的资源及其许可。同步脚本与截图脚本共用固定 SHA，拒绝 dev／旧提交／跟踪及未跟踪改动；复制实际 index 的本地 JS／CSS 依赖和来源元数据。同步脚本可将对照源码与逐文件 SHA256 保存到忽略的 `.qa/reference/nightcord`，它不参与构建和打包。实际网页截图需要完整 Nightcord，见[测试说明](testing.md)。

```powershell
python scripts/sync-reference.py --source .qa/web-main
$env:NIGHTCORD_WEB_SOURCE = (Resolve-Path .qa/web-main).Path
node scripts/sync-emoji-catalog.mjs
```

参考源必须为干净的线上 `main@21b13ec` 独立检出，脚本会拒绝 dev 或其他提交。同步操作会更新参考快照和提取的 SVG／表情元数据，应与来源变更一并审查。开发历史和旧验证结论见 [development-history.md](development-history.md)。
