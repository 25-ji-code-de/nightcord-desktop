package desktop

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

type member struct {
	id, name, initial string
	color             ui.Color
	profile           serverUser
}

type message struct {
	sender   *serverUser
	role     string
	system   bool
	id       int
	author   member
	when     string
	body     string
	date     string
	mentions []string
	everyone bool
}

type completionState struct {
	kind, query          string
	start, end, selected int // rune offsets into the original draft
}

type desktop struct {
	friends              friendsState
	profileCard          profileCardState
	messageFrame         *messageFrame
	foldsPreparedForView bool
	localMedia           localMediaLibrary
	mediaNetwork         bool
	background           backgroundState
	publicHistory        publicHistoryState
	folds                messageFolds

	profileView      profileViewState
	accountProfile   serverUser
	fileSaves        fileSaveState
	messageScope     *messageRenderScope
	roomDestination  *roomDestination
	roleplay         roleplayState
	managedBookmarks map[string]readingBookmark
	managedInbox     map[string]map[int]bool
	systemNotices    systemNotifications
	managedTaskKey   string
	publicTasks      *savedScope
	// Off in every application constructor; only archived dev protocol tests opt in.
	devFeatures                           bool
	systemSequence                        int
	reading                               chatReadingState
	settingsMobilePage                    bool
	settingsTitle                         ui.Handle
	alertChoiceFocus                      string
	alertActivityOpen                     bool
	welcomeShown                          bool
	profileReturn                         string
	profileWasOpen, profileRestore        bool
	voiceReturn                           string
	voiceWasOpen, voiceRestore            bool
	voiceAnchor, voiceSettings, voiceBack ui.Handle
	voiceCall, voiceMic                   ui.Handle
	voiceUIJoined                         bool
	voiceControlFocus                     string
	voiceOutputRestore                    int
	activity                              roomActivity
	drawerToggle                          ui.Handle
	navigationWasMobile                   bool
	navigationMounted                     bool

	privatePicker                                                  privatePickerState
	visibility                                                     visibilityState
	knownMembers                                                   []member
	settingsPage                                                   string
	settingsScroll                                                 ui.ScrollState
	settingsTabs                                                   []ui.Handle
	settingsClose                                                  ui.Handle
	settingsContent                                                ui.Handle
	settingsWasOpen, settingsWide, settingsFocus, settingsFocusTab bool
	alertPreferences                                               map[string]*alertPreferences
	alerts                                                         alertState
	windowAway                                                     bool

	pass                                                        *passSession
	dm                                                          dmState
	dmConfig                                                    dmConfigState
	rooms                                                       roomsState
	managedChat                                                 managedChatState
	roomsEpoch                                                  int
	window                                                      windowControls
	live                                                        bool
	publicSuspended                                             bool
	loginOpen, connecting, connected                            bool
	nickname, roomName, serverURL, accessToken, connectionError string
	authError, oauthClient, oauthRedirect                       string
	authStatus                                                  string
	authBusy                                                    bool
	authSequence                                                uint64
	authCancel                                                  context.CancelFunc
	authFlow                                                    *oauthFlow
	authBrowser                                                 *oauthBrowser
	browser                                                     pageBrowser
	client                                                      *chatClient
	updates                                                     chan func()
	services                                                    ui.Services
	servicesMu                                                  sync.RWMutex
	stop                                                        chan struct{}
	stopOnce                                                    sync.Once
	sending                                                     bool
	pendingDraft, pendingMessage                                string
	sendSequence                                                uint64
	scopes                                                      map[string]savedScope
	guestSessions                                               map[string]savedGuest
	activeScope, persistedDraft                                 string
	oauth                                                       *oauthSession
	revealed                                                    map[string]bool
	imageOpen                                                   bool
	imageURL                                                    string
	imageView                                                   imageViewState
	attachmentAudio                                             *attachmentAudio
	audioDeviceFactory                                          audioDeviceFactory
	imageMedia                                                  map[imageMediaKey]*imageMedia
	mediaFrame                                                  uint64
	inlineAnimation                                             *inlineImageAnimation
	autoAnimations                                              map[uint64]*inlineImageAnimation
	textAnimations                                              map[textAnimationKey]*textStickerAnimation
	thumbnails                                                  map[uint64]*mediaThumbnail
	mobile, drawerOpen                                          bool
	aiBusy                                                      bool
	aiSequence                                                  uint64
	aiPreviewID                                                 int
	aiPendingWire, aiEndpoint                                   string
	aiClearTimestamp                                            int64
	aiCancel                                                    context.CancelFunc
	voice                                                       *voiceClient
	voiceState                                                  voiceUpdate
	voiceVolume                                                 int
	voiceScreen                                                 string
	voiceDevices                                                voiceDeviceState
	voiceMember                                                 string
	voiceMemberFocus                                            string
	voiceMemberVolumes                                          map[string]int
	voiceMemberSlider                                           ui.Handle
	voiceMemberBack                                             ui.Handle
	slips                                                       []taskSlip
	nextSlipID, selectedSlip                                    int
	redPaper                                                    bool
	taskOperator, taskItems                                     string
	taskOptions                                                 bool
	taskLastOperator, taskPaperFocus                            string
	taskCalendar                                                bool
	taskCalendarDay                                             time.Time
	taskPanelScroll, taskEditorScroll, taskPreviewScroll        ui.ScrollState
	clockMinute                                                 string
	clockSVG                                                    *ui.SVG
	completion                                                  completionState
	stickers                                                    []sticker
	inlineRender                                                *renderedMessage
	stickersLoading                                             bool
	stickersError                                               string
	pickerCategory                                              string
	pickerList                                                  ui.ListState
	completionReveal                                            bool
	completionText                                              string
	completionStart, completionEnd                              int
	pendingCaret                                                *int
	pendingSelection                                            *[2]int
	draftMentions                                               map[string]string
	profileOpen                                                 bool
	settingsOpen                                                bool
	settingsStatus                                              string
	appearanceFocus                                             string
	iosLayout                                                   bool
	formatOpen, attachmentOpen                                  bool
	format                                                      formatEditor
	upload                                                      *attachmentUpload
	attachmentInput                                             *attachmentInput
	attachmentInputNotice                                       string
	profile                                                     member
	voiceOpen, voiceJoined, voiceMuted, voiceSpeaking           bool
	draft                                                       string
	messages                                                    []message
	members                                                     []member
	showMembers                                                 bool
	list                                                        ui.ListState
	composer                                                    ui.Handle
	theme                                                       *ui.Theme
	colors                                                      palette
	panel                                                       string
	paletteName                                                 string
	rounded, classicMembers                                     bool
	searchQuery, searchSender, searchFrom, searchTo             string
	searchFilters                                               bool
	searchInput                                                 ui.Handle
	unreadOnly                                                  bool
	inboxKind                                                   string
	toolResults                                                 toolResultsState
	toolJumpFocusID                                             int
	inboxFocusID                                                int
	inboxFocusPending                                           bool
	inboxFilterHandle, taskOpenHandle                           ui.Handle
	readMessages                                                map[int]bool
	highlightID                                                 int
	highlightStarted                                            time.Time
	mentionPicker                                               bool
	mentionQuery                                                string
	mentionInput                                                ui.Handle
	tasks                                                       []task
	taskEditorOpen, archiveOpen                                 bool
	taskScroll                                                  ui.ScrollState
	taskFocus                                                   string
	taskTitle, taskDue, taskError                               string
	taskFilter                                                  int
	nextTaskID                                                  int
	editingTask                                                 int
	deletedTask                                                 *task
	deletedIndex                                                int
	helpQuery                                                   string
	helpRenderedQuery                                           string
	help                                                        helpState
	searchCalendar                                              string
	searchCalendarDay                                           time.Time
	storagePath, storageError                                   string
}

