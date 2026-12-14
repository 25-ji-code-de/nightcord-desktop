package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type desktop struct {
	uiUpdates
	background backgroundState
	window     windowControls
	browser    pageBrowser
	windowAway bool
	// Off in every application constructor; only archived dev protocol tests opt in.
	devFeatures bool

	settingsState
	theme                                  *ui.Theme
	colors                                 palette
	paletteName                            string
	rounded, classicMembers                bool
	iosLayout                              bool
	panel                                  string
	mobile, drawerOpen                     bool
	drawerToggle                           ui.Handle
	navigationWasMobile, navigationMounted bool
	showMembers                            bool

	pass                                  *passSession
	oauth                                 *oauthSession
	accountProfile                        serverUser
	authError, oauthClient, oauthRedirect string
	authStatus                            string
	authBusy                              bool
	authSequence                          uint64
	authCancel                            context.CancelFunc
	authFlow                              *oauthFlow
	authBrowser                           *oauthBrowser

	storagePath, storageError   string
	scopes                      map[string]savedScope
	guestSessions               map[string]savedGuest
	activeScope, persistedDraft string
	managedBookmarks            map[string]readingBookmark
	managedInbox                map[string]map[int]bool
	taskBoardState
	managedTaskKey string
	publicTasks    *savedScope

	voicePanelState
	friends                        friendsState
	profileCard                    profileCardState
	profileView                    profileViewState
	profile                        member
	profileOpen                    bool
	profileReturn                  string
	profileWasOpen, profileRestore bool

	privatePicker   privatePickerState
	dm              dmState
	dmConfig        dmConfigState
	rooms           roomsState
	managedChat     managedChatState
	roomsEpoch      int
	roomDestination *roomDestination

	composerState
	aiState
	publicSendState
	client                                                      *chatClient
	live                                                        bool
	publicSuspended                                             bool
	loginOpen, connecting, connected                            bool
	nickname, roomName, serverURL, accessToken, connectionError string

	publicHistory    publicHistoryState
	visibility       visibilityState
	roleplay         roleplayState
	activity         roomActivity
	knownMembers     []member
	messages         []message
	members          []member
	list             ui.ListState
	reading          chatReadingState
	readMessages     map[int]bool
	highlightID      int
	highlightStarted time.Time
	systemSequence   int
	welcomeShown     bool

	mediaState
	revealed             map[string]bool
	inlineRender         *renderedMessage
	messageFrame         *messageFrame
	messageScope         *messageRenderScope
	folds                messageFolds
	foldsPreparedForView bool

	alertPreferences map[string]*alertPreferences
	alerts           alertState
	systemNotices    systemNotifications

	searchState
	unreadOnly        bool
	inboxKind         string
	toolResults       toolResultsState
	toolJumpFocusID   int
	inboxFocusID      int
	inboxFocusPending bool
	inboxFilterHandle ui.Handle
	helpQuery         string
	helpRenderedQuery string
	help              helpState
}

func newDesktop() *desktop {
	a := &desktop{
		uiUpdates:       uiUpdates{updates: make(chan func(), 256), stop: make(chan struct{})},
		taskBoardState:  taskBoardState{nextSlipID: 1, nextTaskID: 4},
		voicePanelState: voicePanelState{voiceVolume: 100, voiceMuted: true},
		composerState:   composerState{draftMentions: make(map[string]string)},
		aiState:         aiState{aiEndpoint: "https://nako.nightcord.de5.net/api/chat"},
		nickname:        "K",
		roomName:        "nightcord-default",
		serverURL:       defaultServerURL,
		scopes:          make(map[string]savedScope),
		guestSessions:   make(map[string]savedGuest),
		revealed:        make(map[string]bool),
		readMessages:    make(map[int]bool),
		showMembers:     true,
		panel:           "chat",
		paletteName:     "gray-purple",
		rounded:         true,
		classicMembers:  true,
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
