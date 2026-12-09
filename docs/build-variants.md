# 完整版与轻量版

两版共用原生 UI、聊天／私信／用户房协议、通知、已读和本地媒体库。网页基准仍是 `main@21b13ec`，差别仅在官方媒体资源的交付方式。

| | 完整版（默认 embed） | 轻量版（lite） |
| --- | --- | --- |
| 官方图片与贴纸目录 | 随二进制内置，优先直接读取 | 不编入二进制，走原联网与缓存路径 |
| 首次离线使用 | 已收录的表情、贴纸可选择和显示 | 没有官方内置图片或贴纸目录；已缓存／用户导入资源仍可使用 |
| 表情名称与 Unicode 映射 | 保留 | 保留小型名称元数据，因此仍可插入原表情代码 |
| 新官方资源 | 包中缺失的图片回退联网；目录需随包更新 | 目录联网获取、24 小时缓存、失败可用旧缓存 |
| 适用场景 | 网络受限、需要首次离线预览 | 下载体积优先、可连接官方 CDN |
| Windows 主程序 | `nightcord-desktop.exe` | `nightcord-desktop-lite.exe` |
| Windows 发布包 | `nightcord-windows-amd64.zip` | `nightcord-windows-amd64-lite.zip` |

离线选择／预览不表示消息能离线送达；两版发送给其他人都仍需聊天服务连接，发送的表情／贴纸代码和远程 URL 语义不变。轻量版离线且无缓存时可显示 Unicode／原文或加载失败状态，不会凭空得到官方图片。任意附件、自定义贴纸与未收录资源的联网规则保持原样。手动导入本地媒体库为独立功能，两版均保留。

## 构建与打包

不传标签仍是完整版；不需要 `-tags=embed`。轻量版使用 `-tags=lite`，对应文件没有任何官方资源 `go:embed` 指令，整个 `internal/desktop/assets/official/` 目录缺失时也能构建。查询内置图片返回未命中，查询内置目录返回不存在，随后进入共用的网络／缓存逻辑。

```sh
# Linux 或当前目标平台，直接 Go 构建
# 完整版需要仓库内已有的固定资源包。
python3 scripts/bundle-official-media.py --check
go build -o build/nightcord-desktop ./cmd/nightcord

# 轻量版不抓取、不校验，也不要求存在官方资源包。
go build -tags=lite -o build/nightcord-desktop-lite ./cmd/nightcord

# Windows 交叉构建（不含 Windows 图标生成、Opus DLL 打包）
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o build/nightcord-desktop.exe ./cmd/nightcord
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags=lite -o build/nightcord-desktop-lite.exe ./cmd/nightcord
```

Windows 完整发布流程包含图标、Opus、源码、许可证和包校验：

```powershell
# 默认完整版；可选 -RefreshOfficialMedia 显式更新固定官方资源。
./scripts/build.ps1
./scripts/release.ps1

# 轻量版；不执行官方资源抓取／校验。
./scripts/build.ps1 -Lite
./scripts/release.ps1 -Lite
```

`-Lite` 与 `-RefreshOfficialMedia` 不能同时使用，避免误以为轻量版会携带新抓取的图片。完整版刷新继续要求干净的 `main@21b13ec` 参考目录，拒绝 dev／错误 SHA。普通完整版构建只校验已提交资源，不强制联网刷新。

Python 打包／包校验／源码重建脚本均接受 `--lite`；通常由上述 PowerShell 流程调用。轻量版对应源码归档 `nightcord-desktop-source-lite.zip` 不带大型官方 `media.zip`，保留清单和来源；可直接以 `-Lite` 重建。要从这份轻量源码构建完整版，须先按固定参考重新抓取官方资源。默认完整版源码归档保留图片包，仍可离线重建。两版输出名称不同，不互相覆盖。

CI 使用 embed／lite 两个独立任务，分别构建、测试、打包和验证源码重建。发布脚本的输出保持默认名称兼容，轻量版追加 `-lite`。

## 验证与体积

