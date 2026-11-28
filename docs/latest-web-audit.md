# 最新网页版对照核查 · 2026-11-28

## 基准与结论

基准固定为用户指定的 `nightcord-work` 的 `dev@c3fc4a37cec7f94f185124742759a6cd0ffc8aa3`，提交日期 2026-11-25。核对了 `main..dev` 的 89 个变更文件、实际入口 `index.html`、`boot.js`、`scripts/browser-components.json` 及下表各功能的执行路径。没有用远端较旧的 `origin/dev` 替代本地指定提交，也没有改动网页版工作区。

本轮找到并修正了导航、私信布局与筛选、用户房消息呈现和连接切换、发送命令以及历史保留量的差异。**桌面端尚未达到全部功能、布局和动效的 1:1 一致**。下表的“保留”表示检查后沿用现有实现，不表示该模块的全部状态均完成视觉验收。尚存差距列在同一行，避免继续沿用“核心接入完成即全面对齐”的结论。

## 新旧实现辨认

- 实际 HTML 初值和 `appearance.js` 的缺省归一化都是 `classic`；`current` 是设置中可选的“新版”。这是指定最新版的默认行为，不能凭选项名称把默认值改成 `current`。原截图脚本误用了不存在的 `modern`，本轮已更正，并在覆盖配置前断言真实默认值。
- 当前导航使用 `ChatNavigation`，消息与动态分别由 `MessageListView`／`ChatMessageView` 和 `RoomActivity` 呈现。系统提示进入动态，不再进入聊天正文。
- 私信实际入口是 `DirectMessageView`：宽窗双栏，紧凑窗口切换会话列表与消息区；同作者五分钟内的消息分组。
- 用户房实际入口是 `RoomsView`：每条消息独立显示发送者、时间、正文和回复，不能复用私信气泡及分组。
- `c3fc4a3` 的变更在导航外部点击判定中排除了所有 `aria-controls="member-sidebar"` 按钮。核对脚本用真实用户房导航按钮依次进入动态、消息，覆盖这一最新修复。
- 入口清单记录 116 个直接加载的 JS／CSS 文件及 51 个登记组件，登记组件均被实际 HTML 加载。清单和内容哈希保存在本机 `.qa/round23/reference-manifest.json`；这只是基准溯源，不是自动生成的功能一致性证明。

## 逐模块核对

以下网页路径均相对于指定的 `nightcord-work` 快照；桌面路径相对于 `internal/desktop`。

