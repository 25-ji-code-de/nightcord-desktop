# 原生语音

语音使用 Go／Pion WebRTC 与 Opus，Windows 输入／语音输出沿用 WinMM，Linux 通过系统 libpulse 接入 PulseAudio／PipeWire-Pulse。默认 embed 与 `-tags=lite` 使用同一实现，不运行浏览器媒体组件。语音协议、成员音量及总输出的原有回归继续保留。

## Linux 输入与播放（第 56 轮）

Linux 设备页现在提供系统默认麦克风和音频服务返回的真实输入设备，排除用于回放监听的 monitor。设备以服务的 source 名称标识，不保存可能重排的数字编号；显示名可重复。切换设备仍按 main 关闭麦克风，由用户手动重新开启，刷新／失败重试、关闭后丢弃迟到列表和 150ms 入场使用共用原生界面。

通过 purego 动态加载宿主 `libpulse.so.0`，不启动外部录音程序，也不主动启动音频服务。每条流由单独工作线程驱动非阻塞事件循环；连接和流建立各最多等待五秒，枚举总时限为五秒，取消时释放流、连接和循环。缺少库、音频服务不可用、连接失败和设备移除会返回错误，可重新开启。指定输入禁止服务自动移动到其他设备；系统默认输入遵循桌面声音设置。

采集为 48kHz 单声道 S16LE，将服务提供的碎片组合成 20ms 帧，空洞补零；播放为 48kHz 双声道，按可写空间分段提交，仅在设备缓冲满时等待，避免 2.5ms 短包被固定轮询间隔拖慢，使用已有成员／总输出增益及饱和处理。服务端请求 40ms 播放目标、20ms 采集碎片、200ms 缓冲上限，实际设备延迟由服务和硬件决定。结束通话立即断开并丢弃设备队列；没有声称这是端到端延迟。原有 Opus、接收抖动缓冲、FEC／PLC 与后台通话复用。

实现依据 PulseAudio 的 [异步 API](https://www.freedesktop.org/software/pulseaudio/doxygen/async.html)、[主循环](https://www.freedesktop.org/software/pulseaudio/doxygen/mainloop_8h.html)、[音频流](https://www.freedesktop.org/software/pulseaudio/doxygen/stream_8h.html) 与 [设备查询](https://www.freedesktop.org/software/pulseaudio/doxygen/introspect_8h.html)。PipeWire-Pulse 通过相同服务协议接入；本轮实测的是独立 PulseAudio 服务，未执行 PipeWire 实机验收。

`TestLinuxVoice*` 启动临时 Unix socket 上的真实 PulseAudio，使用 null sink／remap source 和生成的 PCM，验证枚举、移除、默认／指定输入、0／50／100／200% 输出、饱和、空闲取消、未完成握手取消、服务中断、消费者失败和资源释放。测试不会打开宿主麦克风或扬声器；需要 `pulseaudio`／`pactl`，缺少时明确跳过，Linux CI 配置为安装工具并执行。UI／Pion 本地流程沿用共用回归。真实 Linux 麦克风、扬声器听感、设备拔插、PipeWire 和生产通话仍待实机；回声消除、降噪、自动增益与时钟漂移补偿仍未实现。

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

“设备与音量”打开原生输入设备页。Windows／Linux 提供系统默认麦克风和当前输入设备，选择后会关闭麦克风，包括仍在启动的采集；需要点击“开启麦克风”才使用新设备。此行为对应 `main@21b13ec` 的 `voice-ui.js` change 事件与 `voice-manager.js`。选择不影响接收、总音量或其他成员音量，关闭面板保留选择，退出应用后恢复系统默认。

设备列表异步读取，打开页面和“刷新设备”更新列表。读取失败保留旧列表，可重试；关闭或返回后忽略迟到结果。失踪的已选设备标记为不可用，开启时返回错误，要求重新选择；这是原生与网页自动回到默认设备的区别。Windows 默认输入设备继续由系统决定。

Windows 选择使用系统接口标识；开启前重新枚举以解析当前 WinMM 编号，避免保存旧编号后因设备重排选择别的麦克风。同名设备仍按不同接口标识绑定。设备列表读取不会开启采集。系统调用结束后再次检查取消；取消中的采集不再编码、发送新的 PCM。旧开启命令有代次检查，不能在更新的关闭命令后重新启用输入。

实现依据 Microsoft 的 [设备接口名说明](https://learn.microsoft.com/en-us/windows-hardware/drivers/audio/obtaining-a-device-interface-name)、[waveInMessage](https://learn.microsoft.com/en-us/windows/win32/api/mmeapi/nf-mmeapi-waveinmessage)、[WAVEINCAPSW 布局](https://learn.microsoft.com/en-us/windows/win32/api/mmeapi/ns-mmeapi-waveincapsw) 和 [Windows SDK mmddk.h](https://github.com/microsoft/win32metadata/blob/main/generation/WinSDK/RecompiledIdlHeaders/um/mmddk.h)。接口长度以字节计，使用 UTF-16；`DRV_QUERYDEVICEINTERFACE = 0x80c`，`DRV_QUERYDEVICEINTERFACESIZE = 0x80d`。驱动枚举失败会显示重试，不伪造列表。

## 布局与验证

设备页沿用 main 壳体，顶部返回、44 DIP 选择器、窄窗 16px 字号、重新开启提示和 150ms 淡入；减少动画直接完成。键盘进入聚焦选择器，Escape 依次关闭下拉框、返回通话、关闭面板；返回恢复入口焦点。320×320 窗口可滚动到控件。鼠标进入也聚焦选择器，网页则聚焦标题。

```sh
NIGHTCORD_TEST_CHROMIUM=/usr/bin/chromium NIGHTCORD_WEB_OUT=.qa/voice/web node scripts/capture-voice.mjs
NIGHTCORD_CAPTURE_DIR="$PWD/.qa/voice/native" go test ./internal/desktop -run 'TestVoice|TestOpus' -count=1
go test -race ./internal/desktop -run 'TestVoice|TestOpus|TestBackground|TestSystemNot' -count=1
```

lite 添加 `-tags=lite`。UI 测试使用虚构设备名；协议测试使用本机真实 WebRTC／Opus 与生成 PCM，验证选择传递、取消待打开输入、输入失败、重新开启及停止。设备身份测试覆盖编号重排、同名、失踪、枚举失败；Windows 构建还检查 WAVEINCAPSW 的 ABI 布局。

Linux 设备页已在第 56 轮接入，平台边界见上文。Windows 实体设备、拔插瞬间的驱动行为、采音／听感、回声消除／降噪、GPU／DPI 与生产通话仍需实机验收。交叉编译不代表这些场景已通过。
