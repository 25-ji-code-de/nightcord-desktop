package desktop

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const attachmentAudioLimit = 64 << 20

func downloadAttachmentAudio(ctx context.Context, client *http.Client, source string, progress func(int64, int64)) (path, format string, cleanup func(), err error) {
	cleanup = func() {}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return "", "", cleanup, errors.New("音频地址无效")
	}
	res, err := client.Do(req)
	if err != nil {
		return "", "", cleanup, errors.New("音频下载失败，请重试")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", "", cleanup, errors.New("音频下载失败，请重试")
	}
	if res.ContentLength > attachmentAudioLimit {
		return "", "", cleanup, errors.New("音频超过 64 MiB，可打开原文件")
	}
	reader := bufio.NewReader(res.Body)
	header, _ := reader.Peek(12)
	if len(header) >= 12 && string(header[:4]) == "RIFF" && string(header[8:12]) == "WAVE" {
		format = "wav"
	} else if len(header) >= 3 && (string(header[:3]) == "ID3" || header[0] == 0xff && header[1]&0xe6 == 0xe2) {
		format = "mp3"
	} else {
		return "", "", cleanup, errors.New("当前支持 WAV 与 MP3，其他格式请打开原文件")
	}
	dir, err := os.MkdirTemp("", "nightcord-audio-")
	if err != nil {
		return "", "", cleanup, errors.New("无法创建音频临时文件")
	}
	cleanup = func() { os.RemoveAll(dir) }
	path = filepath.Join(dir, "audio."+format)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		cleanup()
		return "", "", cleanup, errors.New("无法写入音频临时文件")
	}
	count, err := copyAttachmentAudio(ctx, f, reader, res.ContentLength, progress)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		cleanup()
		return "", "", cleanup, errors.New("音频读取失败或已取消，请重试")
	}
	progress(count, count)
	return path, format, cleanup, nil
}

func copyAttachmentAudio(ctx context.Context, f io.Writer, reader io.Reader, total int64, progress func(int64, int64)) (int64, error) {
	var count int64
	last := time.Time{}
	buffer := make([]byte, 32<<10)
	limited := io.LimitReader(reader, attachmentAudioLimit+1)
	for {
		n, err := limited.Read(buffer)
		if n > 0 {
			count += int64(n)
			if count > attachmentAudioLimit {
				return count, errors.New("音频超过 64 MiB，可打开原文件")
			}
			if _, e := f.Write(buffer[:n]); e != nil {
				return count, e
			}
			if time.Since(last) >= 100*time.Millisecond {
				progress(count, total)
				last = time.Now()
			}
		}
		if err == io.EOF {
			return count, nil
		}
		if err != nil {
			return count, err
		}
		if err := ctx.Err(); err != nil {
			return count, err
		}
	}
}
