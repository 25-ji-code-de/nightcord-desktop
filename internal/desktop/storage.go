package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

type savedMessage struct {
	Sender *serverUser `json:"sender,omitempty"`
	Role   string      `json:"role,omitempty"`
	ID     int         `json:"id"`
	User   serverUser  `json:"user"`
	When   string      `json:"when"`
	Date   string      `json:"date"`
	Body   string      `json:"body"`
}
type savedScope struct {
	TaskOperator     string            `json:"task_operator,omitempty"`
	Reading          readingBookmark   `json:"reading,omitempty"`
	AIClearTimestamp int64             `json:"ai_clear_timestamp,omitempty"`
	NextTaskID       int               `json:"next_task_id,omitempty"`
	NextSlipID       int               `json:"next_slip_id,omitempty"`
	Tasks            []task            `json:"tasks"`
	ReadMessages     map[int]bool      `json:"read_messages"`
	Messages         []savedMessage    `json:"messages"`
	Draft            string            `json:"draft"`
	DraftMentions    map[string]string `json:"draft_mentions,omitempty"`
	Slips            []taskSlip        `json:"slips,omitempty"`
}
type savedGuest struct {
	Nickname string         `json:"nickname"`
	Cookies  []*http.Cookie `json:"cookies"`
}
type savedState struct {
	GlobalShortcut bool                          `json:"global_shortcut,omitempty"`
	CloseToTray    bool                          `json:"close_to_tray,omitempty"`
	SystemNotices  systemNotificationPreferences `json:"system_notifications,omitempty"`
	Roleplay       roleplaySettings              `json:"roleplay,omitempty"`
	ManagedReading map[string]readingBookmark    `json:"managed_reading,omitempty"`
	ManagedInbox   map[string]map[int]bool       `json:"managed_inbox,omitempty"`
	Alerts         map[string]*alertPreferences  `json:"alerts,omitempty"`
	Version        int                           `json:"version"`
	Palette        string                        `json:"palette"`
	Rounded        bool                          `json:"rounded"`
	ClassicMembers bool                          `json:"classic_members"`
	IOSLayout      bool                          `json:"ios_layout"`
	Scopes         map[string]savedScope         `json:"scopes"`
	Guests         map[string]savedGuest         `json:"guests"`
	// Version 1 data belongs to the archive's offline fixture only.
	Tasks        []task       `json:"tasks,omitempty"`
	ReadMessages map[int]bool `json:"read_messages,omitempty"`
}

