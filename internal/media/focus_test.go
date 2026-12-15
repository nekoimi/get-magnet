package media

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"math/bits"
	"os"
	"testing"

	"github.com/nekoimi/get-magnet/internal/avatar/gfriends"
)

// Opt-in smoke test. No names or images from the application database are used.
func TestGfriendsSample(t *testing.T) {
	if os.Getenv("GET_MAGNET_TEST_AVATAR") != "1" {
		t.Skip("requires opt-in")
	}
	data, e := os.ReadFile(os.Getenv("GFRIENDS_TEST_INDEX"))
	if e != nil {
		t.Fatal(e)
	}
	var tree struct{ Content map[string]map[string]string }
	if e = json.Unmarshal(data, &tree); e != nil {
		t.Fatal(e)
	}
	dir := "0-Hand-Storage"
	file := ""
	for _, v := range tree.Content[dir] {
		if file == "" || v < file {
			file = v
		}
	}
	if file == "" {
		t.Fatal("no sample")
	}
	service := Service{Root: t.TempDir()}
	service.FaceCrop.Store(true)
	c := gfriends.Candidate{Dir: dir, File: file}
	asset, e := service.Fetch(t.Context(), c.URL(), true)
	if e != nil {
		t.Fatal(e)
	}
	if asset.Width != asset.Height || !asset.HasDHash || !service.HasOriginal(FileKey{Hash: asset.Hash, Avatar: true}) {
		t.Fatal("missing saved avatar")
	}
	t.Log(asset.Width, asset.Height, asset.Size)
}
func TestFocusFallbackAndSimilarity(t *testing.T) {
	if _, e := detector(); e != nil {
		t.Fatal(e)
	}
	for _, b := range []image.Rectangle{image.Rect(0, 0, 48, 600), image.Rect(0, 0, 400, 240), image.Rect(0, 0, 260, 420)} {
		src := image.NewRGBA(b)
		side := min(b.Dx(), b.Dy())
		center := image.Rect(0, 0, side, side).Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2))
		if result := focus(src, center); result != center {
			t.Fatal(result)
		}
	}
	a := image.NewGray(image.Rect(0, 0, 240, 240))
	b := image.NewGray(a.Bounds())
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			a.SetGray(x, y, color.Gray{uint8(x)})
			b.SetGray(x, y, color.Gray{uint8(255 - x)})
		}
	}
	h := difference(a, a.Bounds())
	if bits.OnesCount64(uint64(h^difference(b, b.Bounds()))) <= 4 {
		t.Fatal("opposite gradients collapsed")
	}
	if h != difference(a, image.Rect(10, 10, 230, 230)) {
		t.Fatal("crop")
	}
}

func TestLocalDetector(t *testing.T) {
	name := os.Getenv("GET_MAGNET_TEST_FACE")
	if name == "" {
		t.Skip("optional detector sample")
	}
	f, e := os.Open(name)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	src, _, e := image.Decode(f)
	if e != nil {
		t.Fatal(e)
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx()*2, b.Dy()))
	draw.Draw(dst, b, src, b.Min, draw.Src)
	d := min(dst.Bounds().Dx(), dst.Bounds().Dy())
	x := (dst.Bounds().Dx() - d) / 2
	center := image.Rect(x, 0, x+d, d)
	got := focus(dst, center)
	t.Log("single subject", center, got)
	if got.Min.X >= center.Min.X || !got.In(dst.Bounds()) {
		t.Fatal("expected focus left")
	}
	draw.Draw(dst, b.Add(image.Pt(b.Dx(), 0)), src, b.Min, draw.Src)
	if got = focus(dst, center); got != center {
		t.Fatal("multiple subjects", got)
	}
}
