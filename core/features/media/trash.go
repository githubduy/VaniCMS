// The trash: a photo moved to it waits 30 days, then Janitor deletes it with its files. A photo that a page or a
// product uses is never deleted.
package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"time"
)

// trashDays is how long a photo waits in the trash before it is deleted for good.
const trashDays = 30

// Janitor empties the trash once at start and then every hour, until ctx ends.
func Janitor(ctx context.Context, db *sql.DB, dataDir string) {
	sweep := func(t time.Time) {
		if _, err := Purge(ctx, db, dataDir, t.Add(-trashDays*24*time.Hour)); err != nil && ctx.Err() == nil {
			log.Printf("media: emptying the trash: %v", err)
		}
	}
	sweep(time.Now())
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-tick.C:
			sweep(t)
		}
	}
}

// Purge deletes the photos that went to the trash before the given time, with their files, and reports how many it
// deleted. A photo that a page or a product uses is kept.
func Purge(ctx context.Context, db *sql.DB, dataDir string, before time.Time) (int, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, path, variants FROM media
		WHERE deleted_at IS NOT NULL AND deleted_at < ? AND id NOT IN (SELECT media_id FROM media_usage)`,
		before.UTC().Format(timeLayout))
	if err != nil {
		return 0, err
	}
	type gone struct {
		id    int64
		files []string
	}
	var list []gone
	for rows.Next() {
		var g gone
		var path, variants string
		if err := rows.Scan(&g.id, &path, &variants); err != nil {
			rows.Close()
			return 0, err
		}
		var v map[string]string
		_ = json.Unmarshal([]byte(variants), &v)
		g.files = append(g.files, path)
		for _, f := range v {
			g.files = append(g.files, f)
		}
		list = append(list, g)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	for _, g := range list {
		for _, f := range g.files {
			if p, ok := safePath(dataDir, f); ok {
				_ = os.Remove(p) // a file that is already gone is fine
			}
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM media WHERE id = ?`, g.id); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}