func scopeKey(server, room, identity string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(server, "/") + "\x00" + room + "\x00" + identity))
	return hex.EncodeToString(sum[:])
}
func validateTasks(tasks []task) error {
	seen := make(map[int]bool)
	for _, t := range tasks {
		if t.ID < 1 || seen[t.ID] || !validDate(t.Due) {
			return fmt.Errorf("任务数据无效")
		}
		seen[t.ID] = true
	}
	return nil
}
func (a *desktop) loadState(path string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		a.storagePath = path
		return nil
	}
	if err != nil {
		return err
	}
	var saved savedState
	if err = json.Unmarshal(data, &saved); err != nil {
		return err
	}
	if (saved.Version != 1 && saved.Version != 2) || (saved.Palette != "gray-purple" && saved.Palette != "indigo" && saved.Palette != "plum-orchid") {
		return fmt.Errorf("不支持的设置文件格式")
	}
	if err = validateTasks(saved.Tasks); err != nil {
		return err
	}
	for _, scope := range saved.Scopes {
		if err = validateTasks(scope.Tasks); err != nil {
			return err
		}
	}
	a.background.closeToTray = saved.CloseToTray
	a.background.integration.shortcutEnabled = saved.GlobalShortcut
	a.paletteName, a.rounded, a.classicMembers, a.iosLayout = saved.Palette, saved.Rounded, saved.ClassicMembers, saved.IOSLayout
	if saved.Scopes != nil {
		a.scopes = saved.Scopes
	}
	if saved.Guests != nil {
		a.guestSessions = saved.Guests
	}
	if saved.Version == 1 {
		a.scopes["demo"] = savedScope{Tasks: saved.Tasks, ReadMessages: saved.ReadMessages}
	}
	if !a.live {
		a.restoreScope("demo")
	} else if guest := a.guestSessions[a.serverURL]; guest.Nickname != "" {
		a.nickname = guest.Nickname
	}
	a.roleplay.restore(saved.Roleplay)
	a.systemNotices.preferences = normalizeSystemNoticePreferences(saved.SystemNotices)
	a.alertPreferences = saved.Alerts
	a.managedBookmarks = map[string]readingBookmark{}
	a.managedInbox = map[string]map[int]bool{}
	for key, read := range saved.ManagedInbox {
		if validScopeKey(key) {
			trimInboxReads(read)
			a.managedInbox[key] = read
		}
	}
	for key, p := range saved.ManagedReading {
		if validReadingBookmark(p) {
			a.managedBookmarks[key] = p
		}
	}
	a.storagePath = path
	a.applyAppearance()
	return nil
}
func (a *desktop) restoreScope(key string) {
	a.activeScope = key
	a.formatOpen, a.attachmentOpen = false, false
	a.format = formatEditor{}
	a.taskEditorOpen, a.archiveOpen = false, false
	a.taskTitle, a.taskDue, a.taskItems, a.taskOperator, a.taskError = "", "", "", "", ""
	a.editingTask, a.taskFilter = 0, 0
	a.deletedTask = nil
	a.taskScroll = ui.ScrollState{}
	a.taskFocus = ""
	scope, ok := a.scopes[key]
	a.taskLastOperator = scope.TaskOperator
	a.taskOptions, a.redPaper, a.taskCalendar = false, false, false
	a.taskPanelScroll, a.taskEditorScroll, a.taskPreviewScroll = ui.ScrollState{}, ui.ScrollState{}, ui.ScrollState{}
	a.aiClearTimestamp = scope.AIClearTimestamp
	a.reading = chatReadingState{}
	if validReadingBookmark(scope.Reading) {
		a.reading.previous = scope.Reading
	}
	a.list.ScrollToEnd()
	if !ok && key == "demo" {
		return
	}
	a.tasks = append([]task(nil), scope.Tasks...)
	a.messages = nil
	a.readMessages = make(map[int]bool)
	a.draftMentions = make(map[string]string)
	a.slips = append([]taskSlip(nil), scope.Slips...)
	a.nextSlipID = max(1, scope.NextSlipID)
	a.selectedSlip = 0
	for _, s := range a.slips {
		a.nextSlipID = max(a.nextSlipID, s.ID+1)
	}
	for _, t := range a.tasks {
		for _, s := range t.Slips {
			a.nextSlipID = max(a.nextSlipID, s.ID+1)
		}
	}
	for id, read := range scope.ReadMessages {
		a.readMessages[id] = read
	}
	for name, id := range scope.DraftMentions {
		a.draftMentions[name] = id
	}
	a.nextTaskID = max(1, scope.NextTaskID)
	for _, t := range a.tasks {
		a.nextTaskID = max(a.nextTaskID, t.ID+1)
	}
	a.draft = scope.Draft
	a.pendingCaret, a.pendingSelection = nil, nil
	a.persistedDraft = a.draft
	for _, m := range scope.Messages {
		ids, all := a.messageMentions(m.Body)
		a.messages = append(a.messages, message{id: m.ID, author: memberFor(m.User), sender: m.Sender, role: m.Role, when: m.When, date: m.Date, body: m.Body, mentions: ids, everyone: all})
	}
}
func (a *desktop) activateIdentity(id string) {
	key := scopeKey(a.serverURL, a.roomName, id)
	if key == a.activeScope {
		return
	}
	a.clearUpload()
	a.clearFileDownloads()
	a.clearImageAnimation()
	a.clearImageMedia()
	a.clearAttachmentAudio()
	a.imageView.poster = nil
	if a.activeScope != "" {
		a.persist()
	}
	if a.aiCancel != nil {
		a.aiCancel()
	}
	a.aiBusy = false
	a.aiPreviewID = 0
	a.restoreScope(key)
	a.sending = false
	a.pendingMessage = ""
	a.completion = completionState{}
	a.highlightID = 0
}
func (a *desktop) snapshotScope() savedScope {
	s := savedScope{TaskOperator: a.taskLastOperator, Reading: a.savedReading(), Tasks: a.tasks, ReadMessages: a.readMessages, Draft: a.draft, DraftMentions: a.draftMentions, Slips: a.slips, NextTaskID: a.nextTaskID, NextSlipID: a.nextSlipID, AIClearTimestamp: a.aiClearTimestamp}
	s.Draft = a.savedUploadDraft()
	if a.publicTasks != nil {
		s.TaskOperator = a.publicTasks.TaskOperator
		s.Tasks, s.Slips, s.NextTaskID, s.NextSlipID = a.publicTasks.Tasks, a.publicTasks.Slips, a.publicTasks.NextTaskID, a.publicTasks.NextSlipID
	}
	for _, m := range a.messages {
		if m.id < 0 {
			continue
		}
		user := m.author.profile
		if user.ID == "" {
			user.ID = m.author.id
			user.Name = m.author.name
		}
		s.Messages = append(s.Messages, savedMessage{Sender: m.sender, Role: m.role, ID: m.id, User: user, When: m.when, Date: m.date, Body: m.body})
	}
	if len(s.Messages) > 2000 {
		s.Messages = s.Messages[len(s.Messages)-2000:]
	}
	return s
}
func (a *desktop) persist() {
	for _, read := range a.managedInbox {
		trimInboxReads(read)
	}
	if a.managedTaskKey != "" {
		a.scopes[a.managedTaskKey] = a.taskSnapshot()
	}
	if a.storagePath == "" {
		return
	}
	key := a.activeScope
	if !a.live {
		key = "demo"
	}
	if key != "" {
		a.scopes[key] = a.snapshotScope()
	}
	saved := savedState{GlobalShortcut: a.background.integration.shortcutEnabled, CloseToTray: a.background.closeToTray, SystemNotices: a.systemNotices.preferences, Roleplay: a.roleplay.roleplaySettings, ManagedInbox: a.managedInbox, ManagedReading: a.managedBookmarks, Alerts: a.alertPreferences, Version: 2, Palette: a.paletteName, Rounded: a.rounded, ClassicMembers: a.classicMembers, IOSLayout: a.iosLayout, Scopes: a.scopes, Guests: a.guestSessions}
	data, err := json.MarshalIndent(saved, "", "  ")
	if err == nil {
		err = atomicSave(a.storagePath, data)
	}
	if err != nil {
		a.storageError = "无法保存本地设置：" + err.Error()
	} else {
		a.storageError = ""
		a.persistedDraft = a.draft
	}
}
func atomicSave(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".nightcord-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func (a *desktop) appearanceChanged() { a.applyAppearance(); a.persist() }
