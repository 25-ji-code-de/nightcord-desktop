package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

type mediaState struct {
	localMedia         localMediaLibrary
	mediaNetwork       bool
	fileSaves          fileSaveState
	imageOpen          bool
	imageURL           string
	imageView          imageViewState
	attachmentAudio    *attachmentAudio
	audioDeviceFactory audioDeviceFactory
	imageMedia         map[imageMediaKey]*imageMedia
	mediaFrame         uint64
	inlineAnimation    *inlineImageAnimation
	autoAnimations     map[uint64]*inlineImageAnimation
	textAnimations     map[textAnimationKey]*textStickerAnimation
	thumbnails         map[uint64]*mediaThumbnail
	stickers           []sticker
	stickersLoading    bool
	stickersError      string
}

const localMediaItemLimit = 8 << 20

const localMediaDiskLimit = 128 << 20

const localMediaGlobalLimit = 512 << 20

type localMediaEntry struct {
	ID, Name, Group, Token, URL, Hash string
	Size                              int64
	Saved                             int64
}

type localMediaLibrary struct {
	owner, root, problem, group, query string
	status                             string
	entries                            []localMediaEntry
	loaded                             bool
	busy                               bool
	cancel                             context.CancelFunc
	bitmaps                            map[string]ui.ImageSource
}

func (a *desktop) localMediaOwner() string {
	id := "guest"
	if a.pass != nil {
		id = a.pass.profile.ID
	} else if len(a.members) > 0 && !a.members[0].profile.Authenticated {
		id = a.members[0].id
	}
	return scopeKey(a.serverURL, "local-media", id)
}

func (a *desktop) ensureLocalMedia() {
	owner := a.localMediaOwner()
	l := &a.localMedia
	if l.loaded && l.owner == owner {
		return
	}
	if l.cancel != nil {
		l.cancel()
	}
	if l.owner != "" && l.owner != owner {
		a.stickers = nil
		a.stickersLoading = false
		a.clearImageMedia()
	}
	*l = localMediaLibrary{owner: owner, loaded: true, group: "常用", bitmaps: map[string]ui.ImageSource{}}
	if a.storagePath == "" {
		return
	}
	l.root = filepath.Join(filepath.Dir(a.storagePath), "media-library", owner)
	l.entries, l.problem = readLocalMedia(l.root)
}

func (a *desktop) localOrNetworkImage(c *ui.Context, source string, side int) (ui.ImageSource, error) {
	if image, found, err := officialImage(source, side); found {
		return image, err
	}
	a.ensureLocalMedia()
	for _, e := range a.localMedia.entries {
		if mediaurl.CanReuse(e.URL, source) {
			if src, err := a.localMedia.image(e); err == nil {
				return src, nil
			}
		}
	}
	return netimage.Load(c, source, netimage.Options{MaxSide: side})
}