func newDesktop() *desktop {
	a := &desktop{
		updates: make(chan func(), 256), nickname: "K", roomName: "nightcord-default", serverURL: defaultServerURL,
		stop: make(chan struct{}), scopes: make(map[string]savedScope), guestSessions: make(map[string]savedGuest),
		revealed:    make(map[string]bool),
		aiEndpoint:  "https://nako.nightcord.de5.net/api/chat",
		voiceVolume: 100,
		nextSlipID:  1,
		showMembers: true,
		panel:       "chat", paletteName: "gray-purple", rounded: true, classicMembers: true,
		draftMentions: make(map[string]string), voiceMuted: true,
		readMessages: make(map[int]bool), nextTaskID: 4,
		members: []member{
			{id: "k", name: "K", initial: "K", color: ui.Hex("#00B8A5")},
			{id: "yuki", name: "雪", initial: "雪", color: ui.Hex("#00B453")},
			{id: "ena", name: "えななん", initial: "え", color: ui.Hex("#7C35F2")},
			{id: "amia", name: "Amia", initial: "A", color: ui.Hex("#00B453")},
		},
	}
	// Local demo content follows the original Nightcord preview.
	for _, sample := range []struct {
		author     int
		when, body string
	}{
		{0, "昨日 15:51", "もう少しでアップできそう"},
		{3, "昨日 15:54", "お〜、楽しみ♪"},
		{3, "昨日 16:13", "ありがと！"},
		{1, "昨日 16:15", "聴いとくね"},
		{2, "昨日 20:36", "じゃ、一旦落ちる"},
		{0, "昨日 20:38", "うん、また25時に"},
		{2, "昨日 20:39", "はーい"},
		{3, "昨日 23:45", "誰がいる〜？"},
		{0, "昨日 23:46", "いるよ"},
	} {
		a.messages = append(a.messages, message{id: len(a.messages) + 1, author: a.members[sample.author], when: "周三 " + strings.TrimPrefix(sample.when, "昨日 ") + ":00", body: sample.body, date: "2026-11-18"})
	}

	a.messages[7].body = "@everyone 誰がいる〜？"
	a.messages[7].everyone = true
	a.messages[3].body = "@K 聴いとくね"
	a.messages[3].mentions = []string{"k"}
	a.tasks = []task{{ID: 1, Title: "完成新曲的混音", Due: "2026-11-20"}, {ID: 2, Title: "确认下一次 25 时的作业安排"}, {ID: 3, Title: "整理参考素材", Done: true}}
	a.applyAppearance()
	a.list.FollowEnd = true
	a.list.Key = func(i int) any { return a.messages[i].id }
	return a
}

