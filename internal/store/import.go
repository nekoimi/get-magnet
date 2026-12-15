package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source"
)

// Import reads legacy records without updating their download state.
func (s Store) Import(ctx context.Context, out io.Writer, sources source.Registry) error {
	// The legacy container stored local Shanghai time in timestamp columns.
	// Preserve the original instant if a deployment already uses timestamptz.
	rows, err := s.QueryContext(ctx, `
		SELECT id, coalesce(origin,''), coalesce(number,''), coalesce(title,''),
			coalesce(actress0,''), coalesce(raw_url_host,''), coalesce(raw_url_path,''),
			coalesce(optimal_link,''), coalesce(links::text,''),
			CASE WHEN pg_typeof(created_at) = 'timestamp'::regtype
				THEN created_at::timestamp AT TIME ZONE 'Asia/Shanghai'
				ELSE created_at::timestamptz END
		FROM magnets ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var total, added, updated, dups, rejected int
	for rows.Next() {
		var id int64
		var it model.Item
		var host, path, optimal, links, names string
		var stamp *time.Time
		if err = rows.Scan(&id, &it.Origin, &it.Number, &it.Title, &names, &host, &path, &optimal, &links, &stamp); err != nil {
			return err
		}
		total++
		if stamp == nil || stamp.IsZero() || (links != "" && json.Unmarshal([]byte(links), &it.Links) != nil) {
			fmt.Fprintf(out, "id=%d 时间或链接列表格式无效\n", id)
			rejected++
			continue
		}
		for _, raw := range strings.Split(names, ",") {
			if name := strings.TrimSpace(raw); name != "" {
				it.ActorRefs = append(it.ActorRefs, model.ActorRef{Name: name})
			}
		}
		it.Created = *stamp
		it.Links = append([]string{optimal}, it.Links...)
		it.URL = strings.TrimRight(host, "/") + "/" + strings.TrimLeft(path, "/")
		for _, src := range sources {
			if strings.EqualFold(it.Origin, src.Info().Name) {
				it.Origin = src.Info().Name
				it.Path, _ = src.Identity(it.URL)
				break
			}
		}
		res, err := s.Ingest(ctx, it, 0)
		switch {
		case errors.Is(err, ErrConflict) || errors.Is(err, model.ErrInvalid):
			fmt.Fprintf(out, "id=%d %s\n", id, err)
			rejected++
		case err != nil:
			return err
		case res.Updated:
			updated++
		case res.Added:
			added++
		default:
			dups++
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	fmt.Fprintf(out, "总计 %d，新增 %d，补充 %d，重复 %d，待核对 %d\n", total, added, updated, dups, rejected)
	return nil
}
