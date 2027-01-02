// Package media stores sanitized, content-addressed JPEG files outside the web root.
package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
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

	"github.com/nekoimi/get-magnet/internal/avatar/gfriends"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const MaxBytes = 8 << 20

type imageSource uint8

const (
	siteImage imageSource = iota
	localUpload
	gfriendsAvatar
)

func (source imageSource) maxBytes() int {
	if source == gfriendsAvatar {
		return 16 << 20
	}
	return MaxBytes
}

var ErrRestricted = errors.New("图片来源限制访问，请稍后重试")
var ErrInvalid = errors.New("图片无效")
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

func allowed(raw string, avatar bool) bool {
	if avatar && gfriends.Allowed(raw) {
		return true
	}
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 2048 || u.User != nil || u.Scheme != "https" || u.RawPath != "" || u.Fragment != "" || strings.Contains(u.Path, "..") {
		return false
	}
	switch {
	case cdn.MatchString(u.Host) || u.Host == "javdb.com" || u.Host == "jdbstatic.com":
		return !avatar && strings.HasPrefix(u.Path, "/covers/")
	case u.Host == "pics.dmm.co.jp" || u.Host == "pics.dmm.com" || u.Host == "www.avbase.net" || u.Host == "cdn.avbase.net":
		return u.Path != "" && !strings.Contains(strings.ToLower(u.Path), "noimage")
	}
	return false
}

func (s *Service) Fetch(ctx context.Context, raw string, avatar bool) (Asset, error) {
	if !allowed(raw, avatar) {
		return Asset{}, errors.New("图片来源不支持")
	}
	source, timeout := siteImage, 12*time.Second
	if avatar && gfriends.Allowed(raw) {
		source, timeout = gfriendsAvatar, 60*time.Second
	}
	client := http.Client{Transport: s.Transport, Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if source == gfriendsAvatar || len(via) > 2 || !allowed(req.URL.String(), avatar) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil {
		return Asset{}, fmt.Errorf("%w，下载地址格式错误", ErrInvalid)
	}
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp")
	resp, e := client.Do(req)
	if e != nil {
		return Asset{}, errors.New("无法连接图片来源")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 || resp.StatusCode == 403 || resp.StatusCode == 401 {
		return Asset{}, fmt.Errorf("HTTP %d · %w", resp.StatusCode, ErrRestricted)
	}
	if resp.StatusCode != 200 {
		return Asset{}, fmt.Errorf("图片来源返回 HTTP %d", resp.StatusCode)
	}
	limit := source.maxBytes()
	if resp.ContentLength > int64(limit) {
		return Asset{}, fmt.Errorf("%w，文件为 %d 字节，超过 %d MiB", ErrInvalid, resp.ContentLength, limit>>20)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if e != nil {
		return Asset{}, fmt.Errorf("%w，下载未完成", ErrInvalid)
	}
	return s.save(b, avatar, source)
}

func (s *Service) Save(b []byte, avatar bool) (Asset, error) {
	return s.save(b, avatar, siteImage)
}

// Local artwork may intentionally use a limited palette.
func (s *Service) SaveUpload(b []byte, avatar bool) (Asset, error) {
	return s.save(b, avatar, localUpload)
}

func (s *Service) save(b []byte, avatar bool, source imageSource) (Asset, error) {
	if limit := source.maxBytes(); len(b) > limit {
		return Asset{}, fmt.Errorf("%w，文件超过 %d MiB", ErrInvalid, limit>>20)
	}
	if len(b) == 0 {
		return Asset{}, fmt.Errorf("%w，文件为空", ErrInvalid)
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || (format != "jpeg" && format != "png" && format != "webp") {
		kind, _, _ := strings.Cut(http.DetectContentType(b), ";")
		return Asset{}, fmt.Errorf("%w，无法识别或文件损坏（%s，仅支持 JPEG、PNG、WebP）", ErrInvalid, kind)
	}
	// Gfriends publishes full-resolution JPEG portraits. Keep the lower
	// pixel budget for formats that can decode to 16-bit RGBA.
	maxPixels := 16_000_000
	if source == gfriendsAvatar && format == "jpeg" {
		maxPixels = 25_000_000
	}
	switch {
	case min(cfg.Width, cfg.Height) < 48:
		return Asset{}, fmt.Errorf("%w，尺寸 %d×%d，短边至少 48 像素", ErrInvalid, cfg.Width, cfg.Height)
	case max(cfg.Width, cfg.Height) > 8192:
		return Asset{}, fmt.Errorf("%w，尺寸 %d×%d，长边超过 8192 像素", ErrInvalid, cfg.Width, cfg.Height)
	case cfg.Width*cfg.Height > maxPixels:
		return Asset{}, fmt.Errorf("%w，尺寸 %d×%d，超过 %d 万像素", ErrInvalid, cfg.Width, cfg.Height, maxPixels/10_000)
	case !avatar && max(cfg.Width, cfg.Height) < 180:
		return Asset{}, fmt.Errorf("%w，尺寸 %d×%d，封面长边至少 180 像素", ErrInvalid, cfg.Width, cfg.Height)
	}
	src, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		return Asset{}, fmt.Errorf("%w，%s 解码失败（%d×%d）", ErrInvalid, format, cfg.Width, cfg.Height)
	}
	fromSite := source != localUpload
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
			return Asset{}, fmt.Errorf("%w，疑似占位图或未加载完（%d×%d，采样颜色 %d 种，至少 64 种）", ErrInvalid, cfg.Width, cfg.Height, len(colors))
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
		return Asset{}, fmt.Errorf("%w，JPEG 编码失败", ErrInvalid)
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
			return Asset{}, fmt.Errorf("%w，缩略图编码失败", ErrInvalid)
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