func (a *desktop) send(text string) bool {
	if u := a.upload; u != nil && u.scope == a.activeScope && u.placeholder != "" && strings.Contains(text, u.placeholder) {
		a.connectionError = uploadPendingNotice
		return false
	}
	raw := text
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	text = a.serializeMentions(text)
	if utf16Length(text) > 256 {
		a.connectionError = "消息不能超过 256 个字符（含格式与提及标记）"
		return false
	}
	if strings.EqualFold(text, "/clear") {
		a.aiClearTimestamp = time.Now().UnixMilli()
		a.draft = ""
		a.completion = completionState{}
		a.draftMentions = make(map[string]string)
		a.systemNotice("Nako 的对话上下文已清除。下次对话将不携带历史消息。")
		a.persist()
		return true
	}
	trigger := detectAI(text)
	if trigger.persona == "" {
		text = formatOutgoingMessage(text)
		prefix := a.roleplayEncode("")
		if utf16Length(text)+utf16Length(prefix) > 256 {
			a.connectionError = "格式化后的消息超过 256 字符，请缩短后重试。"
			if prefix != "" {
				a.connectionError = "角色前缀计入 256 字符上限，请缩短后重试。"
			}
			return false
		}
		text = a.roleplayEncode(text)
	}
	if trigger.persona != "" && a.live {
		if trigger.prompt == "" {
			a.connectionError = "请输入要问 " + trigger.name + " 的问题"
			return false
		}
		if a.aiBusy {
			a.connectionError = "请等待当前 AI 回复结束"
			return false
		}
	}
	if utf16Length(text) > 256 {
		a.connectionError = "消息不能超过 256 个字符（含格式与提及标记）"
		return false
	}
	if a.live {
		if a.sending {
			return false
		}
		if a.client == nil || !a.connected {
			a.connectionError = "尚未连接，草稿已保留"
			return false
		}
		client := a.client
		a.sending = true
		a.pendingDraft = raw
		a.pendingMessage = text
		a.sendSequence++
		sequence := a.sendSequence
		a.connectionError = ""
		go func() {
			err := client.send(text)
			if err != nil {
				a.post(func() {
					if a.client == client && a.sendSequence == sequence {
						a.sending = false
						a.connectionError = err.Error()
					}
				})
				return
			}
			timer := time.NewTimer(15 * time.Second)
			defer timer.Stop()
			select {
			case <-a.stop:
				return
			case <-client.done:
				return
			case <-timer.C:
			}
			a.post(func() {
				if a.client == client && a.sendSequence == sequence && a.sending {
					a.sending = false
					a.connectionError = "尚未收到发送确认，草稿已保留；请先检查消息记录。"
				}
			})
		}()
		return false
	}
	user := a.members[0].profile
	if user.ID == "" {
		user.ID, user.Name = a.members[0].id, a.members[0].name
	}
	author, body, sender, role := a.decodePublicMessage(user, text)
	mentions, everyone := a.messageMentions(text)
	a.messages = append(a.messages, message{
		mentions: mentions, everyone: everyone,
		id: len(a.messages) + 1, author: author, sender: sender, role: role,
		when: time.Now().Format("15:04"), body: body, date: time.Now().Format("2006-01-02"),
	})
	a.draft = ""
	a.completion = completionState{}
	a.draftMentions = make(map[string]string)
	a.list.ScrollToEnd()
	a.persist()
	return true
}

