package translation

import (
	"regexp"
	"strings"
	"unicode"
)

// Some compatible providers put a refusal in content and still return "stop".
// Recognize common refusal openings, rather than keywords in the source material.
// This is a conservative heuristic, not a complete classification of model output.
var refusalOpenings = []*regexp.Regexp{
	regexp.MustCompile(`^(?:(?:很|非常)?(?:抱歉|对不起|對不起)[\s，,。.!！:：]*)?(?:我|本模型)(?:目前|暂时|暫時)?(?:不能|无法|無法|不可以|不会|不會)(?:(?:为|為)(?:你|您))?(?:直接)?(?:翻译|翻譯|提供|协助|協助|帮助|幫助|处理|處理|完成|执行|執行|满足|滿足)`),
	regexp.MustCompile(`(?i)^(?:(?:i(?:['’]m| am)\s+)?sorry[\s,.!:;—-]*)?(?:but[\s,]+)?i\s+(?:cannot|can['’]t|can\s+not|won['’]t|will\s+not|am\s+unable\s+to|am\s+not\s+able\s+to)\s+(?:directly\s+)?(?:translate|provide|assist|help|process|fulfill|comply)\b`),
	regexp.MustCompile(`^(?:很|非常)?(?:抱歉|对不起|對不起)[\s，,。.!！:：]*(?:这|這|该|該|此)(?:段|个|個|类|類)?(?:内容|內容|文本|请求|請求).{0,100}(?:不能|无法|無法|不予)(?:翻译|翻譯|处理|處理)`),
}

func refusedText(value string) bool {
	// Headings, blockquotes and emphasis frequently wrap refusal text.
	opening := strings.TrimLeftFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("#>*_`~\"'“”‘’", r)
	})
	for _, pattern := range refusalOpenings {
		if pattern.MatchString(opening) {
			return true
		}
	}
	return false
}
