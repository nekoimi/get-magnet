package javdb

import (
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/model"
)

func preferred(a, b model.LinkInfo) bool {
	if a.LTX != b.LTX {
		return a.LTX
	}
	return a.MagnetRank() < b.MagnetRank()
}

func parseMagnets(doc *goquery.Document, it *model.Item) {
	suffixes := []string{"-UC.", "-C.", "-U.", "-UNCENSORED-HD.", "-AI."}
	var hashes []string
	links := make(map[string]string)
	doc.Find("#magnets-content > .item a[href]").Each(func(_ int, a *goquery.Selection) {
		link := strings.TrimSpace(a.AttrOr("href", ""))
		hash, filename := model.ParseLink(link)
		if hash == "" {
			return
		}
		// Some layouts put the tags next to the anchor. Only use row-wide
		// metadata if it unambiguously belongs to one download.
		row := a.Closest(".item")
		if row.Find("a[href^='magnet:'], a[href^='ed2k:']").Length() != 1 {
			row = a
		}
		info := model.LinkInfo{Name: strings.TrimSpace(row.Find(".name").Text()), Size: strings.TrimSpace(row.Find(".meta").Text()), Preference: len(suffixes)}
		name := strings.ToUpper(info.Name)
		// The marker can also be plain text following the filename.
		info.LTX = strings.Contains(name, "LTX") || strings.Contains(strings.ToUpper(a.Text()), "LTX") ||
			strings.Contains(strings.ToUpper(filename), "LTX")
		for i, s := range suffixes {
			if strings.Contains(name, s) {
				info.Preference = i
				break
			}
		}
		row.Find(".tag").Each(func(_ int, tag *goquery.Selection) {
			label := strings.ToUpper(strings.TrimSpace(tag.Text()))
			info.LTX = info.LTX || strings.Contains(label, "LTX")
			switch label {
			case "高清", "高畫質", "HD":
				info.HD = true
			case "字幕", "中文字幕", "SUBTITLE", "CNSUB":
				info.Subtitle = true
			}
		})
		if old, ok := it.LinkDetails[hash]; ok {
			if !preferred(info, old) {
				return
			}
		} else {
			hashes = append(hashes, hash)
		}
		links[hash] = link
		it.LinkDetails[hash] = info
	})
	sort.SliceStable(hashes, func(i, j int) bool {
		return preferred(it.LinkDetails[hashes[i]], it.LinkDetails[hashes[j]])
	})
	for _, hash := range hashes {
		it.Links = append(it.Links, links[hash])
	}
}