type task struct {
	ID                int
	Title, Due        string
	Done              bool
	Archived          bool
	Sessions          []taskSession
	Notes             []string
	Slips             []taskSlip
	Items             []taskItem
	Operator, Station string
	Created           int64
}
type taskSlip struct {
	ID      int
	Text    string
	Created int64
	Station string
}
type taskItem struct {
	Text string
	Done bool
}
type taskDrag struct {
	ID    int
	Scope string
	Slip  bool
}
type taskSession struct{ Start, End int64 }

func (a *desktop) goChat(bottom bool) {
	if a.guardRoomNavigation(func() { a.goChat(bottom) }) {
		return
	}
	a.clearSharedProfile()
	a.returnToOfficialRoom()
	a.panel = "chat"
	a.mentionPicker = false
	a.completion = completionState{}
	if bottom {
		a.highlightID = 0
		a.list.ScrollToEnd()
	}
}

func (a *desktop) jumpTo(id int) {
	if !a.devFeatures && a.managedChat.auth != nil {
		a.panel = "room-chat"
		a.managedChat.jump.highlight = int64(id)
		a.managedChat.jump.until = time.Now().Add(2 * time.Second)
		for i, m := range a.managedChat.messages {
			if m.Seq == int64(id) {
				a.managedChat.list.ScrollTo(i, ui.Center)
				break
			}
		}
		return
	}
	a.goChat(false)
	a.highlightID = id
	a.highlightStarted = time.Time{}
	for i, m := range a.messages {
		if m.id == id {
			a.list.ScrollTo(i, ui.Center)
			break
		}
	}
}

func (a *desktop) isMention(m message) bool { return len(a.messageAlertReasons(m)) > 1 }

func (a *desktop) unreadCount() int {
	n := 0
	for _, m := range a.inboxMessages() {
		if !a.toolReadMessages()[m.id] {
			n++
		}
	}
	return n
}

