# 本地数据

默认配置为 `%APPDATA%/nightcord-desktop/state.json`，可用 `-data` 指定路径。外观全局保存；任务、红单、消息历史、草稿和已读状态按服务器、房间与身份隔离。访客 Cookie 按服务器保存。最多保留最近 2000 条消息，损坏配置不会自动覆盖。任务是设备本地数据，不与网页版浏览器存储同步。

OAuth 凭据位于配置旁的 `state.json.<scope>.sekai-pass`，使用当前 Windows 用户的 DPAPI 加密，不进入明文设置。客户端、服务器和配置路径隔离；刷新轮换同步落盘，通过文件锁协调多个进程。`.lock` 不含令牌，进程结束时系统释放锁。`-demo` 和 `-snapshot` 不读取或恢复登录。

表情与贴纸按需从公开 CDN 下载。图片缓存位于 `%LOCALAPPDATA%/mygo-netimage`（最多 256 MiB）；公开表情／贴纸库缓存一年，其他图片遵循服务端期限，离线可读已有副本。贴纸目录位于 `%LOCALAPPDATA%/nightcord-desktop/catalog/stickers.json`。

普通浏览会话由 WebView2 独立配置保存，授权窗口使用临时会话。旧 v1 状态可以用 `-data` 显式读取，只迁移到离线演示身份，不混入真实用户。

公共房图片与图片查看器的缓存位于系统缓存目录的 `nightcord-desktop/images`（最多 256 MiB），兼容读取旧 `mygo-netimage` 图片；遵循服务端缓存期限、支持条件请求与离线副本。私有／禁止存储等响应和解码失败内容不写入该新缓存。内存预览随身份切换清理，详情见[媒体与附件](media-uploads.md)。

音频附件点击播放后写入系统临时目录的 `nightcord-audio-*`，最多 64 MiB；停止、离开会话或正常关闭应用时释放播放器并删除，暂停时保留。无长期音频缓存；异常退出可能留下临时文件。
