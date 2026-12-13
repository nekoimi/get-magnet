package model

import "testing"

func TestNormalizeNumber(t *testing.T) {
	for raw, want := range map[string]string{" abc123 ": "ABC-123", "ＡＢＣ＿１２３": "ABC-123", "abc 123": "ABC-123", "ABC-001": "ABC-001", "abc-1": "ABC-1", "abc-001-u": "ABC-001-U", "A-1-2": "A-1-2", "123_456": "123_456", "ab cd-01": "AB CD-01"} {
		if got := NormalizeNumber(raw); got != want || NormalizeNumber(got) != got {
			t.Errorf("%s => %s (want %s)", raw, got, want)
		}
	}
}
