package desktop

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Paste callbacks run between frames. Resolve them after the composer has
// synchronized its selection, without retaining an Element or Context.
type attachmentInput struct {
	scope string
	data  transfer.Data
}

func (a *desktop) acceptsAttachmentInput() bool {
	return a.panel == "chat" && a.managedChat.auth == nil && !a.background.hidden && !a.background.quitting &&
		!a.loginOpen && !a.settingsOpen && !a.profileOpen && !a.profileCard.open &&
		!a.voiceOpen && !a.imageOpen && !a.privatePicker.open && !a.drawerOpen && !a.formatOpen
}

func (a *desktop) uploadOccupied() bool {
	return a.attachmentInput != nil || a.upload != nil && (a.upload.busy || a.upload.result != "" && !a.upload.inserted)
}

func (a *desktop) pasteAttachment(svc ui.Services) bool {
	if !a.acceptsAttachmentInput() {
		return false
	}
	format, ok := transfer.PreferredFormat(svc.ClipboardFormats(), transfer.FileList, transfer.PNG)
	if !ok {
		return false // plain text, HTML and web URLs keep the editor's normal paste
	}
	if a.uploadOccupied() {
		a.attachmentInputNotice = "请先完成或关闭当前附件上传。"
	} else {
		// Read only the selected representation, never all clipboard formats.
		a.attachmentInput = &attachmentInput{scope: a.activeScope, data: svc.ReadClipboardData(format)}
	}
	svc.Invalidate()
	return true
}

func attachmentKind(path string) string {
	typ := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if strings.HasPrefix(typ, "image/") {
		return "图片"
	}
	if strings.HasPrefix(typ, "audio/") {
		return "音乐"
	}
	return "文件"
}

func (a *desktop) receiveAttachment(c *ui.Context, paths []string, data transfer.Data) {
	if !a.acceptsAttachmentInput() {
		return
	}
	if a.uploadOccupied() {
		c.Toast("请先完成或关闭当前附件上传。")
		return
	}
	var picture []byte
	if len(paths) == 0 {
		paths, _ = data.Files()
		if len(paths) == 0 {
			picture, _ = data.Read(transfer.PNG)
			if len(picture) == 0 || len(picture) > 64<<20 {
				c.Toast("无法读取粘贴的附件，图片最大支持 64 MiB。")
				return
			}
			paths = []string{"粘贴的图片.png"}
		}
	}
	path := paths[0] // main uploads only the first file
	if picture == nil && !filepath.IsAbs(path) {
		c.Toast("无法读取拖入的附件，请选择本地文件。")
		return
	}
	u := a.newUpload(attachmentKind(path))
	u.clipboardPNG = picture
	a.attachmentOpen, a.formatOpen = false, false
	a.startUpload(u, path, &http.Client{Timeout: 15 * time.Minute}, "https://storage.nightcord.de5.net")
	a.composer.Focus(c)
}

// Clipboard bytes belong to the upload, not a persistent media collection.
// Create the temporary file inside the worker so cancellation waits for the
// reader to close before removal, including on Windows and failed retries.
func uploadAttachmentSource(ctx context.Context, client *http.Client, base, path, kind, token string, picture []byte, report func(uploadProgress)) (string, error) {
	if len(picture) > 0 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if len(picture) > 64<<20 {
			return "", errors.New("粘贴图片超过 64 MiB")
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(picture))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 64<<20 {
			return "", errors.New("粘贴图片无效或尺寸过大")
		}
		dir, err := os.MkdirTemp("", "nightcord-paste-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		path = filepath.Join(dir, "粘贴的图片.png")
		if err := os.WriteFile(path, picture, 0600); err != nil {
			return "", err
		}
	}
	return uploadFileProgress(ctx, client, base, path, kind, token, report)
}

func (a *desktop) attachmentDropTarget(c *ui.Context, surface ui.Element) {
	if a.attachmentInputNotice != "" {
		c.Toast(a.attachmentInputNotice)
		a.attachmentInputNotice = ""
	}
	if pending := a.attachmentInput; pending != nil {
		a.attachmentInput = nil
		if pending.scope == a.activeScope {
			a.receiveAttachment(c, nil, pending.data)
		}
	}
	over := false
	if a.acceptsAttachmentInput() {
		over = surface.FileDragOver()
		if paths := surface.DroppedFiles(); len(paths) > 0 {
			a.receiveAttachment(c, paths, transfer.Data{})
		}
	}
	a.attachmentDropOverlay(c, surface, over)
}

type attachmentDropMotion struct {
	visible          bool
	changed, started time.Time
	from, opacity    float32
}

func (a *desktop) attachmentDropOverlay(c *ui.Context, surface ui.Element, over bool) {
	m := ui.Local(surface, "attachment-drop-motion", func() attachmentDropMotion { return attachmentDropMotion{} })
	if m.visible != over {
		m.visible, m.from, m.changed = over, m.opacity, c.Now()
		if over {
			m.started = c.Now()
		}
	}
	target := float32(0)
	if over {
		target = 1
	}
	phase := min(float32(1), max(float32(0), float32(c.Now().Sub(m.changed))/float32(200*time.Millisecond)))
	if c.Preferences().ReduceMotion {
		phase = 1
	}
	m.opacity = m.from + (target-m.from)*ui.CubicBezier(.25, .1, .25, 1)(phase)
	if !over && m.opacity == 0 {
		return
	}
	y := float32(0)
	if !c.Preferences().ReduceMotion {
		t := float32(c.Now().Sub(m.started)%time.Second) / float32(500*time.Millisecond)
		ease := ui.CubicBezier(.25, .1, .25, 1)
		if t <= 1 {
			y = -10 * ease(t)
		} else {
			y = -10 + 10*ease(t-1)
		}
		c.After(16 * time.Millisecond)
	}
	// Keep the original surface as the drop target through the fade, avoiding
	// synthetic leave/enter oscillation as the full-window overlay appears.
	ui.Box(c.Key("attachment-drop-overlay")).Label("附件拖入遮罩").Absolute().Top(0).Bottom(0).Left(0).Right(0).ZIndex(9999).PassThrough().
		Background(alpha(a.colors.canvas, .9)).Opacity(m.opacity).Center().Children(func() {
		ui.Column(c).Label("附件拖入提示").PassThrough().AlignItems(ui.Center).Gap(16).Translate(0, y).Children(func() {
			ui.Icon(c, icons["upload-cloud"]).Size(64, 64).TextColor(ui.Hex("#FFFFFF")).PassThrough()
			ui.Text(c, "释放文件以上传").FontSize(24).LineHeight(1.5).TextColor(ui.Hex("#FFFFFF")).PassThrough()
		})
	})
}
