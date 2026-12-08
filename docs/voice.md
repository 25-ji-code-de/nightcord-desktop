# 原生语音

语音使用 Go／Pion WebRTC 与 Opus，Windows 输入／语音输出沿用 WinMM。默认 embed 与 `-tags=lite` 使用同一实现，不运行浏览器媒体组件。语音协议、成员音量及总输出的原有回归继续保留。

## 接收缓冲与丢包

第 54 轮对照 main 的 `voice-manager.js`：网页将远端轨道交给浏览器音频管线；原生端新增独立的 RTP 播放缓冲。每条轨道初始等待 40ms，按 48kHz 时间戳安排播放、重排短暂乱序、丢弃重复和已错过截止时间的包，支持序号／时间戳回绕。按 libopus 报告的实际时长处理 2.5–120ms 音频包，不把所有浏览器来包当作固定 20ms。

第 55 轮接入 Opus 带内前向纠错（FEC）。已播放包与缓冲中下一包的 RTP 序号恰好缺一个、且整个缺口尚未播放时，按时间戳差计算缺失时长（最多 120ms），使用下一包的冗余语音恢复；下一包保留在队列，随后正常播放。只使用原有 40ms 缓冲内已经到达的包，不额外等待。变长包、序号与时间戳回绕使用同一路径。

无冗余数据时 libopus 自动使用 PLC；损坏 FEC 解码失败也回退 PLC。连续多包丢失、连续序号的 DTX 时间戳间隔、迟到或已补偿部分缺口继续使用 PLC，不猜测各丢包的时长或回放已播音频。恢复音频不更新说话指示。SDP 继续声明 `useinbandfec=1`；本轮只补接收解码，不调整本地编码器的冗余发送设置。

缺失或无法解码的帧使用 Opus PLC。连续无包最多补偿 120ms，随后等待新语音；补偿音频不点亮说话指示。重排窗口为 240ms，网络入口与重排队列分别最多 96 包，每包最多 8KiB；PCM 等待队列为两帧。发生时间戳大幅前移或播放线程落后超过 120ms 时，丢弃积压、重新缓冲并重建解码状态。设备消费变慢时优先保留较新的 PCM；设备内部缓冲的时长另计，不能把 40ms 当作端到端延迟承诺。

离开通话、切换接收连接或播放失败会取消调度，并设置当前轨道读取截止时间，释放没有后续来包的 ReadRTP。读取线程、截止时间回调与播放器均收尾后结束该轨道。每个成员仍独立应用音量，总输出、后台通话与麦克风选择沿用既有流程。

实现依据 [Opus 解码接口](https://opus-codec.org/docs/opus_api-1.5/group__opus__decoder.html)与 [RFC 7587](https://www.rfc-editor.org/rfc/rfc7587.html)。这是固定延迟缓冲、单包 FEC 与 PLC；自适应延迟、连续多包丢失的 FEC、发送端 FEC 配置／丢包反馈、时钟漂移补偿、回声消除和降噪尚未实现，也不等同浏览器完整音频管线。

FEC 回归使用 `scripts/generate-opus-fec.py` 通过官方 libopus 生成的合成语音，固定包保存在 `testdata/opus-fec.json`。独立调用 C 解码接口逐帧核对恢复及后续音频，并确认含冗余语音的样本与纯 PLC 输出不同；覆盖无 FEC／CELT、10／20／40／60ms 包变化、损坏包回退、静默、迟到、重启和 SDP 声明。测试不依赖在线音频或真实麦克风，Windows 使用相同夹具。

新增测试使用确定性时钟检查乱序、重复、迟到、回绕、可变时长、长静默、积压与恢复；真实 libopus 逐帧对比重排／缺包后的 PCM。另用本机真实 Pion 连接验证播放器失败后、对端仍保持连接且不继续发送时，读取仍能退出。两版使用相同实现；这些软件测试不替代 Windows 设备听感和真实网络验收。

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
