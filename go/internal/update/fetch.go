package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// fetch downloads for the TUF client, which verifies what it returns. A
// package is written to a partial file first, so an interrupted download
// continues where it stopped; metadata is small and read whole.
type fetch struct {
	client   *http.Client
	partials string                  // folder of partial packages ("" for metadata only)
	progress func(done, total int64) // package bytes
	stall    time.Duration           // no data for so long ends the attempt
}

var defaultStall = 30 * time.Second

// DownloadFile implements fetcher.Fetcher.
func (f *fetch) DownloadFile(address string, limit int64, _ time.Duration) ([]byte, error) {
	return f.DownloadFileContext(context.Background(), address, limit)
}

// DownloadFileContext implements fetcher.ContextFetcher.
func (f *fetch) DownloadFileContext(ctx context.Context, address string, limit int64) ([]byte, error) {
	if f.partials == "" || !strings.HasSuffix(address, ".update.zip") {
		res, done, err := f.get(ctx, address, 0)
		if err != nil {
			return nil, err
		}
		defer done()
		return readLimited(res.Body, address, limit)
	}
	return f.resumable(ctx, address, limit)
}

func readLimited(r io.Reader, address string, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, &metadata.ErrDownloadLengthMismatch{Msg: "longer than the signed length: " + address}
	}
	return data, err
}

// get opens address from offset. The returned function ends the request; a
// transfer that stops sending is ended by itself.
func (f *fetch) get(ctx context.Context, address string, offset int64) (*http.Response, func(), error) {
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "ERIDION-Updater")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	stall := f.stall
	if stall == 0 {
		stall = defaultStall
	}
	timer := time.AfterFunc(stall, cancel)
	res, err := f.client.Do(req)
	if err != nil {
		timer.Stop()
		cancel()
		return nil, nil, err
	}
	done := func() { timer.Stop(); cancel(); res.Body.Close() }
	if res.StatusCode != http.StatusOK && !(offset > 0 && res.StatusCode == http.StatusPartialContent) {
		done()
		return nil, nil, &metadata.ErrDownloadHTTP{StatusCode: res.StatusCode, URL: address}
	}
	res.Body = &watched{ReadCloser: res.Body, timer: timer, stall: stall}
	return res, done, nil
}

type watched struct {
	io.ReadCloser
	timer *time.Timer
	stall time.Duration
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.ReadCloser.Read(p)
	if n > 0 {
		w.timer.Reset(w.stall)
	}
	return n, err
}

// partialName is the package's hashed name in the repository, which is the
// same only for the same content.
func partialName(address string) string {
	return filepath.Base(address[strings.LastIndex(address, "/")+1:]) + ".part"
}

func (f *fetch) resumable(ctx context.Context, address string, length int64) ([]byte, error) {
	path := filepath.Join(f.partials, partialName(address))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, storage(err)
	}
	keep := false
	defer func() {
		file.Close()
		if !keep {
			os.Remove(path)
		}
	}()
	at, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, storage(err)
	}
	if at > length {
		at = 0
	}
	if at < length {
		res, done, err := f.get(ctx, address, at)
		var refused *metadata.ErrDownloadHTTP
		if at > 0 && errors.As(err, &refused) && refused.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			at = 0
			res, done, err = f.get(ctx, address, 0)
		}
		if err != nil {
			keep = at > 0
			return nil, err
		}
		defer done()
		if at > 0 && !(res.StatusCode == http.StatusPartialContent && strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", at))) {
			at = 0 // the server sends it from the beginning
			if res.StatusCode == http.StatusPartialContent {
				return nil, &metadata.ErrDownloadHTTP{StatusCode: res.StatusCode, URL: address}
			}
		}
		if err = errors.Join(file.Truncate(at), seek(file, at)); err != nil {
			return nil, storage(err)
		}
		buffer := make([]byte, 256<<10)
		for {
			n, readErr := res.Body.Read(buffer)
			if at+int64(n) > length {
				return nil, &metadata.ErrDownloadLengthMismatch{Msg: "longer than the signed length: " + address}
			}
			if n > 0 {
				if _, err = file.Write(buffer[:n]); err != nil {
					keep = true
					return nil, storage(err)
				}
				at += int64(n)
				if f.progress != nil {
					f.progress(at, length)
				}
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				keep = true
				return nil, readErr
			}
		}
		if at < length {
			keep = true
			return nil, io.ErrUnexpectedEOF
		}
	}
	data := make([]byte, length)
	if _, err = file.ReadAt(data, 0); err != nil {
		return nil, storage(err)
	}
	return data, nil
}

func seek(f *os.File, at int64) error { _, err := f.Seek(at, io.SeekStart); return err }

func storage(err error) error {
	text := "The update could not be stored on this computer."
	if errors.Is(err, syscall.ENOSPC) || diskFull(err) {
		text = "There is not enough free disk space for the update."
	}
	return fail(CodeStorage, text, err)
}