```sh
python3 scripts/test-package.py
go test ./internal/desktop -run '^TestOfficial|^TestQuotedEmoji|^TestStickerCatalog' -count=1
go test -tags=lite ./internal/desktop -run '^TestOfficial|^TestQuotedEmoji|^TestStickerCatalog' -count=1
go test ./... -timeout=35m -count=1
go test -tags=lite ./... -timeout=35m -count=1
go test -race ./... -timeout=35m -count=1
go test -tags=lite -race ./... -timeout=35m -count=1
```

完整版检查完整哈希覆盖与图片解码、禁网选择器和原图；轻量版检查无内置资源的安全返回、无缓存断网失败、本机 HTTP 目录／图片加载、消息协议不变及目录缓存。测试默认禁止公共 HTTP 请求，不连接生产账号。包布局测试使用临时虚构主程序／编解码器文件，只校验名称、哈希与源码归档，不执行这些文件。

当前 Linux 环境验证两版主程序、Windows 主程序与 Windows 测试程序交叉编译；Windows PowerShell 发布及 ZIP 启动验收交由对应 CI／实机，不能以交叉编译替代。托盘、真实系统通知、Windows 输入法／DPI 和媒体设备仍待实机验收。具体产物字节数、完整竞态耗时及剩余视觉／长历史差距见 [PROGRESS.md](../PROGRESS.md) 第 34 轮和[核对报告](latest-web-audit.md)。


第 34 轮 `7a3c3af` 使用 Go 1.27.4、amd64、`CGO_ENABLED=0` 直接构建，未使用 `-s -w`；字节数不含 Opus DLL、源码或 ZIP 打包开销：

| 平台／版本 | 实际字节数 | MiB |
| --- | ---: | ---: |
| `nightcord-desktop-linux` | 94,404,709 | 90.03 |
| `nightcord-desktop.exe` | 95,729,664 | 91.29 |
| `nightcord-desktop-lite-linux` | 35,415,906 | 33.78 |
| `nightcord-desktop-lite.exe` | 36,742,144 | 35.04 |

Windows 轻量版减少 58,987,520 字节，约 61.62%；Linux 减少 58,988,803 字节，约 62.49%。完整图片包保持不变，此差值来自编译时排除官方图片、目录与 manifest。构建指令和 SHA256 保存在 `.qa/round34/build-results.json`，前轮体积保留于 PROGRESS 历史记录。

UI 基准已更新至 `main@21b13ec`；官方图片仍保持原抓取来源，manifest 另外记录新基准兼容核查。两版构建方式不变。


第 38 轮 `1da14c7` 使用相同 Go 1.27.4／amd64／CGO_ENABLED=0 构建参数，两版主程序及 Windows 测试程序交叉构建完成；主程序复制到忽略的 `build/`，该目录另有本轮 SHA256 清单。官方内置资源未修改。

| 平台／版本 | 字节数 | MiB |
| --- | ---: | ---: |
| `nightcord-desktop-linux` | 94,611,335 | 90.23 |
| `nightcord-desktop.exe` | 95,945,216 | 91.50 |
| `nightcord-desktop-lite-linux` | 35,622,548 | 33.97 |
| `nightcord-desktop-lite.exe` | 36,956,672 | 35.24 |

这些是主程序，未在本 Linux 环境生成含 Opus DLL 的 Windows 便携 ZIP，也未执行 Windows 实机启动。


第 39 轮 `e60559c` 沿用同一 Go 版本和构建参数；四目标主程序、Windows 两版测试程序及两版 vet 完成。当前 `build/` 保存本轮主程序与 `SHA256SUMS-round39.txt`，不包含完整便携 ZIP：

| 平台／版本 | 字节数 | MiB |
| --- | ---: | ---: |
| `nightcord-desktop-linux` | 94,620,675 | 90.24 |
| `nightcord-desktop.exe` | 95,949,824 | 91.50 |
| `nightcord-desktop-lite-linux` | 35,627,880 | 33.98 |
| `nightcord-desktop-lite.exe` | 36,962,304 | 35.25 |

完整图片包未改；Windows lite 主程序小约 61.48%。完整测试结果见 PROGRESS 第 39 轮。


