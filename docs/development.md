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

## 代码导航

`cmd/nightcord` 只负责启动。`internal/desktop` 保留同一 MyGo 控件树及包内类型，`state.go` 组合各功能状态并初始化演示数据。局部操作优先使用所属状态类型作为接收者，涉及不同功能的导航、身份切换和持久化才由 `desktop` 协调。

| 要改的行为 | 从这里开始（相对 `internal/desktop`） |
| --- | --- |
| 启动与快照 | `run.go` 管单实例、本地状态、窗口及退出；`launch_options.go` 解析参数并应用预览路由。快照不读取本地存档，普通启动只用显式指定的外观参数覆盖存档。 |
| 每帧调度、焦点及弹层 | `lifecycle.go` 将后台结果投递到 UI；`view.go` 依次排空更新、轮询、准备布局与折叠、绑定快捷键、绘制页面及弹层、收尾。`navigation.go` 处理导航动作。 |
| 登录与资料 | `auth.go` 协调登录窗口、恢复及退出；`auth_session.go` 处理令牌交换、刷新和撤销。资料解析与显示入口在 `profile.go`，弹窗各区在 `profile_dialog.go`。 |
| 公共房 | `client.go` 管传输生命周期，`client_connect.go` 准备身份、建连和刷新，`client_events.go` 处理限流、就绪及请求应答。UI 侧由 `session.go` 管连接、`public_events.go` 分发事件。输入和发送见 `public_composer.go`、`public_send.go`；回执先于去重处理，只清除对应且未改写的草稿。 |
| 私信与用户房聊天 | `dm_client.go` 处理私信 HTTP，`dm_watch.go` 订阅私信事件，`managed_chat_client.go` 处理用户房握手和命令。UI 侧 `dm_session.go`、`managed_chat.go` 管会话，`dm_events.go`、`managed_events.go` 处理事件与超时。私信作业见 `dm_jobs.go`。 |
| 私信与用户房界面 | 会话列表见 `dm_conversations.go`，标题与请求见 `dm_surface.go`，消息列表与主输入栏见 `dm_thread.go`，消息行交互见 `dm_message_surface.go`。用户房入口在 `managed_chat_ui.go`。两种会话在 `private_composer.go` 共用草稿、回复、补全与发送按键处理。主界面私信选择器优先处理按键。 |
| 消息折叠 | `message_policy.go` 计算正文特征和指纹，`fold_groups.go` 按时间窗口分组，`fold_similarity.go` 比较 UTF-16 三元组。只有 `message_folds.go` 处理跨帧缓存、展开状态和焦点。 |
| 消息语法与编辑 | `sekai.go` 处理正文分段，`sekai_legacy.go` 识别旧标记，`mention_wire.go` 序列化提及。`format_editor.go` 保持草稿选区，`format_token.go` 校验输入并生成标记，`format_view.go` 与 `format_form.go` 分别绘制弹层与表单。 |
| 帮助与任务 | `help_catalog.go` 加载、筛选目录，`help.go` 管搜索、展开与定位，`help_prose.go` 绘制正文。任务编辑器布局与预览在 `task_editor.go`，输入字段和日期在 `task_editor_fields.go`。 |
| 房间大厅与管理 | `rooms.go` 管页面状态和入口，`rooms_jobs.go` 发请求，`rooms_results.go` 在 UI 侧应用结果。目录、详情、设置分别见 `rooms_directory.go`、`rooms_admin_details.go`、`rooms_admin_view.go`。成员筛选与分页、成员行与菜单、邀请分别在 `rooms_admin_lists.go`、`rooms_admin_member.go`、`rooms_admin_invites.go`。 |
| 好友、私信与房间 HTTP | `account_http.go` 共用请求构造与 1 MiB 限长解码。路径和公开接口判断、身份选择、超时、状态码处理与响应校验保留在 `friends_client.go`、`dm_client.go`、`rooms_client.go`。 |
| 消息绘制 | `message_resource.go` 解析附件与贴纸地址，`message_content.go` 组织正文和块级消息，`message_inline.go` 处理行内渲染和选区复制。提及选择器按 `mention_candidates.go` 的候选、分组与排序和 `mention_picker.go` 的控件与键盘交互分工。 |
| 音频附件 | `audio_attachment.go` 管播放归属和 UI 快照，`audio_download.go` 校验格式、限长并写入临时文件，`audio_playback.go` 管设备生命周期和串行控制。卡片、进度与播放控件、音乐样式分别见 `audio_card.go`、`audio_controls.go`、`audio_music.go`。 |
| 语音 | `voice_dialog.go` 管面板与焦点，`voice_client.go` 串行处理入会、命令和心跳；`voice_peer.go` 管连接协商，`voice_publisher.go` 负责采集与发送，`voice_receiver.go` 管订阅。`voice_jitter.go` 按时间戳决定播放与补偿，`voice_playout.go` 管收包、解码和取消。Linux 的 libpulse 绑定、设备枚举、PCM 流分别见 `pulse_linux.go`、`voice_inputs_linux.go`、`voice_audio_linux.go`。 |
| 附件 | `upload.go` 检查源文件、传输表单并确认上传，`upload_message.go` 生成消息。下载按 `file_save_dialog.go` 选目标、`file_download.go` 执行和提交、`file_download_view.go` 显示状态分工。动图的格式检查和播放器生命周期分别见 `animation_format.go`、`animated_image.go`。 |
| 提醒与媒体 | `alerts.go` 分类，`alert_delivery.go` 投递，`alert_presence.go` 跟踪成员变化。系统通知的账号偏好与权限见 `system_notifications.go`，排队与投递分别见 `system_notice_queue.go`、`system_notice_delivery.go`。本地媒体按 `local_media.go` 的任务调度、`local_media_store.go` 的磁盘读写和 `local_media_view.go` 的设置界面分工。 |

`internal/mediaurl` 只依赖标准库，按网页规则选择预览与原图，保留无关参数的相对顺序。`SameResource` 用于刷新时找出同一资源的不同版本，`CanReuse` 判断已有字节能否满足请求。原图可用于缩放，预览只能满足原样请求。桌面侧 `image_disk_cache.go` 管新旧缓存读写和淘汰，`image_fetch.go` 管内置资源优先、HTTP 重新验证与离线回退。调用方解码成功后才调用返回的写盘函数。

`internal/sekai` 只依赖标准库，处理 v2 单个标记的解码、编辑器有序描述字段的编码和 UTF-16 长度。正文与通知预览共用分段上限，但通知也解析代码示例里的标记；提及检测和序列化则跳过代码、网址和已有标记，不受显示上限影响。上传与提及的转义策略各自保留，不用编辑器编码替代。

`internal/chatstream` 只负责私信与用户房的 WebSocket 传输，不依赖桌面状态或 MyGo。每条连接由一个协议循环写入，首次发送后用 `Read` 启动唯一读协程，循环退出时用 `Close` 解除阻塞并等待回收。两种协议共用 `chat_lease.go` 中的续期计时，各自校验身份和帧顺序。公共房有不同的访客 Cookie、超时和刷新机制，不走这条路径。

`internal/taskboard` 只依赖标准库，定义任务、红单、子项和计时记录，处理编号恢复、设备占用和编辑时的子项匹配。桌面侧 `task_model.go` 负责输入校验、交印及保存，`managed_tasks.go` 与 `storage.go` 共用任务快照。任务结构直接影响已有 JSON 存档；修改时同时检查 `go test ./internal/taskboard`、桌面任务测试和跨房间恢复。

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
