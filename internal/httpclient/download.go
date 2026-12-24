package httpclient

import (
	"bufio"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"strings"
	"time"
)

// Download options. A zero Timeout means two minutes, or more if the client
// waits longer.
type Download struct {
	MaxBytes     int64
	AllowedHosts []string // redirect targets beside the base host
	Gunzip       bool
	Timeout      time.Duration
}

// counted caps what comes in and keeps the first error of the source.
type counted struct {
	r      io.Reader
	n, max int64
	err    error
}

var errOverCap = errors.New("over the cap")

func (s *counted) Read(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	n, err := s.r.Read(p)
	s.n += int64(n)
	if s.n > s.max {
		err, n = errOverCap, 0
	}
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return n, err
}

// unlink removes a file, never a directory, as os.unlink does.
func unlink(path string) {
	if info, err := os.Lstat(path); err == nil && !info.IsDir() {
		os.Remove(path)
	}
}

// Download streams a GET to dest and follows redirects only to the allowed
// hosts. The token goes only to the base host. With Gunzip, the file holds the
// unpacked bytes, and both sizes are capped. It returns the bytes received and
// written. A failure removes dest.
func (c *Client) Download(path, dest string, d Download) (received, written int64, err error) {
	target, err := c.URL(path, nil)
	if err != nil {
		return 0, 0, err
	}
	hosts := []string{c.host}
	for _, h := range d.AllowedHosts {
		hosts = append(hosts, strings.ToLower(h))
	}
	if d.Timeout == 0 {
		d.Timeout = max(c.o.Timeout, 120*time.Second)
	}
	resp, err := c.send("GET", target, nil, "application/vnd.github+json", true, hosts, d.Timeout)
	if err != nil {
		return 0, 0, err
	}
	what := "GET " + pathOnly(target)
	defer func() {
		resp.Body.Close()
		if err != nil {
			unlink(dest)
		}
	}()
	if n, ok := declaredLength(resp); ok && n > d.MaxBytes {
		return 0, 0, c.failf("%s: download is %d bytes, over the cap of %d", what, n, d.MaxBytes)
	}
	out, err := os.Create(dest)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if closing := out.Close(); err == nil && closing != nil {
			err = closing
			unlink(dest)
		}
	}()
	source := &counted{r: resp.Body, max: d.MaxBytes}
	if d.Gunzip {
		written, err = c.gunzip(out, source, d.MaxBytes, what)
	} else {
		written, err = io.CopyBuffer(struct{ io.Writer }{out}, source, make([]byte, chunkSize))
	}
	// The source says why it stopped better than whatever read from it.
	switch {
	case errors.Is(source.err, errOverCap):
		err = c.failf("%s: download is over the cap of %d bytes", what, d.MaxBytes)
	case source.err != nil:
		err = c.failf("%s: read failed (%s)", what, errorName(source.err))
	}
	if err != nil {
		return 0, 0, err
	}
	return source.n, written, nil
}

// gunzip unpacks exactly one gzip member. A gzip bomb stops at limit+1 bytes.
func (c *Client) gunzip(out io.Writer, source io.Reader, limit int64, what string) (int64, error) {
	broken := func(err error) error {
		var disk *os.PathError
		switch {
		case errors.As(err, &disk):
			return err
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return c.failf("%s: the gzip stream is truncated", what)
		}
		return c.failf("%s: not a valid gzip stream", what)
	}
	buffered := bufio.NewReaderSize(source, chunkSize) // gzip reads no further than it needs
	// Go ignores the reserved flag bits; zlib refuses them.
	// zlib also names a wrong start at once; Go would call a short body truncated.
	head, _ := buffered.Peek(4)
	if len(head) >= 2 && (head[0] != 0x1f || head[1] != 0x8b) || len(head) == 4 && head[3]&0xe0 != 0 {
		return 0, c.failf("%s: not a valid gzip stream", what)
	}
	unpacked, err := gzip.NewReader(buffered)
	if err != nil {
		return 0, broken(err)
	}
	unpacked.Multistream(false)
	written, err := io.Copy(out, io.LimitReader(unpacked, limit+1))
	if written > limit {
		return 0, c.failf("%s: unpacked size is over the cap", what)
	}
	if err != nil {
		return 0, broken(err)
	}
	if _, err := buffered.Peek(1); err == nil {
		return 0, c.failf("%s: data follows the gzip stream", what)
	}
	return written, nil
}