第 40 轮 `f861c63` 使用 Go 1.27.4、amd64、`CGO_ENABLED=0` 直接构建；两版 vet、四目标主程序和 Windows 两版测试程序交叉编译完成。当前 `build/` 中主程序对应本轮，附 `SHA256SUMS-round40.txt`：

| 平台／版本 | 字节数 | MiB |
| --- | ---: | ---: |
| `nightcord-desktop-linux` | 94,623,474 | 90.24 |
| `nightcord-desktop.exe` | 95,955,968 | 91.51 |
| `nightcord-desktop-lite-linux` | 35,636,559 | 33.99 |
| `nightcord-desktop-lite.exe` | 36,964,864 | 35.25 |

官方内置图片包和资源交付规则未改；Windows lite 主程序小约 61.48%。完整验证结果见 PROGRESS 第 40 轮；未在 Linux 中执行 Windows 实机或完整便携 ZIP 验收。


第 41 轮（预览自动播放）四目标主程序：

| 目标 | embed | lite |
| --- | ---: | ---: |
| Linux amd64 | 94,639,735 字节 | 35,650,300 字节 |
| Windows amd64 | 95,973,376 字节 | 36,985,344 字节 |

产物保存在 `build/`，哈希清单为 `SHA256SUMS-round41.txt`；默认官方媒体 ZIP 原字节未改，Windows lite 减少约 61.46%。两版普通全量各 1,392 pass／11 skip／0 fail；媒体／后台专项竞态、两版 vet 和 Windows 测试程序交叉构建通过，本轮未重新运行完整全量竞态。不是包含 Opus DLL 的 Windows 便携 ZIP，也没有新增 Windows 实机验收。


第 42 轮最终产品代码 `375013b` 使用同一工具链构建（随后 `33fc149` 仅修正异步失败测试，产品代码未变）：

| 目标 | embed | lite |
| --- | ---: | ---: |
| Linux amd64 | 94,640,773 字节 | 35,650,258 字节 |
| Windows amd64 | 95,969,792 字节 | 36,982,784 字节 |

四个主程序保存在 `build/`，附 `SHA256SUMS-round42.txt`。两版 Windows 测试程序交叉编译和 go vet 通过，官方媒体包保持原字节；没有生成带 Opus DLL 的便携 ZIP。验证最终结果见 PROGRESS 第 42 轮。


第 43 轮产品代码 `e264ea5`（原生行内贴纸播放与响应式尺寸）四目标主程序：

| 目标 | embed | lite |
| --- | ---: | ---: |
| linux amd64 | 94,814,314 字节 | 35,826,655 字节 |
| windows amd64 | 96,142,848 字节 | 37,165,568 字节 |

产物已校验复制到 `build/`，附 `SHA256SUMS-round43.txt`；沿用 Go 1.27.4／amd64／CGO_ENABLED=0。两版 Windows 测试程序交叉编译、go vet 和 go mod verify 通过。官方资源包保持原字节。测试矩阵见 PROGRESS 第 43 轮；没有生成含 Opus DLL 的便携 ZIP，也没有新增 Windows 实机验收。


第 44 轮产品代码 `32365d6` 修复本地收藏更新、动态 WebP 收藏与离线原图播放。Go 1.27.4／amd64／CGO_ENABLED=0 四目标主程序：

| 目标 | embed | lite |
| --- | ---: | ---: |
| Linux amd64 | 94,834,004 字节 | 35,845,289 字节 |
| Windows amd64 | 96,164,864 字节 | 37,179,904 字节 |

产物已校验复制到 `build/`，附 `SHA256SUMS-round44.txt`。两版 Windows 测试程序交叉编译及 go vet 通过。官方媒体包保持原字节，默认版恢复收藏副本优先读内置图；lite 保留显式联网更新。未生成含 Opus DLL 的便携 ZIP，Windows 实机边界不变，最终测试与推送状态见 PROGRESS 第 44 轮。


第 45 轮构建对应 `e264f7c`，两版共享新的提醒触控／状态动效与工具页锚点修复；官方资源仍是 3,244 URL／3,240 原图，未替换资源包。已生成并校验复制到 `build/`：

