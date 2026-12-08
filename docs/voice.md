# 原生语音

语音使用 Go／Pion WebRTC 与 Opus，Windows 输入／语音输出沿用 WinMM。默认 embed 与 `-tags=lite` 使用同一实现，不运行浏览器媒体组件。语音协议、成员音量及总输出的原有回归继续保留。

## 输入设备

“设备与音量”打开原生输入设备页。Windows 提供系统默认麦克风和当前输入设备，选择后会关闭麦克风，包括仍在启动的采集；需要点击“开启麦克风”才使用新设备。此行为对应 `main@21b13ec` 的 `voice-ui.js` change 事件与 `voice-manager.js`。选择不影响接收、总音量或其他成员音量，关闭面板保留选择，退出应用后恢复系统默认。

设备列表异步读取，打开页面和“刷新设备”更新列表。读取失败保留旧列表，可重试；关闭或返回后忽略迟到结果。失踪的已选设备标记为不可用，开启时返回错误，要求重新选择；这是原生与网页自动回到默认设备的区别。Windows 默认输入设备继续由系统决定。

选择使用系统接口标识；开启前重新枚举以解析当前 WinMM 编号，避免保存旧编号后因设备重排选择别的麦克风。同名设备仍按不同接口标识绑定。设备列表读取不会开启采集。系统调用结束后再次检查取消；取消中的采集不再编码、发送新的 PCM。旧开启命令有代次检查，不能在更新的关闭命令后重新启用输入。

实现依据 Microsoft 的 [设备接口名说明](https://learn.microsoft.com/en-us/windows-hardware/drivers/audio/obtaining-a-device-interface-name)、[waveInMessage](https://learn.microsoft.com/en-us/windows/win32/api/mmeapi/nf-mmeapi-waveinmessage)、[WAVEINCAPSW 布局](https://learn.microsoft.com/en-us/windows/win32/api/mmeapi/ns-mmeapi-waveincapsw) 和 [Windows SDK mmddk.h](https://github.com/microsoft/win32metadata/blob/main/generation/WinSDK/RecompiledIdlHeaders/um/mmddk.h)。接口长度以字节计，使用 UTF-16；`DRV_QUERYDEVICEINTERFACE = 0x80c`，`DRV_QUERYDEVICEINTERFACESIZE = 0x80d`。驱动枚举失败会显示重试，不伪造列表。

## 布局与验证

设备页沿用 main 壳体，顶部返回、44 DIP 选择器、窄窗 16px 字号、重新开启提示和 150ms 淡入；减少动画直接完成。键盘进入聚焦选择器，Escape 依次关闭下拉框、返回通话、关闭面板；返回恢复入口焦点。320×320 窗口可滚动到控件。鼠标进入也聚焦选择器，网页则聚焦标题。

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/voice/web node scripts/capture-voice.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/voice/native" go test ./internal/desktop -run 'TestVoice|TestOpus' -count=1
go test -race ./internal/desktop -run 'TestVoice|TestOpus|TestBackground|TestSystemNot' -count=1
```

lite 添加 `-tags=lite`。UI 测试使用虚构设备名；协议测试使用本机真实 WebRTC／Opus 与生成 PCM，验证选择传递、取消待打开输入、输入失败、重新开启及停止。设备身份测试覆盖编号重排、同名、失踪、枚举失败；Windows 构建还检查 WAVEINCAPSW 的 ABI 布局。

Linux 设备页明确显示当前不支持，仍可构建和验证协议。Windows 实体设备、拔插瞬间的驱动行为、采音／听感、回声消除／降噪、GPU／DPI 与生产通话仍需实机验收。交叉编译不代表这些场景已通过。