func validDate(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func (a *desktop) searchError() string {
	if !validDate(a.searchFrom) || !validDate(a.searchTo) {
		return "日期格式应为 YYYY-MM-DD，例如 2026-11-18"
	}
	if a.searchFrom != "" && a.searchTo != "" && a.searchFrom > a.searchTo {
		return "结束日期不能早于开始日期。"
	}
	return ""
}

func (a *desktop) searchResults() []message {
	var found []message
	if a.searchError() != "" {
		return found
	}
	q := strings.ToLower(strings.TrimSpace(a.searchQuery))
	author := strings.ToLower(strings.TrimSpace(a.searchSender))
	for _, m := range a.toolMessages() {
		if q != "" && !strings.Contains(strings.ToLower(m.body), q) && !strings.Contains(strings.ToLower(toolMessagePreview(m.body)), q) {
			continue
		}
		if m.system {
			continue
		}
		if !strings.Contains(strings.ToLower(m.author.name+"\n"+m.author.id), author) {
			continue
		}
		if a.searchFrom != "" && m.date < a.searchFrom {
			continue
		}
		if a.searchTo != "" && m.date > a.searchTo {
			continue
		}
		found = append(found, m)
	}
	return found
}

func (a *desktop) saveTask() {
	title, due, operator := strings.TrimSpace(a.taskTitle), strings.TrimSpace(a.taskDue), strings.TrimSpace(a.taskOperator)
	if title == "" {
		a.taskError, a.taskFocus = "请输入任务内容", "field-title"
		return
	}
	if utf16Length(title) > 200 {
		a.taskError, a.taskFocus = "任务或红单内容最多 200 个字符", "field-title"
		return
	}
	red := a.editingTask == 0 && a.redPaper
	var items []taskItem
	if !red {
		if utf16Length(operator) > 60 {
			a.taskError, a.taskFocus, a.taskOptions = "操作人最多 60 个字符", "field-operator", true
			return
		}
		for _, line := range taskPreviewItems(a.taskItems) {
			if utf16Length(line) > 120 || len(items) >= 30 {
				a.taskError, a.taskFocus, a.taskOptions = "子项最多 30 行，每行最多 120 个字符", "field-items", true
				return
			}
			items = append(items, taskItem{Text: line})
		}
		if !validDate(due) {
			a.taskError, a.taskFocus = "截止日期格式应为 YYYY-MM-DD", "field-due"
			return
		}
	}
	if a.editingTask == 0 {
		if red && len(a.slips) >= 200 {
			a.taskError = "红单已达到 200 张上限"
			return
		}
		if !red && len(a.tasks) >= 200 {
			a.taskError = "任务已达到 200 张上限"
			return
		}
		if a.stationOccupied("printer") {
			a.taskError, a.taskFocus = "出纸口有一张待取的单。取单后可继续交印。", "printer"
			return
		}
	}
	if red {
		a.slips = append(a.slips, taskSlip{ID: a.nextSlipID, Text: title, Created: time.Now().Unix(), Station: "printer"})
		a.nextSlipID++
		a.taskFocus = "printer"
	} else if a.editingTask != 0 {
		found := false
		for i := range a.tasks {
			if a.tasks[i].ID != a.editingTask {
				continue
			}
			found = true
			previous := append([]taskItem(nil), a.tasks[i].Items...)
			for j := range items {
				for k, item := range previous {
					if item.Text == items[j].Text {
						items[j].Done = item.Done
						previous = append(previous[:k], previous[k+1:]...)
						break
					}
				}
			}
			a.tasks[i].Title, a.tasks[i].Due, a.tasks[i].Operator, a.tasks[i].Items = title, due, operator, items
		}
		if !found {
			a.taskError = "该任务已删除，请取消编辑。"
			return
		}
		a.taskFocus = "open"
	} else {
		a.tasks = append(a.tasks, task{ID: a.nextTaskID, Title: title, Due: due, Operator: operator, Items: items, Created: time.Now().Unix(), Station: "printer"})
		a.nextTaskID++
		a.taskLastOperator = operator
		a.taskFocus = "printer"
	}
	a.cancelTaskEdit()
	a.persist()
}

func (a *desktop) deleteTask(id int) {
	for i, t := range a.tasks {
		if t.ID != id {
			continue
		}
		a.deletedTask, a.deletedIndex = &t, i
		a.taskFocus = "undo"
		a.tasks = append(a.tasks[:i], a.tasks[i+1:]...)
		if a.editingTask == id {
			a.cancelTaskEdit()
		}
		a.persist()
		return
	}
}

func (a *desktop) undoDelete() {
	if a.deletedTask == nil || len(a.tasks) >= 200 {
		return
	}
	i := min(a.deletedIndex, len(a.tasks))
	a.tasks = append(a.tasks, task{})
	copy(a.tasks[i+1:], a.tasks[i:])
	a.tasks[i], a.deletedTask = *a.deletedTask, nil
	a.focusRestoredTask(a.tasks[i])
	a.persist()
}
