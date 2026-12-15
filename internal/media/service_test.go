package media

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestImages(t *testing.T) {
	svc := Service{Root: t.TempDir()}
	var input bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1800, 900))
	if e := png.Encode(&input, img); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.Save(input.Bytes(), false); e == nil {
		t.Fatal("blank image")
	}
	img.Set(500, 450, color.White)
	input.Reset()
	if err := png.Encode(&input, img); err != nil {
		t.Fatal(err)
	}
	if _, e := svc.SaveUpload(input.Bytes(), true); e != nil {
		t.Fatal(e)
	}
	for y := range 900 {
		for x := range 1800 {
			img.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 100, 255})
		}
	}
	input.Reset()
	if e := png.Encode(&input, img); e != nil {
		t.Fatal(e)
	}
	cover, e := svc.Save(input.Bytes(), false)
	if e != nil || cover.Width != 1600 || cover.Height != 800 {
		t.Fatal(cover, e)
	}
	file, e := svc.Open(cover.Hash, false, true)
	if e != nil {
		t.Fatal(e)
	}
	defer file.Close()
	cfg, e := jpeg.DecodeConfig(file)
	if e != nil || cfg.Width != 360 || cfg.Height != 180 {
		t.Fatal(cfg, e)
	}
	avatar, e := svc.Save(input.Bytes(), true)
	if e != nil || avatar.Width != 320 || avatar.Height != 320 {
		t.Fatal(avatar, e)
	}
	again, e := svc.Save(input.Bytes(), true)
	if e != nil || again != avatar {
		t.Fatal(e, again)
	}
	if _, e = svc.Open("../", false, false); e == nil {
		t.Fatal("bad path")
	}
	for _, raw := range []string{"https://x.test/covers/a.jpg", "http://javdb.com/covers/x", "https://javdb.com:888/covers/a", "https://javdb.com@other.test/covers/x", "https://c1.jdbstatic.com/covers/../x"} {
		if allowed(raw) {
			t.Fatal(raw)
		}
	}
	calls := 0
	svc.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://example.org/img.jpg"}}, Body: io.NopCloser(bytes.NewReader(nil))}, nil
	})
	if _, e = svc.Fetch(t.Context(), "https://c1.jdbstatic.com/covers/x.jpg", false); e == nil || calls != 1 {
		t.Fatal(e, calls)
	}
}
