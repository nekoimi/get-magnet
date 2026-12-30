package model

import (
	"strings"
	"testing"
)

func TestED2KFileLinks(t *testing.T) {
	const hash = "abcdef0123456789abcdef0123456789"
	const raw = "ed2k://|file|example%20LTX.mp4|1234|" + hash + "|/"
	key, name := ParseLink(raw)
	if key != "ed2k:"+strings.ToUpper(hash) || name != "example LTX.mp4" {
		t.Fatal(key, name)
	}
	const torrent = "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
	links := UniqueLinks([]string{raw, "ED2K://|file|other|1234|" + strings.ToUpper(hash) + "|h=extra|/", torrent})
	if len(links) != 2 || links[0] != raw || links[1] != torrent {
		t.Fatal(links)
	}
	for _, bad := range []string{"ed2k://example", strings.Replace(raw, "file", "server", 1),
		strings.Replace(raw, hash, "bad", 1), strings.Replace(raw, hash, strings.Repeat("z", 32), 1),
		strings.Replace(raw, "1234", "0", 1), strings.Replace(raw, "1234", "NaN", 1),
		strings.TrimSuffix(raw, "|/"), strings.Replace(raw, "example", "a\nb", 1)} {
		if LinkHash(bad) != "" {
			t.Fatal("invalid ED2K accepted", bad)
		}
	}
}
