package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/draw"
	"io"
	"net/http"
	"time"

	"github.com/egoist/mygo/ui"
)

const animationBytes = 16 << 20
const animationPixels = 4 << 20

// Check allocation bounds before handing compressed, untrusted frames to the
// toolkit. GIF retains all paletted frames; PNG retains compressed frames.
func animationFormat(data []byte) (string, error) {
	bad := errors.New("动图损坏或超过播放限制，可打开原图查看。")
	if len(data) > animationBytes {
		return "", bad
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		_, err := parseWebPAnimation(data)
		return "webp", err
	}
	if len(data) >= 13 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		le := binary.LittleEndian
		w, h := int(le.Uint16(data[6:])), int(le.Uint16(data[8:]))
		if w == 0 || h == 0 || int64(w)*int64(h) > animationPixels {
			return "", bad
		}
		pos := 13
		if data[10]&128 != 0 {
			pos += 3 * (1 << ((data[10] & 7) + 1))
		}
		blocks := func() bool {
			for pos < len(data) {
				n := int(data[pos])
				pos++
				if n == 0 {
					return true
				}
				pos += n
			}
			return false
		}
		frames, total := 0, int64(0)
		for pos < len(data) {
			tag := data[pos]
			pos++
			switch tag {
			case 0x21:
				if pos >= len(data) {
					return "", bad
				}
				pos++
				if !blocks() {
					return "", bad
				}
			case 0x2c:
				if pos+9 > len(data) {
					return "", bad
				}
				x, y, fw, fh := int(le.Uint16(data[pos:])), int(le.Uint16(data[pos+2:])), int(le.Uint16(data[pos+4:])), int(le.Uint16(data[pos+6:]))
				if fw == 0 || fh == 0 || x+fw > w || y+fh > h {
					return "", bad
				}
				total += int64(fw) * int64(fh)
				frames++
				if frames > 300 || total > 32<<20 {
					return "", bad
				}
				flags := data[pos+8]
				pos += 9
				if flags&128 != 0 {
					pos += 3 * (1 << ((flags & 7) + 1))
				}
				if pos >= len(data) {
					return "", bad
				}
				pos++ // LZW code size
				if !blocks() {
					return "", bad
				}
			case 0x3b:
				if frames > 1 {
					return "gif", nil
				}
				return "", errors.New("这张图片只有静态帧。")
			default:
				return "", bad
			}
		}
		return "", bad
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		rest := data[8:]
		frames := 0
		header, animated := false, false
		extra := 0
		for len(rest) >= 12 {
			n := uint64(binary.BigEndian.Uint32(rest))
			if n+12 > uint64(len(rest)) {
				return "", bad
			}
			kind, payload := string(rest[4:8]), rest[8:8+n]
			if crc32.ChecksumIEEE(rest[4:8+n]) != binary.BigEndian.Uint32(rest[8+n:]) {
				return "", bad
			}
			if !header && kind != "IHDR" {
				return "", bad
			}
			switch kind {
			case "IHDR":
				if header || n != 13 {
					return "", bad
				}
				w, h := uint64(binary.BigEndian.Uint32(payload)), uint64(binary.BigEndian.Uint32(payload[4:]))
				if w == 0 || h == 0 || w*h > animationPixels {
					return "", bad
				}
				header = true
			case "PLTE", "tRNS":
				extra++
				if extra > 2 || n > 1024 {
					return "", bad
				}
			case "acTL":
				if animated || n != 8 || binary.BigEndian.Uint32(payload) > 300 {
					return "", bad
				}
				animated = true
			case "fcTL":
				frames++
				if frames > 300 || n != 26 {
					return "", bad
				}
			case "IEND":
				if animated && frames > 1 {
					return "apng", nil
				}
				return "", errors.New("这张图片只有静态帧。")
			}
			rest = rest[n+12:]
		}
		return "", bad
	}
	return "", errors.New("当前支持 GIF、APNG 与 WebP 动图，其他格式可打开原图查看。")
}

type imageAnimationResult struct {
	player *ui.VideoPlayer
	poster ui.ImageSource
	err    error
}
type imageAnimation struct {
	cancel  context.CancelFunc
	pending chan imageAnimationResult
	player  *ui.VideoPlayer
	problem string
}

func closeImageAnimation(anim *imageAnimation) {
	if anim == nil {
		return
	}
	anim.cancel()
	if anim.player != nil {
		anim.player.Close()
	} else if anim.pending != nil {
		pending := anim.pending
		go func() {
			for r := range pending {
				if r.player != nil {
					r.player.Close()
				}
			}
		}()
	}
}

func (a *desktop) clearImageAnimation() {
	closeImageAnimation(a.imageView.animation)
	a.imageView.animation = nil
}

func (a *desktop) startImageAnimation() {
	a.clearImageAnimation()
	a.imageView.animation = a.newImageAnimation(a.viewerOriginalURL(), a.imageView.source != "")
}

