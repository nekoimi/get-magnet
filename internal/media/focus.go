package media

import (
	_ "embed"
	"image"
	"sync"
	"time"

	pigo "github.com/esimov/pigo/core"
	"golang.org/x/image/draw"
)

// Pigo v1.4.6 cascade/facefinder, see facefinder.LICENSE.
//
//go:embed facefinder
var cascade []byte
var detector = sync.OnceValues(func() (*pigo.Pigo, error) { return pigo.NewPigo().Unpack(cascade) })

func focus(src image.Image, fallback image.Rectangle) image.Rectangle {
	start := time.Now()
	classifier, e := detector()
	if e != nil {
		return fallback
	}
	b := src.Bounds()
	d := max(360, b.Dx(), b.Dy())
	w, h := b.Dx()*360/d, b.Dy()*360/d
	if w < 36 || h < 36 || w == h {
		return fallback
	}
	small := image.NewGray(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), src, b, draw.Src, nil)
	params := pigo.CascadeParams{MinSize: 30, MaxSize: min(w, h), ShiftFactor: 0.12, ScaleFactor: 1.15,
		ImageParams: pigo.ImageParams{Pixels: small.Pix, Rows: h, Cols: w, Dim: small.Stride}}
	faces := classifier.ClusterDetections(classifier.RunCascade(params, 0), 0.2)
	if time.Since(start) > 500*time.Millisecond {
		return fallback
	}
	var found *pigo.Detection
	for i, f := range faces {
		if f.Q >= 6 {
			if found != nil {
				return fallback
			}
			found = &faces[i]
		}
	}
	if found == nil {
		return fallback
	}
	side := fallback.Dx()
	left := max(0, min(b.Dx()-side, found.Col*b.Dx()/w-side/2))
	top := max(0, min(b.Dy()-side, found.Row*b.Dy()/h-side*45/100))
	return image.Rect(left, top, left+side, top+side).Add(b.Min)
}

func difference(src image.Image, r image.Rectangle) int64 {
	small := image.NewGray(image.Rect(0, 0, 9, 8))
	draw.BiLinear.Scale(small, small.Bounds(), src, r, draw.Src, nil)
	var hash int64
	for y := range 8 {
		for x := range 8 {
			hash <<= 1
			if small.GrayAt(x, y).Y > small.GrayAt(x+1, y).Y {
				hash |= 1
			}
		}
	}
	return hash
}
