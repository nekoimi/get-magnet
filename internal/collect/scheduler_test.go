package collect

import (
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
)

func TestPreview(t *testing.T) {
	for _, invalid := range []string{"", "@daily", "0 30 * * *", "0 3 31 2 *", "0 0 3 * * *"} {
		if _, err := Preview(invalid); err == nil {
			t.Fatalf("invalid: %q", invalid)
		}
	}
	times, err := Preview("5 3 * * *")
	if err != nil || len(times) != 3 {
		t.Fatal(times, err)
	}
	for i, at := range times {
		_, offset := at.Zone()
		if offset != 8*3600 || at.Hour() != 3 || at.Minute() != 5 || (i > 0 && at.Sub(times[i-1]) != 24*time.Hour) {
			t.Fatal(times)
		}
	}
}

func TestRequest(t *testing.T) {
	r := Runner{Sources: source.NewRegistry(javdb.Source{})}
	for _, input := range []Request{{}, {Source: "missing", CategoryID: 1, URL: javdb.Default}, {Source: "javdb", CategoryMode: "fixed", URL: javdb.Default}, {Source: "javdb", CategoryID: 1, URL: javdb.Default, Pages: 21}} {
		if _, _, err := r.Validate(input); err == nil {
			t.Fatal(input)
		}
	}
}