| 范围 | 最新网页执行路径 | 桌面核对与修正 | 剩余差距或验证边界 |
| --- | --- | --- | --- |
| 启动、外观、两种成员栏 | `index.html`、`appearance.js`、`css/appearance.css`、`css/navigation.css` | 保留灰紫默认、三种配色、圆角及 classic/current 两种成员样式；修正对照脚本模式值 | iOS 专用字体、安全区、软键盘视口未按浏览器完整复制 |
| 主导航、抽屉 | `js/ui/navigation.js` | 消息页保留阅读位置；频道与主页回到底部；私信转提及／成员先退出私信；成员按钮关闭提及；补 iOS 开启时 1024px 粗指针抽屉条件 | 原生窗口按钮、工具提示和部分焦点恢复细节仍需逐状态对照 |
| 成员、资料、头像 | `js/ui/roster.js`、`user-profile.js`、`css/navigation.css` | 保留文字／语音名单去重、移动端标志、离线半灰度、认证身份与资料触发 | 资料弹层、每成员语音音量及 Windows 字体／GPU 表现未完整一致 |
| 公共消息、历史 | `js/ui/message-list.js`、`js/ui/message-view.js` | 保留虚拟列表、作者／时间、提及、回复、流式占位；本地持久化上限从 1000 调整为网页的 2000，并验证重启保留区间 | 原生虚拟列表与网页分帧 DOM 构建方式不同；自然行高和窄 URL 换行仍有差异 |
| 消息与动态分离 | `js/ui/activity.js`、`js/ui/events.js`、`js/ui/room-view.js` | 保留当前房间／身份的 200 条会话内动态、欢迎提示去重、静默成员事件隔离；补 `/clear` 的动态反馈 | 本机日期格式、字形度量仍有平台差异 |
| 发送、AI 命令 | `js/services/message-commands.js`、`js/services/ai-conversation.js` | 补 `[stamp_数字]`／`[stamp数字]` 发送标准化，检查格式化前后 256 UTF-16 限制；`/clear` 仅本地清上下文、草稿及补全并记录动态 | 尚未移植完整 Pangu 7.2 发送侧混排空格规则；AI 广播失败恢复、流式细节仍有差异 |
| 提及、回复 | `js/ui/mentions.js`、`js/ui/replies.js`、`js/ui/autocomplete-mentions.js` | 保留身份 token、全体提及、AI 触发隔离、引用摘要、跳转高亮及私有会话分页定位 | 私有提及输入仍显示传输标记；用户房引用摘要／复制是桌面保留的额外交互 |
| 表情、贴纸、自动补全 | `ui-autocomplete.js`、`js/ui/autocomplete-picker.js`、`emoji-service.js`、`ui-sticker-service.js` | 核对独立私信选择器、搜索与分类、键盘选择、关闭恢复焦点、整条贴纸转协议及行内贴纸 | 贴纸管理、目录刷新和动态贴纸仍需完善；本轮未测试远程资源可用性 |
| 格式编辑、富文本 | `composer-format.js`、`js/renderer/parser.js`、`js/renderer/text.js` | 保留格式选择、TrueColor、链接／代码／媒体表单、光标选区和字段定位；已使用实际加载的 v2 解析路径核对 | 字段约 1px 度量、标签／选择器累计间距、部分 Markdown／混排和复杂复制仍有差异 |
| 提醒、提示音、关注 | `js/services/message-alerts.js`、`js/ui/alert-*.js`、`js/ui/chat-alerts.js` | 核对消息／回复／提及／全体分类、默认值、未查看时提醒、2 秒上线／15 秒下线、免打扰与活动记录独立、身份作用域 | 控件形态与通知卡片仍非完全相同；未执行提示音试听或 OS 通知验收 |
| 显示状态 | `js/ui/alert-settings.js`、`js/network/chat-session.js` | 保留正常／离线／隐藏，服务端确认后更新；静默状态变更不产生进出提示 | 原生设置布局、禁用态与文字排版仍需视觉细化 |
| 私信协议与后台提醒 | `js/services/direct-messages.js`、`js/ui/direct-messages.js` | 保留请求、接受／拒绝、隐藏、拒收、修订去重、自动已读、后台监听与退避；离开公共房仍保留账号级 DM 监听 | 真实账号端到端、成本／请求合并节奏没有生产验收 |
| 私信列表与消息 UI | `js/ui/direct-messages.js`、`css/direct-messages.css` | 新增宽窗 280px 会话栏、紧凑切换、昵称／用户名／ID 搜索、最近／请求／已拉黑筛选、请求数量、未读与时间；请求和只读状态隐藏发送区；修复搜索框越出会话栏 | 标题栏位置、管理菜单、请求卡片、消息头在气泡外的样式、悬浮回复、输入工具图标与头像图片仍未 1:1；当前部分动作仍为常显按钮 |
| 用户房入口、目录 | `js/app/room-destination.js`、`js/ui/rooms.js` | 核对房间 ID 与邀请密钥解析、预览后确认加入、官方／公开／我的房间及模式能力；大厅入口现在关闭旧会话并清理过期邀请状态 | 浏览器 URL／OAuth 重定向恢复与桌面粘贴链接入口不同；访客公开目录、同屏目录布局仍有差距 |
| 房间管理 | `js/ui/room-settings.js`、`js/services/rooms.js` | 核对三种加入方式、60／280 字符字段、邀请 24 小时一次默认及 168／50 上限、撤销、成员移出／禁止／解禁／转让／归档、请求幂等和新修订优先 | 管理页卡片／表单仍是原生组合布局；本轮未做生产修改操作 |
| 用户房连接、恢复 | `nightcord.js`、`js/services/rooms.js`、`js/network/managed-room-session.js` | 进入用户房暂停官方房连接及自动重连；回官方消息／动态恢复；进入大厅或私信断开用户房；同房管理保留连接与草稿；退出账号清除自动返回标记 | 桌面房间详情与进入聊天仍分步；通过本机模拟连接验证，未连接真实账号 |
| 用户房消息 | `RoomsView.renderRoom`、`css/rooms.css` | 拆出独立消息行：全宽、12px 上下内距、分隔线、每条发送者与秒级时间；保留回复、复制、历史锚点和高亮 | 页面整体工具栏、输入布局及回复预览仍有桌面扩展与排版差异 |
| 图片、动画、查看器 | `js/renderer/images.js`、`sekai-image-viewer.js` | 核对现有缩放、拖动、旋转、原尺寸、重置、重试及 GIF／APNG／WebP 解码与停止清理 | 浏览器自动播放与原生手动播放策略、ICC 管理、视频覆盖面不同；没有媒体实机验收 |
| 文件、音频、音乐 | `js/renderer/cards.js`、`js/renderer/audio.js`、`js/renderer/music.js`、`js/renderer/audio-controls.js` | 核对 MIME 分流、音频标题／作者、时长、进度、取消与重试现有实现 | 网页的简单音频／音乐设备两种样式、波形和音量推子未复刻；仅 WAV／MP3、下载后播放；文件下载仍借助外部／内置浏览器 |
| 上传 | `js/ui/uploads.js`、`js/services/attachment-message.js`、`file-upload-service.js` | 保留公共房文件选择、进度、取消、结果回填和失败草稿保护 | 拖放、粘贴附件、分片与更多私有附件流程未齐；未上传到生产服务 |
| 搜索、收件箱 | `js/sidebar/messages.js`、`js/sidebar/helpers.js` | 核对已加载历史范围、昵称／ID／日期筛选、50 条分页、定位、回复／提及分类、未读开关与批量已读 | 原生富文本摘要刻意保留较可读的附件／代码摘要，和网页原标记回退不完全相同；复杂长历史性能仍待测量 |
| 任务台 | `js/sidebar/task-form.js`、`js/sidebar/task-tickets.js`、`js/sidebar/task-slips.js`、`css/task-station.css` | 保留开单／交印／取单／上轨／打卡／归档／撤销、红单、子项与排序、拖放及键盘焦点 | 纸张纹理、钟面、弹性／印章动效和细部尺寸仍有差异；未改回普通旧版任务列表 |
| 帮助、设置 | `js/sidebar/help.js`、`js/sidebar/helpers.js`、`appearance.js`、`css/settings.css` | 保留最新消息／动态说明、分类设置、搜索快捷键与可展开帮助 | 提醒分类表单控件、帮助自然行高仍需逐项测量 |
| 账号、安全存储 | `js/app/identity.js`、`sekai-pass-auth.js`、`js/sidebar/storage.js` | 保留 OAuth、资料、退出和账号／服务器隔离；Windows DPAPI 与网页存储作平台适配；私有正文不写入状态文件 | 真实 OAuth、系统浏览器回调、Windows DPAPI 与跨设备同步没有本轮实机验收 |
| 动效、键盘、平台 | `css/navigation.css`、`css/ios-layout.css`、各页面 CSS | 本轮新列表悬停和消息行仍遵循 ReduceMotion；回归覆盖键盘筛选、抽屉、输入保留与断点 | 只验证 Linux 软件渲染／Chromium；Windows DPI、字体、输入法、触控、所有动画中间帧并未穷举 |

