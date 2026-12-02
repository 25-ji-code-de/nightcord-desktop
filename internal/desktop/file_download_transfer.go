package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func fileDownloadClient(configured *http.Client) *http.Client {
	c := http.Client{Transport: http.DefaultTransport, Timeout: 30 * time.Minute}
	if configured != nil {
		c = *configured
	}
	c.Jar = nil
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("重定向次数过多")
		}
		if _, err := browserURL(req.URL.String()); err != nil {
			return errors.New("文件重定向地址无效")
		}
		req.Header.Del("Authorization")
		req.Header.Del("Cookie")
		return nil
	}
	return &c
}

// Keep the chosen destination untouched until the complete transfer has been
// checked and the UI has revalidated its account/room. No credentials are sent.
func downloadFileStage(ctx context.Context, client *http.Client, source, target string, progress func(int64, int64)) (staged string, err error) {
	res, err := openFileDownload(ctx, client, source)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	return downloadResponseStage(ctx, res, target, progress)
}

func openFileDownload(ctx context.Context, client *http.Client, source string) (*http.Response, error) {
	if _, err := browserURL(source); err != nil {
		return nil, errors.New("文件地址无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("下载连接失败，请重试。")
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("下载失败（%d），请重试。", res.StatusCode)
	}
	return res, nil
}

// A viewer may inspect the same response's headers before asking for a target.
// Reuse its body: no HEAD assumptions, second GET, or bitmap re-encoding.
func downloadResponseStage(ctx context.Context, res *http.Response, target string, progress func(int64, int64)) (staged string, err error) {
	if err = ctx.Err(); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".nightcord-download-*.tmp")
	if err != nil {
		return "", errors.New("无法写入所选目录，请重新选择保存位置。")
	}
	staged = f.Name()
	defer func() {
		_ = f.Close()
		if err != nil {
			_ = os.Remove(staged)
			staged = ""
		}
	}()
	if err = f.Chmod(0600); err != nil {
		return staged, err
	}
	var received int64
	last := time.Time{}
	if progress != nil {
		progress(0, res.ContentLength)
	}
	buffer := make([]byte, 64<<10)
	for {
		if err = ctx.Err(); err != nil {
			return staged, err
		}
		n, readErr := res.Body.Read(buffer)
		if n > 0 {
			if _, err = f.Write(buffer[:n]); err != nil {
				return staged, errors.New("保存文件失败，请检查磁盘空间或选择其它位置。")
			}
			received += int64(n)
			if progress != nil && (time.Since(last) >= 100*time.Millisecond || received == res.ContentLength) {
				progress(received, res.ContentLength)
				last = time.Now()
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				return staged, errors.New("下载中断，文件尚未保存，可重试。")
			}
			break
		}
	}
	if res.ContentLength >= 0 && received != res.ContentLength {
		return staged, errors.New("下载不完整，文件尚未保存，可重试。")
	}
	if err = ctx.Err(); err != nil {
		return staged, err
	}
	if err = f.Sync(); err != nil {
		return staged, errors.New("保存文件失败，请检查磁盘空间。")
	}
	if err = f.Close(); err != nil {
		return staged, errors.New("保存文件失败，请重试。")
	}
	if progress != nil {
		progress(received, res.ContentLength)
	}
	return staged, nil
}
