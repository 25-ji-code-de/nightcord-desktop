package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"golang.org/x/image/draw"
	"image"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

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
func readLocalMedia(root string) ([]localMediaEntry, string) {
	raw, err := os.ReadFile(filepath.Join(root, "index.json"))
	if os.IsNotExist(err) {
		return nil, ""
	}
	if err != nil || len(raw) > 1<<20 {
		return nil, "本地媒体索引无法读取"
	}
	var rows []localMediaEntry
	if json.Unmarshal(raw, &rows) != nil || len(rows) > 512 {
		return nil, "本地媒体索引无效"
	}
	out := []localMediaEntry{}
	seen := map[string]bool{}
	for _, e := range rows {
		if validScopeKey(e.Hash) && e.ID == e.Hash && !seen[e.ID] && e.Size > 0 && e.Size <= localMediaItemLimit && len(e.Name) <= 512 && len(e.Group) <= 128 && utf16Length(e.Token) <= 256 && (e.URL == "" || validLocalMediaURL(e.URL)) {
			out = append(out, e)
			seen[e.ID] = true
		}
	}
	return out, ""
}
func validLocalMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"))
}
func atomicMediaWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".media-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func mediaDiskBytes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if s, err := e.Info(); err == nil {
				total += s.Size()
			}
		}
		return nil
	})
	return total
}
func validateLocalMedia(data []byte) error {
	if len(data) == 0 || len(data) > localMediaItemLimit {
		return errors.New("图片需小于 8 MiB")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return errors.New("仅支持有效的 PNG、JPEG、GIF 或 WebP 图片")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 16<<20 {
		return errors.New("图片尺寸超过 1600 万像素")
	}
	if _, err := localMediaBitmap(data); err != nil {
		return errors.New("图片数据损坏或格式不受支持")
	}
	return nil
}

func localMediaBitmap(data []byte) (src ui.ImageSource, err error) {
	// The toolkit's static decoder does not support animated WebP containers.
	// Use the same bounded native first-frame decoder as chat for those files.
	if format, formatErr := animationFormat(data); formatErr == nil && format == "webp" {
		defer func() {
			if recover() != nil {
				src, err = nil, errors.New("图片解码失败")
			}
		}()
		decoder, err := parseWebPAnimation(data)
		if err != nil {
			return nil, err
		}
		frame, err := decoder.Next()
		if err != nil {
			return nil, err
		}
		bounds := frame.Image.Bounds()
		scale := min(float64(1), 512/float64(bounds.Dx()), 512/float64(bounds.Dy()))
		pixels := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(bounds.Dx())*scale)), max(1, int(float64(bounds.Dy())*scale))))
		draw.ApproxBiLinear.Scale(pixels, pixels.Bounds(), frame.Image, bounds, draw.Src, nil)
		return ui.NewBitmap(pixels), nil
	}
	return ui.DecodeBitmapScaled(data, 512)
}
func (l *localMediaLibrary) saveIndex(rows []localMediaEntry) error {
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if err = atomicMediaWrite(filepath.Join(l.root, "index.json"), raw); err == nil {
		l.entries = rows
	}
	return err
}
func (l *localMediaLibrary) store(data []byte, e localMediaEntry) error {
	if l.root == "" {
		return errors.New("请先配置本地数据目录")
	}
	if err := validateLocalMedia(data); err != nil {
		return err
	}
	e.Hash = imageCacheName(string(data))
	e.ID = e.Hash
	e.Size = int64(len(data))
	e.Saved = time.Now().UnixMilli()
	e.Name = string([]rune(e.Name)[:min(120, len([]rune(e.Name)))])
	e.Group = strings.TrimSpace(e.Group)
	if e.Group == "" {
		e.Group = "常用"
	}
	if utf16Length(e.Group) > 32 {
		return errors.New("分组名称最多 32 字符")
	}
	rows := append([]localMediaEntry{}, l.entries...)
	oldHashes := []string{}
	if e.URL != "" {
		filtered := rows[:0]
		for _, old := range rows {
			if old.URL == e.URL && old.Hash != e.Hash {
				oldHashes = append(oldHashes, old.Hash)
			} else {
				filtered = append(filtered, old)
			}
		}
		rows = filtered
	}
	replaced := false
	for i, v := range rows {
		if v.ID == e.ID {
			rows[i] = e
			replaced = true
			break
		}
	}
	if !replaced {
		rows = append(rows, e)
	}
	if len(rows) > 512 {
		return errors.New("最多保存 512 个条目，请先删除不用的资源")
	}
	var used int64
	for _, v := range rows {
		used += v.Size
	}
	extra := e.Size
	if _, err := os.Stat(filepath.Join(l.root, e.Hash)); err == nil {
		extra = 0
	}
	if used > localMediaDiskLimit || mediaDiskBytes(filepath.Dir(l.root))+extra > localMediaGlobalLimit {
		return errors.New("媒体库已达空间上限（当前用户 128 MiB，总计 512 MiB），请先删除资源")
	}
	path := filepath.Join(l.root, e.Hash)
	if err := atomicMediaWrite(path, data); err != nil {
		return err
	}
	if err := l.saveIndex(rows); err != nil {
		if !replaced {
			_ = os.Remove(path)
		}
		return err
	}
	delete(l.bitmaps, e.ID)
	for _, hash := range oldHashes {
		_ = os.Remove(filepath.Join(l.root, hash))
		delete(l.bitmaps, hash)
	}
	return nil
}
func (l *localMediaLibrary) remove(id string) error {
	rows := []localMediaEntry{}
	for _, e := range l.entries {
		if e.ID != id {
			rows = append(rows, e)
		}
	}
	if err := l.saveIndex(rows); err != nil {
		return err
	}
	delete(l.bitmaps, id)
	if validScopeKey(id) {
		if err := os.Remove(filepath.Join(l.root, id)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
func (l *localMediaLibrary) image(e localMediaEntry) (ui.ImageSource, error) {
	if p := l.bitmaps[e.ID]; p != nil {
		return p, nil
	}
	raw, err := os.ReadFile(filepath.Join(l.root, e.Hash))
	if err != nil {
		return nil, err
	}
	if imageCacheName(string(raw)) != e.Hash {
		return nil, errors.New("缓存校验失败，请删除后重新缓存")
	}
	if err = validateLocalMedia(raw); err != nil {
		return nil, err
	}
	src, err := localMediaBitmap(raw)
	if err == nil {
		if len(l.bitmaps) >= 64 {
			l.bitmaps = map[string]ui.ImageSource{}
		}
		l.bitmaps[e.ID] = src
	}
	return src, err
}
func (a *desktop) localOrNetworkImage(c *ui.Context, source string, side int) (ui.ImageSource, error) {
	if image, found, err := officialImage(source, side); found {
		return image, err
	}
	a.ensureLocalMedia()
	for _, e := range a.localMedia.entries {
		if reusableImageRepresentation(e.URL, source) {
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
func (a *desktop) localMediaSettings(c *ui.Context) {
	a.ensureLocalMedia()
	l := &a.localMedia
	ui.Text(c, "按服务器与用户隔离。选用的表情和贴纸自动保存离线副本；已有代码按原协议发送。本地导入图片仅保存在设备，分享前需明确上传。单文件 8 MiB，每用户 128 MiB，全部用户合计 512 MiB，最多 512 项。删除只影响本地副本。").Wrap().FontSize(13).LineHeight(1.6)
	ui.TextInput(c, &l.query).Label("搜索本地媒体").Placeholder("搜索名称或分组").FillWidth().Margin(12, 0)
	ui.TextInput(c, &l.group).Label("本地媒体分组").Placeholder("导入／移动到分组").FillWidth()
	ui.Row(c).Wrap().Gap(8).Margin(12, 0).Children(func() {
		ui.Button(c, "导入图片").Disabled(l.busy).OnClick(a.importLocalMedia)
		if l.busy {
			ui.Button(c, "取消缓存").OnClick(a.cancelLocalMediaJob)
		}
	})
	if l.problem != "" {
		ui.Text(c, l.problem).Wrap().FontSize(13)
	}
	if l.status != "" {
		ui.Text(c, l.status).Wrap().FontSize(13).Role(ui.RoleStatus)
	}
	rows := append([]localMediaEntry{}, l.entries...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Group < rows[j].Group })
	for _, e := range rows {
		if !strings.Contains(strings.ToLower(e.Name+e.Group), strings.ToLower(l.query)) {
			continue
		}
		key := e.ID
		if e.URL != "" {
			// Updating bytes changes their hash, not the row's keyboard identity.
			key = e.URL
		}
		ui.Column(c.Key(key)).FillWidth().Padding(12).Gap(8).Border(1, a.settingsDividerColor()).Margin(0, 0, 8, 0).Children(func() {
			ui.Row(c).Gap(12).Children(func() {
				if src, err := l.image(e); err == nil {
					ui.Image(c, src).Size(56, 56).Fit(ui.Contain)
				}
				ui.Text(c, e.Name+" · "+e.Group).Wrap().Grow(1).MinWidth(0)
			})
			ui.Row(c).Wrap().Gap(8).Children(func() {
				if e.Token != "" {
					ui.Button(c, "插入草稿").OnClick(func() { a.insertLocalMedia(e) })
				} else {
					ui.Button(c, "上传到当前聊天").Disabled(a.panel != "chat" || a.managedChat.auth != nil || a.upload != nil).OnClick(func() {
						u := a.newUpload("图片")
						a.startUpload(u, filepath.Join(l.root, e.Hash), &http.Client{Timeout: 15 * time.Minute}, "https://storage.nightcord.de5.net")
						a.settingsOpen = false
					})
				}
				if e.URL != "" {
					label := "更新离线副本"
					if _, bundled := bundledMedia.manifest.Resources[e.URL]; bundled {
						label = "恢复内置副本"
					}
					ui.Button(c, label).Disabled(l.busy).OnClick(func() { a.refreshLocalMedia(e) })
				}
				ui.Button(c, "移动分组").OnClick(func() {
					group := strings.TrimSpace(l.group)
					if group == "" || utf16Length(group) > 32 {
						l.problem = "分组名称需为 1–32 字符"
						return
					}
					rows := append([]localMediaEntry{}, l.entries...)
					for i := range rows {
						if rows[i].ID == e.ID {
							rows[i].Group = group
						}
					}
					if err := l.saveIndex(rows); err != nil {
						l.problem = err.Error()
					}
				})
				ui.Button(c, "删除本地副本").OnClick(func() {
					if err := l.remove(e.ID); err != nil {
						l.problem = err.Error()
					} else {
						a.invalidateLocalMedia(e.URL)
					}
				})
			})
		})
	}
}