| 目标 | 字节 | MiB |
| --- | ---: | ---: |
| Linux embed | 94,857,082 | 90.46 |
| Linux lite | 35,864,799 | 34.20 |
| Windows embed | 96,186,368 | 91.73 |
| Windows lite | 37,199,872 | 35.48 |

SHA256 在 `build/SHA256SUMS-round45.txt`，详细构建命令与源提交在 `.qa/round45/build-results.json`。两版 go vet、Windows 测试程序交叉编译、资源离线校验和包布局测试通过。以上为主程序构建，不含 Opus DLL 的完整便携发布包；最终测试计数见 PROGRESS 第 45 轮。

## Linux 安装包（第 46 轮）

两版均可用 `python3 scripts/package-linux.py`（lite 加 `--lite`）生成 deb 与源码；传入固定 runtime 与 SHA256 可同时构建 AppImage。包共享原生桌面能力与应用 ID，互斥安装，保留配置。构建命令、宿主库需求、包校验和体积限制见 [Linux 指南](linux.md)。完整包额外包含对应源码，因此发布包大小不等同主程序大小。

第 46 轮功能提交 `9882391` 的 Linux 主程序 embed 81.10 MiB／lite 24.85 MiB；deb 121.15／10.43 MiB，AppImage 124.08／13.17 MiB。安装包含对应源码 ZIP 与许可证，默认源码也保留官方图片原包。最终两版解包运行、AppImage 免 FUSE 启动和 lite 源码独立重建通过；输出与 SHA256 在 `dist/`。


第 48 轮两版 Linux deb／AppImage 均由干净的 `edea16d` 构建，实际包入口及无托盘自启入口通过。embed 主程序 85,479,687 B、deb 127,282,420 B、AppImage 130,411,000 B；lite 分别为 26,497,287 B、11,149,010 B、14,096,888 B。对应源码和许可随包交付，lite 源码无官方 media.zip 的独立构建／离线截图通过。Windows 两版主程序交叉构建通过，完整便携 ZIP 与实机未新增验收。详细结果见 PROGRESS 第 48 轮。


第 49 轮 Linux embed／lite deb 与 AppImage 从干净产品提交 `d38418f` 构建，源码与 SHA256 清单随 dist 提供。两版安装包均实跑普通窗口及 320×320 自启入口、离线渲染和免 FUSE 运行；lite 源码不含官方图片 ZIP，可独立构建。体积与验证范围见 PROGRESS 第 49 轮。Windows 两版主程序完成交叉构建，完整 Windows 便携包及实机不在此轮验收范围。


第 50 轮从干净 `94cfd1c` 构建两版 Linux deb／AppImage，均包含原生 AppImage 菜单／自启路径与统一 portal 身份。普通入口、320×320 登录入口、特殊字符 AppImage 路径、免 FUSE 渲染通过；lite 源码 ZIP 无官方图片包独立重建通过。两版普通全量各 1,609 pass／11 skip，Linux 桌面专项竞态各 66 pass，均零失败。完整体积、校验和位置和实机边界见 PROGRESS 第 50 轮。


第 51 轮 `8c6e3f7` 的两版 Windows 主程序和 Linux deb／AppImage 已重新构建，包内 source 对应此提交、dirty=false；两版安装入口 smoke 和 lite 独立源码重建通过。默认版继续保留 3,244 URL／3,240 张官方原图，lite 编译时排除原图 ZIP。体积、SHA256 与完整验证范围见 PROGRESS 第 51 轮；未发布 GitHub Release。


第 52 轮 `2e3a9d1` 的两版 Linux deb／AppImage 与 Windows 主程序已重建；原生成员音量和 200% 总输出共用相同实现。Linux 包 source 对应此提交、dirty=false，实际包入口／免 FUSE／窄窗登录入口验证及 lite 无官方图片包的独立源码重建通过。默认资源仍为 3,244 URL／3,240 原图，官方 ZIP 原字节保留。产物在 build／dist，体积及校验和见 PROGRESS 第 52 轮；Windows 完整便携 ZIP 与实体音频未新增验收。


