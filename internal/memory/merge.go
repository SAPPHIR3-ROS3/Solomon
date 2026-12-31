package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Review struct {
	Project string
	Fresh   []Drawer
	last    int64
}

func NextReview(ctx context.Context, atLeast, atMost int) (review *Review, last time.Time, err error) {
	err = whenStored(ctx, read, func(tx *sql.Tx) error {
		var reviewed int64
		if err := tx.QueryRow("SELECT coalesce(max(reviewed_ns), 0) FROM review").Scan(&reviewed); err != nil {
			return err
		}
		last = fromNano(reviewed)
		const fresh = "d.id > coalesce((SELECT drawer_id FROM review WHERE project = d.project), 0)"
		var project string
		err := tx.QueryRow("SELECT d.project FROM drawer d WHERE "+fresh+" GROUP BY d.project HAVING count(*) >= ? ORDER BY count(*) DESC, d.project LIMIT 1", atLeast).Scan(&project)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		drawers, err := queryDrawers(tx, "WHERE d.project = ? AND "+fresh+" ORDER BY d.id LIMIT ?", project, atMost)
		if err != nil {
			return err
		}
		_, number, err := parseID(drawers[len(drawers)-1].ID)
		review = &Review{Project: project, Fresh: drawers, last: number}
		return err
	})
	return review, last, err
}

func FinishReview(ctx context.Context, review *Review, at time.Time) error {
	return write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO review(project, drawer_id, reviewed_ns) VALUES (?, ?, ?)", review.Project, review.last, toNano(at))
		return err
	})
}

func Merge(ctx context.Context, project, keep string, drop []string, text, keywords string) error {
	kept, err := drawerNumber(keep)
	if err != nil {
		return err
	}
	return write(ctx, func(tx *sql.Tx) error {
		current, err := loadDrawer(tx, kept)
		if err != nil {
			return err
		}
		if current.Project != project {
			return fmt.Errorf("%s belongs to another project", keep)
		}
		for _, id := range drop {
			if err := absorb(tx, kept, current, id); err != nil {
				return err
			}
		}
		next := Entry{Kind: current.Kind, Text: current.Text, Quote: current.Quote, Keywords: current.Keywords, Wing: current.Wing, Room: current.Room}
		before := next
		if strings.TrimSpace(text) != "" && next.Kind != "rule" {
			next.Text = text
		}
		if strings.TrimSpace(keywords) != "" {
			next.Keywords = keywords
		}
		if err := next.clean(); err != nil || next == before {
			return err
		}
		var updated int64
		if err := tx.QueryRow("SELECT updated_ns FROM drawer WHERE id = ?", kept).Scan(&updated); err != nil {
			return err
		}
		return replaceDrawer(tx, kept, current, project, next, updated)
	})
}

func absorb(tx *sql.Tx, kept int64, current Drawer, id string) error {
	number, err := drawerNumber(id)
	if err != nil {
		return err
	}
	old, err := loadDrawer(tx, number)
	if err != nil {
		return err
	}
	switch {
	case number == kept || old.Project != current.Project:
		return fmt.Errorf("%s cannot be merged into %s", id, current.ID)
	case (old.Kind == "rule") != (current.Kind == "rule") || current.Pending && !old.Pending:
		return fmt.Errorf("merging %s into %s would change an approved rule", id, current.ID)
	case old.UpdatedAt > current.UpdatedAt:
		return fmt.Errorf("%s is more recent than %s", id, current.ID)
	}
	for _, statement := range []string{
		"INSERT INTO drawer_version(drawer_id, position, project, wing, room, kind, text, quote, keywords, pending, replaced_ns) " +
			"SELECT ?1, (SELECT count(*) FROM drawer_version WHERE drawer_id = ?1) + row_number() OVER (ORDER BY position) - 1, project, wing, room, kind, text, quote, keywords, pending, replaced_ns FROM drawer_version WHERE drawer_id = ?2",
		"INSERT INTO drawer_version(drawer_id, position, project, wing, room, kind, text, quote, keywords, pending, replaced_ns) " +
			"SELECT ?1, (SELECT count(*) FROM drawer_version WHERE drawer_id = ?1), d.project, r.wing, r.name, d.kind, d.text, d.quote, d.keywords, d.pending, d.updated_ns FROM drawer d JOIN room r ON r.id = d.room_id WHERE d.id = ?2",
		"UPDATE OR IGNORE source SET drawer_id = ?1 WHERE drawer_id = ?2",
		"UPDATE OR IGNORE link SET from_drawer = ?1 WHERE from_drawer = ?2",
		"UPDATE OR IGNORE link SET to_drawer = ?1 WHERE to_drawer = ?2",
		"DELETE FROM link WHERE from_drawer = ?1 AND to_drawer = ?1 AND ?2 > 0",
		"DELETE FROM drawer WHERE id = ?2 AND id <> ?1",
	} {
		if _, err := tx.Exec(statement, kept, number); err != nil {
			return err
		}
	}
	return nil
}

func drawerNumber(id string) (int64, error) {
	kind, number, err := parseID(id)
	if err == nil && kind != 'd' {
		err = fmt.Errorf("%s is not a memory", id)
	}
	return number, err
}