func (a *desktop) newImageAnimation(source string, private ...bool) *imageAnimation {
	a.ensureLocalMedia()
	source = mediaURL(source, "", 0, true)
	root := imageCacheRoot()
	if len(private) > 0 && private[0] {
		root = ""
	}
	client := mediaClient
	ctx, cancel := context.WithCancel(context.Background())
	anim := &imageAnimation{cancel: cancel, pending: make(chan imageAnimationResult, 1)}
	pending := anim.pending
	var data []byte
	for _, original := range []bool{false, true} {
		if entry := a.imageMedia[imageMediaKey{source, original}]; entry != nil && entry.data != nil {
			data = entry.data
			break
		}
	}
	if data == nil {
		data = a.savedImageBytes(source)
	}
	go func() {
		defer close(pending)
		var poster ui.ImageSource
		var player *ui.VideoPlayer
		var err error
		if data != nil {
			player, err = decodeImageAnimation(ctx, data, &poster)
		} else {
			player, err = loadCachedImageAnimation(ctx, client, source, root, &poster)
		}
		select {
		case pending <- imageAnimationResult{player: player, poster: poster, err: err}:
		case <-ctx.Done():
			if player != nil {
				player.Close()
			}
		}
	}()
	return anim
}

// Playback is an explicit original-file operation, independent of the displayed preview.
func loadCachedImageAnimation(ctx context.Context, client *http.Client, source, root string, posters ...*ui.ImageSource) (*ui.VideoPlayer, error) {
	data, store, err := fetchImageBytes(ctx, client, source, root)
	if err != nil {
		return nil, errors.New("动图加载失败，请重试。")
	}
	player, err := decodeImageAnimation(ctx, data, posters...)
	if err == nil && store != nil {
		store()
	}
	return player, err
}

func loadImageAnimation(ctx context.Context, client *http.Client, source string, posters ...*ui.ImageSource) (*ui.VideoPlayer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, errors.New("动图地址无效。")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("动图加载失败，请重试。")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("动图加载失败，请重试。")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, animationBytes+1))
	if err != nil {
		return nil, errors.New("动图读取失败，请重试。")
	}
	return decodeImageAnimation(ctx, data, posters...)
}

func imageAnimationDecoder(ctx context.Context, data []byte) (ui.VideoDecoder, error) {
	format, err := animationFormat(data)
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	var decoder ui.VideoDecoder
	if format == "gif" {
		decoder, err = ui.NewGIFDecoder(data)
	} else if format == "webp" {
		decoder, err = parseWebPAnimation(data)
	} else {
		decoder, err = ui.NewAPNGDecoder(data)
	}
	if err != nil {
		return nil, errors.New("动图解码失败，可打开原图查看。")
	}
	return decoder, nil
}

func decodeImageAnimation(ctx context.Context, data []byte, posters ...*ui.ImageSource) (*ui.VideoPlayer, error) {
	decoder, err := imageAnimationDecoder(ctx, data)
	if err != nil {
		return nil, err
	}
	webp := len(data) >= 12 && string(data[8:12]) == "WEBP"
	if webp && len(posters) > 0 {
		frame, e := decoder.Next()
		if e != nil {
			return nil, errors.New("动图解码失败，可打开原图查看。")
		}
		copyFrame := image.NewRGBA(frame.Image.Bounds())
		draw.Draw(copyFrame, copyFrame.Bounds(), frame.Image, frame.Image.Bounds().Min, draw.Src)
		*posters[0] = ui.NewBitmap(copyFrame)
		decoder.Rewind()
	}
	player, err := ui.NewVideoPlayer(decoder)
	if err != nil {
		return nil, errors.New("动图解码失败，可打开原图查看。")
	}
	return player.SetLoop(true), nil
}

func (a *desktop) imagePlaybackControls(c *ui.Context) {
	anim := a.imageView.animation
	reduced := c.Preferences().ReduceMotion
	if anim == nil {
		ui.Button(c, "播放动图").Disabled(reduced).Tooltip("播放 GIF / APNG / WebP").OnClick(a.startImageAnimation)
	} else if anim.player == nil && anim.problem == "" {
		ui.Button(c, "取消动图加载").OnClick(a.clearImageAnimation)
	}
	if anim != nil && anim.player != nil {
		p := anim.player
		label := "播放动图"
		if p.Playing() {
			label = "暂停动图"
		}
		ui.Button(c, label).Disabled(reduced).OnClick(func() {
			if p.Playing() {
				p.Pause()
			} else {
				p.Play()
			}
		})
		ui.Button(c, "重播动图").Disabled(reduced).OnClick(func() { p.Seek(0); p.Play() })
		ui.Button(c, "循环播放").Selected(p.Loop()).OnClick(func() { p.SetLoop(!p.Loop()) })
		ui.Button(c, "停止动图").OnClick(a.clearImageAnimation)
		if p.Err() != nil {
			ui.Text(c, "播放失败，请停止后重试。").FontSize(11)
		}
	}
	if anim != nil && anim.problem != "" {
		ui.Text(c, anim.problem).FontSize(11).Wrap()
		ui.Button(c, "重试动图").Disabled(reduced).OnClick(a.startImageAnimation)
		ui.Button(c, "关闭动图提示").OnClick(a.clearImageAnimation)
	}
	if reduced {
		ui.Text(c, "已按系统设置减少动画").FontSize(11).TextColor(a.theme.TextMuted)
	}
}

func (a *desktop) pollViewerAnimation(c *ui.Context) {
	anim := a.imageView.animation
	if anim == nil || anim.player != nil || anim.problem != "" {
		return
	}
	select {
	case r := <-anim.pending:
		anim.player = r.player
		if r.poster != nil {
			a.imageView.poster = r.poster
		}
		if r.err != nil {
			anim.problem = r.err.Error()
		}
	default:
		c.After(100 * time.Millisecond)
	}
}
