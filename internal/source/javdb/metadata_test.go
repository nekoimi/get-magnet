package javdb

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestFilmFields(t *testing.T) {
	for _, test := range [][3]string{{"日期", "时长", "导演"}, {"發行日期", "時長", "導演"}, {"Released Date", "Duration", "Director"}} {
		row := func(label, value string) string {
			return `<div class="panel-block"><strong>` + label + `：</strong><span class="value">` + value + `</span></div>`
		}
		d, e := goquery.NewDocumentFromReader(strings.NewReader(`<div class="movie-panel-info">` + row(test[0], "2025/1/02") + row(test[1], "91 min") + row(test[2], "<a>甲</a><a>乙</a><a>乙</a>") + row("評分", "4.5分 1,200人") + row("Tags", "a,b") + row("Maker", "Studio") + row("Label", "Label") + "</div>"))
		if e != nil {
			t.Fatal(e)
		}
		m, x := filmFields(d)
		if len(m) != 6 || m["release_date"] != "2025-01-02" || m["runtime_minutes"] != "91" || m["directors"] != "甲\n乙" || x["votes"] != "1200" {
			t.Fatal(m, x)
		}
	}
}