func fetchLocalMedia(ctx context.Context, client *http.Client, source string) ([]byte, error) {
	if !validLocalMediaURL(source) {
		return nil, errors.New("资源地址无效")
	}
	copyClient := *client
	copyClient.Jar = nil
	copyClient.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !validLocalMediaURL(r.URL.String()) {
			return errors.New("资源重定向无效")
		}
		r.Header.Del("Authorization")
		r.Header.Del("Cookie")
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", source, nil)
	if err != nil {
		return nil, err
	}
	// An explicit refresh must revalidate intermediary caches as well.
	req.Header.Set("Cache-Control", "no-cache")
	res, err := copyClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("资源返回 %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, localMediaItemLimit+1))
	if err == nil {
		err = validateLocalMedia(raw)
	}
	return raw, err
}

func (a *desktop) cacheMediaOption(o completionOption) {
	a.ensureLocalMedia()
	l := &a.localMedia
	if l.root == "" || l.busy || !a.mediaNetwork {
		return
	}
	source, name := "", o.label
	if o.emoji != nil {
		source = o.emoji.url
	} else if o.sticker != nil {
		source = o.sticker.url
	}
	if source == "" {
		return
	}
	for _, e := range l.entries {
		if e.URL == source {
			return
		}
	}
	a.runLocalMediaJob(func(ctx context.Context) ([]byte, localMediaEntry, error) {
		raw, found, err := officialMediaBytes(source)
		if !found {
			raw, err = fetchLocalMedia(ctx, &http.Client{Timeout: 20 * time.Second}, source)
		}
		return raw, localMediaEntry{Name: name, Group: "常用", Token: strings.TrimSpace(o.insertion), URL: source}, err
	})
}

func (a *desktop) runLocalMediaJob(work func(context.Context) ([]byte, localMediaEntry, error)) {
	a.runLocalMediaUpdate(nil, work)
}

func (a *desktop) refreshLocalMedia(e localMediaEntry) {
	a.ensureLocalMedia()
	client := mediaClient
	a.runLocalMediaUpdate(&e, func(ctx context.Context) ([]byte, localMediaEntry, error) {
		raw, found, err := officialMediaBytes(e.URL)
		if !found {
			ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			raw, err = fetchLocalMedia(ctx, client, e.URL)
		}
		return raw, e, err
	})
}

func (a *desktop) cancelLocalMediaJob() {
	l := &a.localMedia
	if l.cancel != nil {
		l.cancel()
	}
	l.cancel, l.busy = nil, false
	l.status = "已取消，原有离线副本仍保留。"
}

func (a *desktop) runLocalMediaUpdate(target *localMediaEntry, work func(context.Context) ([]byte, localMediaEntry, error)) {
	l := &a.localMedia
	if l.busy {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.busy = true
	l.problem = ""
	l.status = "正在保存离线副本…"
	if target != nil {
		l.status = "正在更新「" + target.Name + "」…"
	}
	owner := l.owner
	go func() {
		raw, e, err := work(ctx)
		a.post(func() {
			defer cancel()
			if a.localMedia.owner != owner || a.localMediaOwner() != owner || ctx.Err() != nil {
				return
			}
			l := &a.localMedia
			l.busy = false
			l.cancel = nil
			l.status = ""
			if target != nil {
				// Keep edits made during the request. A deleted/replaced item
				// must never be resurrected by a late download.
				found := false
				for _, current := range l.entries {
					if current.ID == target.ID && current.URL == target.URL {
						e, found = current, true
						break
					}
				}
				if !found {
					return
				}
			}
			if err == nil {
				err = l.store(raw, e)
			}
			if err != nil {
				l.problem = err.Error()
			} else {
				a.invalidateLocalMedia(e.URL)
				l.status = "离线副本已保存。"
				if target != nil {
					l.status = "离线副本已更新。"
				}
			}
		})
	}()
}

func (a *desktop) importLocalMedia() {
	a.ensureLocalMedia()
	group := a.localMedia.group
	a.runLocalMediaJob(func(ctx context.Context) ([]byte, localMediaEntry, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "导入本地表情／贴纸", Filters: []mygo.FileFilter{{Name: "图片", MIMETypes: []string{"image/png", "image/jpeg", "image/gif", "image/webp"}}}})
		if err != nil || len(paths) == 0 {
			return nil, localMediaEntry{}, errors.New("已取消导入")
		}
		f, err := os.Open(paths[0])
		if err != nil {
			return nil, localMediaEntry{}, err
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, localMediaItemLimit+1))
		return raw, localMediaEntry{Name: filepath.Base(paths[0]), Group: group}, err
	})
}

func (a *desktop) insertLocalMedia(e localMediaEntry) {
	if e.Token == "" {
		a.localMedia.problem = "本地图片需要先上传；请在公共聊天中选择“上传到当前聊天”。"
		return
	}
	if a.panel == "dm" {
		d := a.dmDraft()
		if d.ClientID != "" {
			return
		}
		d.Text += e.Token + " "
	} else if a.managedChat.auth != nil {
		d := a.managedDraft()
		if d.ClientID != "" {
			return
		}
		d.Text += e.Token + " "
	} else {
		if utf16Length(a.draft+e.Token) > 256 {
			a.localMedia.problem = "草稿超过 256 字符"
			return
		}
		a.draft += e.Token + " "
		a.persist()
	}
	a.settingsOpen = false
}
