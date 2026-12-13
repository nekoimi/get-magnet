package store

import (
	"database/sql"
	"fmt"
	"log"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

// CheckNumbers writes only temporary staging rows. The transaction always
// rolls back and does not initialize the schema or start the scheduler.
func (s Store) CheckNumbers() error {
	tx, e := s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	return prepareCatalog(tx, true)
}

// Use the same Go rules during upgrade and ingestion. Buffer one batch only.
func prepareCatalog(tx *sql.Tx, checkOnly bool) error {
	query := "SELECT id,number,links FROM items WHERE id>$1 ORDER BY id LIMIT 1000"
	tables := []string{"number_keys", "link_keys"}
	if checkOnly {
		query = "SELECT id,number,ARRAY[]::text[] FROM items WHERE id>$1 ORDER BY id LIMIT 1000"
		tables = tables[:1]
	}
	if _, e := tx.Exec(`CREATE TEMP TABLE number_keys(id bigint PRIMARY KEY,k text) ON COMMIT DROP;
 CREATE TEMP TABLE link_keys(id bigint,pos int,hash text,url text) ON COMMIT DROP`); e != nil {
		return e
	}
	var after int64
	for {
		rows, e := tx.Query(query, after)
		if e != nil {
			return e
		}
		var batch []model.Item
		for rows.Next() {
			var it model.Item
			if e = rows.Scan(&it.ID, &it.Number, pq.Array(&it.Links)); e != nil {
				rows.Close()
				return e
			}
			it.Number = model.NormalizeNumber(it.Number)
			if it.Number == "" {
				rows.Close()
				return fmt.Errorf("资料 #%d 缺少编号，需先修正", it.ID)
			}
			after = it.ID
			batch = append(batch, it)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		if len(batch) == 0 {
			break
		}
		for _, table := range tables {
			stmt, e := tx.Prepare("COPY " + table + " FROM STDIN")
			if e != nil {
				return e
			}
			for _, it := range batch {
				if table == "number_keys" {
					_, e = stmt.Exec(it.ID, it.Number)
				} else {
					for i, v := range it.Links {
						key := model.LinkHash(v)
						if key == "" {
							key = fmt.Sprintf("legacy:%d:%d", it.ID, i)
						}
						if _, e = stmt.Exec(it.ID, i, key, v); e != nil {
							break
						}
					}
				}
				if e != nil {
					stmt.Close()
					return e
				}
			}
			_, e = stmt.Exec()
			if closeErr := stmt.Close(); e == nil {
				e = closeErr
			}
			if e != nil {
				return e
			}
		}
	}
	rows, e := tx.Query("SELECT k,array_agg(id ORDER BY id) FROM number_keys GROUP BY k HAVING count(*)>1 ORDER BY k")
	if e != nil {
		return e
	}
	defer rows.Close()
	collisions := 0
	for rows.Next() {
		var key, ids string
		if e = rows.Scan(&key, &ids); e != nil {
			return e
		}
		collisions++
		log.Printf("编号预检 %s 将归并资料 %s，保留最早入库记录及全部来源", key, ids)
	}
	if e := rows.Err(); e != nil {
		return e
	}
	log.Printf("编号预检完成，共 %d 组重复编号", collisions)
	return nil
}
