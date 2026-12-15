package model

// MagnetRank compares whole observations. Never combine tags from two rows.
func (m LinkInfo) MagnetRank() int {
	quality := 3
	switch {
	case m.HD && m.Subtitle:
		quality = 0
	case m.HD:
		quality = 1
	case m.Subtitle:
		quality = 2
	}
	return quality*10 + m.Preference
}
