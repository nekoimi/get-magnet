package collect

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
)

type makerBrowser struct{ visited []string }

func (b *makerBrowser) Open(ctx context.Context, age func(bool) error) (browser.Page, func(), error) {
	detail, closeTab, err := (&historyFixture{}).Open(ctx, age)
	return func(raw string, rules browser.Rules) (string, string, error) {
		b.visited = append(b.visited, raw)
		switch len(b.visited) {
		case 1:
			return `<div class="movie-list"><div><a class="box" href="/v/ABC"></a></div></div>
<div class="pagination"><a class="pagination-next" href="?page=2"></a></div>`, raw, nil
		case 2:
			return detail(raw, rules)
		default:
			return `<div class="movie-list"><div class="empty"></div></div>`, raw, nil
		}
	}, closeTab, err
}

func TestFilteredMakerTask(t *testing.T) {
	const raw = "https://javdb.com/makers/6M?f=cnsub"
	r, _ := enrichmentRunner(t)
	b := &makerBrowser{}
	r.Browser, r.Media = b, nil
	s := NewScheduler(r)
	id, err := s.Save(t.Context(), model.Task{Name: "maker", Source: "javdb", URL: raw, Pages: 2})
	if err != nil {
		t.Fatal(err)
	}
	runID, _, err := s.Run(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	run, err := r.DB.Run(t.Context(), runID)
	if err != nil || run.Entry != raw || run.Status != "completed" || run.Added != 1 || run.Page != 2 {
		t.Fatal(run, err)
	}
	if !slices.Equal(b.visited, []string{raw, "https://javdb.com/v/ABC", raw + "&page=2"}) {
		t.Fatal(b.visited)
	}
}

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
