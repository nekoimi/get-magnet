package profile

import (
	"os"
	"strings"
	"testing"
)

func TestAVBase(t *testing.T) {
	site, _ := Resolve("avbase")
	base := site.base
	fixture := `<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{
 "talent":{"id":21,"primary":{"name":"甲","ruby":"かな","image_url":"https://pics.dmm.co.jp/test.jpg"},"actors":[{"name":"旧名"}],"profile":"简介","meta":{"basic_info":{"birthday":"1990-08-09","height":"162.5","bust":84,"waist":"?","hip":"88cm","blood_type":"A型","cup":"c","prefectures":"大阪","hobby":"旅行"}}},
 "talents":[{"id":21,"primary":{"name":"甲"}},{"id":22,"primary":{"name":"甲"}}],
 "works":[{"work_id":"abc01","actors":[{"talent":{"id":21}}]},{"work_id":"ABC-01","actors":[{"talent":{"id":21}}]},
 {"work_id":"X-1","actors":[{"talent":{"id":21}},{"talent":{"id":22}}]}]}}}</script>`
	result, e := parse(strings.NewReader(fixture), site.URL("甲"))
	if e != nil || len(result) != 2 || len(result[0].Solo) != 1 || result[0].Solo[0] != "ABC-01" || len(result[1].Solo) != 0 {
		t.Fatal(result, e)
	}
	a := result[0]
	if a.AvatarURL != "https://pics.dmm.co.jp/test.jpg" || a.Biography != "简介" || a.Info.Height == nil || *a.Info.Height != 162.5 || a.Info.BloodType != "A" || a.Info.Hip == nil || *a.Info.Hip != 88 || a.Info.Waist != nil || a.Info.Birthplace != "大阪" || a.Aliases[0] != "旧名" {
		t.Fatal(a)
	}
	if _, e = parse(strings.NewReader("<html></html>"), site.URL("甲")); e == nil {
		t.Fatal("invalid page")
	}
	for _, raw := range []string{"http://www.avbase.net/talents/a", "https://www.avbase.net@other.test/talents/a", base + "..", base + "a%2Fb", base + "%252F", "https://www.avbase.net/api/test"} {
		if _, err := site.Canonical(raw); err == nil {
			t.Fatal(raw)
		}
	}
	if v, e := site.Canonical(base + "甲?q=x&page=3"); e != nil || v != site.URL("甲") {
		t.Fatal(v, e)
	}
}
func TestCapturedAVBase(t *testing.T) {
	path := os.Getenv("AVBASE_SAMPLE")
	if path == "" {
		t.Skip("optional public HTML fixture")
	}
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	result, e := parse(f, "")
	if e != nil || len(result) == 0 || result[0].Info.Height == nil || len(result[0].Solo) == 0 {
		t.Fatal(e)
	}
	t.Log("parsed profiles", len(result), "single-performer credits", len(result[0].Solo))
}