## 验证方式与证据

- 网页：`scripts/capture-navigation.mjs` 加载真实 HTML／UI 组件，阻断 boot、PWA、版本检查及全部外部请求。私信／用户房 manager 使用虚构内存状态。覆盖 320／360／760／1200px，两种成员栏、动态、用户房和私信；输出 20 张截图及尺寸、导航断言。没有创建媒体设备。
- 原生：`latest_web_test.go` 验证导航阅读位置、私信布局／筛选／请求禁用态、粗指针断点、发送标准化及边界、持久化 2000 条、房间连接切换／同房管理保留和消息行；既有私有消息、恢复、管理、导航测试继续运行。
- 参考源码的 9 组 Node 测试（动态、提醒、私信、命令、显示状态、用户房、提及、emoji 补全、SEKAI v2）共 74 项通过。它们确认参考行为，不替代桌面测试。
- 全量 Go 测试、竞态检查、构建及静态检查的最终结果见 [PROGRESS.md](../PROGRESS.md) 第 23 轮。本机日志与截图位于 `.qa/round23*`，不提交生成物。

下一次应优先继续私信当前 UI 的剩余差异、用户房整体页面布局和 Pangu 发送规则，再逐页补图像／音频卡片及任务台动效。不要将上表未完成项视作已通过。
