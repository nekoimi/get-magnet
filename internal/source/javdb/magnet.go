package javdb

import (
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/model"
)

func parseMagnets(doc *goquery.Document, it *model.Item) {
	suffixes := []string{"-UC.", "-C.", "-U.", "-UNCENSORED-HD.", "-AI."}
	var hashes []string
	links := make(map[string]string)
	doc.Find("#magnets-content > .item > div > a[href]").Each(func(_ int, a *goquery.Selection) {
		link := strings.TrimSpace(a.AttrOr("href", ""))
		hash := model.LinkHash(link)
		if hash == "" {
			return
		}
		info := model.LinkInfo{Name: strings.TrimSpace(a.Find(".name").Text()), Size: strings.TrimSpace(a.Find(".meta").Text()), Preference: len(suffixes)}
		name := strings.ToUpper(info.Name)
		for i, s := range suffixes {
			if strings.Contains(name, s) {
				info.Preference = i
				break
			}
		}
		a.Find(".tag").Each(func(_ int, tag *goquery.Selection) {
			switch strings.ToUpper(strings.TrimSpace(tag.Text())) {
			case "高清", "高畫質", "HD":
				info.HD = true
			case "字幕", "中文字幕", "SUBTITLE", "CNSUB":
				info.Subtitle = true
			}
		})
		if old, ok := it.LinkDetails[hash]; ok {
			if old.MagnetRank() <= info.MagnetRank() {
				return
			}
		} else {
			hashes = append(hashes, hash)
		}
		links[hash] = link
		it.LinkDetails[hash] = info
	})
	sort.SliceStable(hashes, func(i, j int) bool {
		return it.LinkDetails[hashes[i]].MagnetRank() < it.LinkDetails[hashes[j]].MagnetRank()
	})
	for _, hash := range hashes {
		it.Links = append(it.Links, links[hash])
	}
}
