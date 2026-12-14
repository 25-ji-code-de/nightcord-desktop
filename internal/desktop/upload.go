package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func jsonPost(ctx context.Context, client *http.Client, endpoint, token string, body, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://nightcord.de5.net")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("服务返回 %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}
func uploadFile(ctx context.Context, client *http.Client, base, path, kind, token string) (string, error) {
	return uploadFileProgress(ctx, client, base, path, kind, token, nil)
}

type uploadProgress struct {
	stage       string
	sent, total int64
}

type uploadCounter struct {
	target      io.Writer
	ctx         context.Context
	sent, total int64
	report      func(uploadProgress)
	last        time.Time
}

func (w *uploadCounter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := w.target.Write(p)
	w.sent += int64(n)
	if w.report != nil && (time.Since(w.last) >= 100*time.Millisecond || w.sent == w.total) {
		w.report(uploadProgress{stage: "transfer", sent: w.sent, total: w.total})
		w.last = time.Now()
	}
	return n, err
}

type uploadInit struct {
	Upload struct {
		URL, Method string
		Fields      map[string]string
	} `json:"upload"`
	CompleteToken string `json:"complete_token"`
}

type uploadSource struct {
	file          *os.File
	info          os.FileInfo
	mediaType     string
	width, height int
}

func uploadFileProgress(ctx context.Context, client *http.Client, base, path, kind, token string, report func(uploadProgress)) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("请选择普通文件")
	}
	if info.Size() > 512<<20 && token == "" {
		return "", errors.New("文件超过 512 MiB，需要先登录 SEKAI Pass")
	}
	if info.Size() > 800<<20 {
		return "", errors.New("单次上传最大 800 MiB")
	}
	if report != nil {
		report(uploadProgress{stage: "prepare", total: info.Size()})
	}
	source := uploadSource{file: f, info: info}
	body, err := source.inspect(kind)
	if err != nil {
		return "", err
	}
	var init uploadInit
	err = jsonPost(ctx, client, base+"/v2/upload/init", token, body, &init)
	if err != nil {
		return "", err
	}
	endpoint, err := url.Parse(init.Upload.URL)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" || endpoint.User != nil {
		return "", errors.New("上传服务返回了无效地址")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := init.transfer(ctx, client, source, report); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if report != nil {
		report(uploadProgress{stage: "finalize", sent: info.Size(), total: info.Size()})
	}
	var result uploadResult
	if err = jsonPost(ctx, client, base+"/v2/upload/complete", "", map[string]string{"token": init.CompleteToken}, &result); err != nil {
		return "", err
	}
	if !uuidPattern.MatchString(result.UUID) {
		return "", errors.New("资源 ID 无效")
	}
	duration := float64(0)
	if kind == "音乐" {
		duration = uploadAudioDuration(ctx, f, info.Size())
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if report != nil {
		report(uploadProgress{stage: "done", sent: info.Size(), total: info.Size()})
	}
	return uploadMessage(kind, info.Name(), source.mediaType, source.width, source.height, duration, result), nil
}

func (source *uploadSource) inspect(kind string) (map[string]any, error) {
	f, info := source.file, source.info
	mediaType := mime.TypeByExtension(strings.ToLower(filepath.Ext(f.Name())))
	if mediaType == "" {
		mediaType = "application/octet-stream"
		if kind == "图片" {
			probe := make([]byte, 512)
			n, _ := f.Read(probe)
			mediaType = http.DetectContentType(probe[:n])
			if _, err := f.Seek(0, 0); err != nil {
				return nil, err
			}
			if !strings.HasPrefix(mediaType, "image/") {
				return nil, errors.New("不是可识别的图片文件")
			}
		}
	}
	storageKind := "file"
	if strings.HasPrefix(mediaType, "image/") {
		storageKind = "image"
	}
	body := map[string]any{"name": info.Name(), "type": mediaType, "size": info.Size(), "kind": storageKind}
	if storageKind == "image" {
		if cfg, _, e := image.DecodeConfig(io.LimitReader(f, 8<<20)); e == nil {
			body["w"], body["h"] = cfg.Width, cfg.Height
			source.width, source.height = cfg.Width, cfg.Height
		}
		if _, err := f.Seek(0, 0); err != nil {
			return nil, err
		}
	}
	source.mediaType = mediaType
	return body, nil
}

func (init uploadInit) transfer(ctx context.Context, client *http.Client, source uploadSource, report func(uploadProgress)) error {
	f, info := source.file, source.info
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	copied := make(chan struct{})
	defer func() { reader.Close(); <-copied }()
	go func() {
		defer close(copied)
		for name, value := range init.Upload.Fields {
			if err := form.WriteField(name, value); err != nil {
				writer.CloseWithError(err)
				return
			}
		}
		part, err := form.CreateFormFile("file", info.Name())
		if err == nil {
			_, err = io.Copy(&uploadCounter{target: part, ctx: ctx, total: info.Size(), report: report}, f)
		}
		if err == nil {
			err = form.Close()
		}
		writer.CloseWithError(err)
	}()
	method := init.Upload.Method
	if method == "" {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, init.Upload.URL, reader)
	if err != nil {
		reader.Close()
		return err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := client.Do(req)
	reader.Close()
	if err != nil {
		return err
	}
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("上传失败（%d）", res.StatusCode)
	}
	return nil
}
