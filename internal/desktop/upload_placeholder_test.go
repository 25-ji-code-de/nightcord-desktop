package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestUploadPlaceholderEditing(t *testing.T) {
	for _, width := range []int{320, 760} {
		for _, mode := range []string{"after", "before", "selection", "deleted", "duplicate", "budget", "cancel", "identity"} {
			t.Run(fmt.Sprintf("%d/%s", width, mode), func(t *testing.T) {
				server, arrived, release, path := uploadFixture(t, "/v2/upload/complete")
				a := newDesktop()
				defer a.clearUpload()
				a.draft = "前😀选中后"
				a.completionStart, a.completionEnd = 2, 4
				u := a.newUpload("文件")
				a.startUpload(u, path, server.Client(), server.URL)
				select {
				case <-arrived:
				case <-time.After(5 * time.Second):
					t.Fatal("upload did not reach completion")
				}
				tt := ui.NewTester(a.view, width, 640)
				if a.draft != "前😀[上传中: 曲目.txt...]后" || a.snapshotScope().Draft != "前😀选中后" {
					t.Fatal("missing marker or persisted transient text", a.draft, a.snapshotScope().Draft)
				}
				if a.send(a.draft) || a.connectionError != uploadPendingNotice {
					t.Fatal("sent temporary upload text")
				}
				click(t, tt, "消息输入框")
				tt.Key(ui.Ctrl, ui.KeyEnd)
				switch mode {
				case "after":
					tt.Type("继续😀")
				case "before":
					tt.Key(ui.Ctrl, ui.KeyHome)
					tt.Type("新增")
				case "selection":
					tt.Key(ui.Shift, ui.KeyLeft) // keep a real selection after the marker
				case "deleted":
					tt.Key(ui.Ctrl, ui.KeyA)
					tt.Type("替代草稿")
				case "duplicate":
					tt.Type(u.placeholder)
				case "budget":
					tt.Type(strings.Repeat("字", 180))
				case "cancel":
					tt.Type("继续")
					click(t, tt, "取消上传")
				case "identity":
					a.activateIdentity("sekai:new")
					a.draft = "新身份"
				}
				if mode == "after" {
					capturePrivateRound(t, tt, fmt.Sprintf("upload-placeholder-%d", width))
				}
				before, marker := a.draft, u.placeholder
				close(release)
				select {
				case <-u.done:
				case <-time.After(5 * time.Second):
					t.Fatal("upload worker stuck")
				}
				tt.Frame()
				switch mode {
				case "after", "before", "selection":
					want := strings.Replace(before, marker, u.result, 1)
					if !u.inserted || a.draft != want || strings.Contains(a.draft, "上传中:") {
						t.Fatal("completion overwrote edit", a.draft, want, u.problem)
					}
					if mode == "selection" {
						tt.Key(ui.Ctrl, ui.KeyC)
						if tt.Clipboard() != "后" {
							t.Fatal("completion lost selection", tt.Clipboard())
						}
					} else {
						tt.Type("!")
						if mode == "after" && !strings.HasSuffix(a.draft, "继续😀!") || mode == "before" && !strings.HasPrefix(a.draft, "新增!前") {
							t.Fatal("completion moved caret", a.draft)
						}
					}
					if mode == "after" {
						capturePrivateRound(t, tt, fmt.Sprintf("upload-replaced-%d", width))
					}
				case "deleted", "duplicate", "budget":
					if u.inserted || a.draft != before {
						t.Fatal("completion changed protected draft", a.draft)
					}
					if mode == "budget" && !strings.Contains(u.problem, "256") {
						t.Fatal("missing budget feedback")
					}
					if mode == "deleted" {
						click(t, tt, "插入附件")
						if !u.inserted || u.placeholder != "" || !strings.HasPrefix(a.draft, "替代草稿") {
							t.Fatal("explicit fallback insertion failed", a.draft)
						}
					} else {
						if mode == "duplicate" {
							click(t, tt, "插入附件")
							if u.inserted || a.draft != before || !strings.Contains(u.problem, "重复") {
								t.Fatal("ambiguous marker insertion", a.draft, u.problem)
							}
						}
						click(t, tt, "关闭上传提示")
						if strings.Contains(a.draft, "上传中:") {
							t.Fatal("close left temporary markers")
						}
					}
				case "cancel":
					if a.upload != nil || a.draft != "前😀选中后继续" {
						t.Fatal("cancel lost surrounding edits", a.draft)
					}
				case "identity":
					if a.upload != nil || a.draft != "新身份" || a.pendingSelection != nil {
						t.Fatal("late result crossed identity", a.draft)
					}
				}
			})
		}
	}
}

func TestUploadPlaceholderPersistenceAndBounds(t *testing.T) {
	for _, mode := range []string{"normal", "long-name", "full-draft", "existing-marker", "edited-dialog"} {
		t.Run(mode, func(t *testing.T) {
			a := newDesktop()
			defer a.clearUpload()
			a.storagePath = filepath.Join(t.TempDir(), "state.json")
			a.draft = "前😀选中后"
			a.completionStart, a.completionEnd = 2, 4
			if mode == "full-draft" {
				a.draft = strings.Repeat("😀", 128)
				a.completionStart, a.completionEnd = 128, 128
			} else if mode == "existing-marker" {
				a.draft = "[上传中: 曲目.txt...]"
			}
			u := a.newUpload("文件")
			u.name = "曲目.txt"
			if mode == "long-name" {
				u.name = strings.Repeat("😀", 128)
			} else if mode == "edited-dialog" {
				a.draft = "选择器期间已修改"
			}
			original := a.draft
			a.beginUploadPlaceholder(u)
			if mode != "normal" {
				if u.placeholder != "" || a.draft != original {
					t.Fatal("unsafe placeholder", a.draft)
				}
				return
			}
			a.draft += "继续"
			a.persist()
			data, err := os.ReadFile(a.storagePath)
			if err != nil {
				t.Fatal(err)
			}
			var saved savedState
			if err := json.Unmarshal(data, &saved); err != nil || saved.Scopes["demo"].Draft != original+"继续" {
				t.Fatal("transient marker reached disk", string(data), err)
			}
			a.clearUpload()
			if a.draft != original+"继续" {
				t.Fatal("cancel did not restore selection")
			}
		})
	}
}
