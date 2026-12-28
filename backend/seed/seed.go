// Package seed charge le contenu éditorial de départ. Relançable : ce qui existe déjà est laissé tel quel.
package seed

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"kizuna/backend/internal/admin"
	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/store"
)

//go:embed content.json
var content []byte

func Load(ctx context.Context, db *pgxpool.Pool, now time.Time) (works, questions int, err error) {
	var c struct {
		Works []struct {
			Slug      string   `json:"slug"`
			Kind      string   `json:"kind"`
			Title     string   `json:"title"`
			Alt       []string `json:"alt_titles"`
			Authors   []string `json:"authors"`
			Genres    []string `json:"genres"`
			StartYear int      `json:"start_year"`
		} `json:"works"`
		Questions []admin.Input `json:"questions"`
	}
	if err := json.Unmarshal(content, &c); err != nil {
		return 0, 0, err
	}
	for _, w := range c.Works {
		tag, err := db.Exec(ctx, `INSERT INTO works (id, slug, kind, title, alt_titles, authors, genres, start_year, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT (slug) DO NOTHING`,
			platform.NewID(), w.Slug, w.Kind, w.Title, w.Alt, w.Authors, w.Genres, w.StartYear, now)
		if err != nil {
			return works, questions, err
		}
		works += int(tag.RowsAffected())
	}
	for i, q := range c.Questions {
		err := store.Tx(ctx, db, func(tx pgx.Tx) error {
			id, err := admin.Save(ctx, tx, now, "", q, nil)
			if err != nil {
				return err
			}
			for _, step := range [][2]string{{"draft", "review"}, {"review", "approved"}, {"approved", "published"}} {
				if err := admin.Move(ctx, tx, now, id, step[0], step[1], nil, "contenu initial"); err != nil {
					return err
				}
			}
			return nil
		})
		var pe *platform.Error
		if errors.As(err, &pe) && pe.Code == "duplicate_question" {
			continue
		}
		if err != nil {
			if pe != nil {
				return works, questions, fmt.Errorf("question %d : %s %v", i, pe.Code, pe.Fields)
			}
			return works, questions, fmt.Errorf("question %d : %w", i, err)
		}
		questions++
	}
	return works, questions, nil
}
