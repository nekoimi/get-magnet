// Package media stores sanitized, content-addressed JPEG files outside the web root.
package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/nekoimi/get-magnet/internal/avatar/gfriends"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const MaxBytes = 8 << 20

var ErrRestricted = errors.New("图片来源限制访问，请稍后重试")
var ErrInvalid = errors.New("图片无效、过小或超出限制")
var cdn = regexp.MustCompile(`^c[0-9]+\.jdbstatic\.com$`)
var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Service struct {
	FaceCrop atomic.Bool
	// Hold a read lock from the first write until its database reference is committed.
	Files     sync.RWMutex
	Root      string
	Transport http.RoundTripper
}
type Asset struct {
	DHash               int64
	HasDHash            bool
	Hash                string
	Width, Height, Size int
}

func allowed(raw string) bool {
	if gfriends.Allowed(raw) {
		return true
	}
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 2048 || u.User != nil || u.Scheme != "https" || u.RawPath != "" || u.Fragment != "" || strings.Contains(u.Path, "..") {
		return false
	}
	switch {
	case cdn.MatchString(u.Host) || u.Host == "javdb.com" || u.Host == "jdbstatic.com":
		return strings.HasPrefix(u.Path, "/covers/") || strings.HasPrefix(u.Path, "/avatars/")
	case u.Host == "pics.dmm.co.jp" || u.Host == "pics.dmm.com" || u.Host == "www.avbase.net" || u.Host == "cdn.avbase.net":
		return u.Path != "" && !strings.Contains(strings.ToLower(u.Path), "noimage")
	}
	return false
}

func (s *Service) Fetch(ctx context.Context, raw string, avatar bool) (Asset, error) {
	if !allowed(raw) {
		return Asset{}, errors.New("图片来源不支持")
	}
	client := http.Client{Transport: s.Transport, Timeout: 12 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if gfriends.Allowed(raw) || len(via) > 2 || !allowed(req.URL.String()) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil {
		return Asset{}, ErrInvalid
	}
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp")
	resp, e := client.Do(req)
	if e != nil {
		return Asset{}, errors.New("无法连接图片来源")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 || resp.StatusCode == 403 {
		return Asset{}, ErrRestricted
	}
	if resp.StatusCode != 200 {
		return Asset{}, fmt.Errorf("图片来源返回 HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > MaxBytes {
		return Asset{}, ErrInvalid
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if e != nil {
		return Asset{}, ErrInvalid
	}
	return s.Save(b, avatar)
}

func (s *Service) Save(b []byte, avatar bool) (Asset, error) {
	return s.save(b, avatar, true)
}

// Local artwork may intentionally use a limited palette.
func (s *Service) SaveUpload(b []byte, avatar bool) (Asset, error) {
	return s.save(b, avatar, false)
}

func (s *Service) save(b []byte, avatar, fromSite bool) (Asset, error) {
	if len(b) > MaxBytes {
		return Asset{}, ErrInvalid
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || (format != "jpeg" && format != "png" && format != "webp") || min(cfg.Width, cfg.Height) < 48 || max(cfg.Width, cfg.Height) > 8192 || cfg.Width*cfg.Height > 16_000_000 || (!avatar && max(cfg.Width, cfg.Height) < 180) {
		return Asset{}, ErrInvalid
	}
	src, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		return Asset{}, ErrInvalid
	}
	if fromSite {
		// Ignore empty placeholders and incomplete browser captures.
		colors := map[uint32]bool{}
		for y := 0; y < cfg.Height && len(colors) < 64; y += max(1, cfg.Height/48) {
			for x := 0; x < cfg.Width; x += max(1, cfg.Width/48) {
				r, g, b, a := src.At(x, y).RGBA()
				if a > 32767 {
					colors[(r>>8)<<16|(g>>8)<<8|b>>8] = true
				}
			}
		}
		if len(colors) < 64 {
			return Asset{}, ErrInvalid
		}
	}
	rect := src.Bounds()
	limit := 1600
	if avatar {
		limit = 320
		d := min(rect.Dx(), rect.Dy())
		left, top := (rect.Dx()-d)/2, (rect.Dy()-d)/2
		rect = image.Rect(left, top, left+d, top+d)
		if fromSite && s.FaceCrop.Load() {
			rect = focus(src, rect)
		}
	}
	full, dim, e := encode(src, rect, limit)
	if e != nil {
		return Asset{}, ErrInvalid
	}
	a := Asset{Hash: fmt.Sprintf("%x", sha256.Sum256(full)), Width: dim.X, Height: dim.Y, Size: len(full)}
	if avatar {
		h := difference(src, rect)
		a.DHash = h
		a.HasDHash = true
	}
	if !avatar {
		thumb, _, e := encode(src, rect, 360)
		if e != nil {
			return Asset{}, ErrInvalid
		}
		if e = s.write(a.Hash, false, true, thumb); e != nil {
			return Asset{}, e
		}
	}
	return a, s.write(a.Hash, avatar, false, full)
}

func encode(src image.Image, rect image.Rectangle, limit int) ([]byte, image.Point, error) {
	d := max(limit, rect.Dx(), rect.Dy())
	size := image.Pt(max(1, rect.Dx()*limit/d), max(1, rect.Dy()*limit/d))
	dst := image.NewRGBA(image.Rectangle{Max: size})
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, rect, draw.Src, nil)
	var out bytes.Buffer
	e := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85})
	return out.Bytes(), size, e
}

func (s *Service) path(hash string, avatar, thumb bool) string {
	dir, suffix := "covers", ".jpg"
	if avatar {
		dir = "avatars"
	} else if thumb {
		suffix = ".thumb.jpg"
	}
	return filepath.Join(s.Root, dir, hash[:2], hash+suffix)
}
func (s *Service) Open(hash string, avatar, thumb bool) (*os.File, error) {
	if !digest.MatchString(hash) {
		return nil, os.ErrNotExist
	}
	return os.Open(s.path(hash, avatar, thumb))
}
func (s *Service) write(hash string, avatar, thumb bool, data []byte) error {
	path := s.path(hash, avatar, thumb)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	if st, e := os.Stat(path); e == nil && st.Size() == int64(len(data)) {
		return nil
	}
	f, e := os.CreateTemp(dir, ".partial-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