第 53 轮产品 `6b1a841` 的两版 Linux deb／AppImage 与 Windows 主程序已重建；两版共用原生输入设备页／Windows 设备选择，默认官方媒体保持原包、lite 编译时排除大图片 ZIP。Linux 包来源为该提交且 dirty=false，实际入口／免 FUSE／特殊路径／320×320 登录入口与 lite 独立源码重建通过。体积、SHA256、测试矩阵和实机边界见 PROGRESS 第 53 轮。


第 56 轮产品为 `7d92530`，默认 embed／lite 共用新增 Linux 原生 libpulse 语音，官方图片包原字节保留。两版 Linux deb／AppImage、独立源码包及 Windows 主程序已构建；lite 源码在无官方 media.zip 的独立目录重建并渲染通过。完整测试、产物尺寸和实际窗口验证见 PROGRESS 第 56 轮，SHA256 位于 build／dist；Windows 产物为交叉构建主程序，不包含完整 Opus 便携包或实机验收。


第 57 轮产品 `6d82273` 的 embed／lite 共用 Linux 原生音频附件；默认仍内置 3,244 URL／3,240 原图，lite 排除官方媒体 ZIP。两版 Linux deb／AppImage、源码 ZIP 和 Windows 主程序已从干净提交构建；实际包入口及 lite 无 Git／无官方图片包的独立重建通过。两版全量各 1,880 pass／11 skip／0 fail，专项竞态各 145 pass。体积与 SHA256 见 PROGRESS 第 57 轮和 build／dist；不是 Windows 完整便携包或实体音频验收。


第 58 轮原生 PCM 波形／频谱共用实现，最终构建来源为干净 `7724c5c`：Linux embed／lite 主程序为 89,555,207／30,576,903 B，Windows 为 96,939,008／37,951,488 B。两版 deb、AppImage 和源码 ZIP 已生成并核对来源，lite 源码脱离仓库及官方 media.zip 后重建／渲染通过；校验和为 `build/SHA256SUMS-round58.txt`。两版全量各 1,898 pass／11 skip、专项竞态各 79 pass；完整验证边界见 PROGRESS 第 58 轮。


第 59 轮两版共用原生波形余辉与磁带动效，最终产品为干净 `93c286e`。Linux embed／lite 主程序 89,567,495／30,593,287 B，Windows 主程序 96,961,024／37,974,528 B；两版 deb、AppImage、对应源码 ZIP 均已构建并通过实际入口验证，lite 源码无官方图片包独立重建通过。官方原图包保持原字节。两版全量各 1,912 pass／11 skip、专项竞态各 93 pass；体积、SHA256 及失败重跑记录见 PROGRESS 第 59 轮。


第 61 轮产品为干净 `407221f`，embed／lite 共用原生附件消息预算与 WAV／MP3 时长探测。Linux 主程序 89,600,263／30,626,055 B，Windows 主程序 86,637,568／27,659,264 B；两版 Linux deb／AppImage 和源码 ZIP 已生成并通过实际入口验证，lite 源码在无 Git／无官方媒体 ZIP 的临时目录独立重建及渲染通过。官方原图 ZIP 保持不变。两版全量各 1,964 pass／11 skip，专项竞态各 99 pass；产物来源、完整大小与验收边界见 PROGRESS 第 61 轮，校验和在 `build/SHA256SUMS-round61.txt`。


第 62 轮产品 `aa53467`（Go 1.27.4／amd64／CGO_ENABLED=0，`-trimpath -ldflags='-s -w'`）已生成两版产物：

| 产物 | embed | lite |
| --- | ---: | ---: |
| Linux 主程序 | 89,612,551 B | 30,630,151 B |
| Windows 主程序 | 86,646,272 B | 27,667,968 B |
| deb | 128,606,458 B | 12,479,844 B |
| AppImage | 132,053,496 B | 15,743,480 B |
| 源码 ZIP | 60,301,348 B | 2,249,212 B |

两版原生上传占位与编辑保持一致，官方资源原字节未变；四主程序来源为干净产品提交，Linux 两版包入口和 lite 独立源码重建通过。校验和见 `build/SHA256SUMS-round62.txt` 与 `dist/SHA256SUMS-linux{,-lite}.txt`。Windows 未生成含 Opus DLL 的完整便携 ZIP，实机和其他保留差距见 PROGRESS 第 62 轮。
