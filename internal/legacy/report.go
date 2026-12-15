package legacy

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

type summary struct {
	Mode     Mode   `json:"mode"`
	Status   string `json:"status"`
	Total    int    `json:"total"`
	Selected int    `json:"javdb"`
	Excluded int    `json:"excluded"`
	Rejected int    `json:"rejected"`
	Items    int    `json:"items"`
	Sources  int    `json:"sources"`
	Links    int    `json:"links"`
	NoActors int    `json:"without_actors"`
	Fallback int    `json:"fallback_links"`
	Admins   int    `json:"admins"`
	Verified int    `json:"verified_items"`
}

func (p *plan) writeSummary(dir string) error {
	data, err := json.MarshalIndent(p.summary, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "summary.json"), append(data, '\n'), 0600)
}

// Only IDs and fixed status/reason labels go to disk. Never export URLs,
// credentials, titles or other user-controlled fields into a spreadsheet.
func (p *plan) report(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, name := range []string{"records.csv", "rejected.csv"} {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}
		w := csv.NewWriter(f)
		_ = w.Write([]string{"legacy_id", "item_id", "source_id", "status", "reason"})
		for _, r := range p.records {
			e := r.source
			if (e == nil) != (name == "rejected.csv") {
				continue
			}
			row := []string{strconv.FormatInt(r.id, 10), "", "", "rejected", r.reason}
			if e != nil {
				row[3] = "primary"
				if r.id != p.films[e.Number].ID {
					row[3] = "merged"
				}
				if e.sourceID > 0 && p.Status != "failed" {
					row[1] = strconv.FormatInt(e.itemID, 10)
					row[2] = strconv.FormatInt(e.sourceID, 10)
				}
			}
			_ = w.Write(row)
		}
		w.Flush()
		if err = f.Close(); err != nil {
			return err
		}
		if err = w.Error(); err != nil {
			return err
		}
	}
	fmt.Printf("报告目录 %s，已核对影片 %d\n", dir, p.Verified)
	return p.writeSummary(dir)
}
