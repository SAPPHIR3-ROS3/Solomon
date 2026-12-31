package memory

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type Version struct {
	Position   int    `json:"position"`
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Keywords   string `json:"keywords,omitempty"`
	Wing       string `json:"wing"`
	Room       string `json:"room"`
	ReplacedAt string `json:"replaced_at"`
}

type Neighbor struct {
	ID       string `json:"id"`
	Link     string `json:"link,omitempty"`
	Outgoing bool   `json:"outgoing,omitempty"`
	Why      string `json:"why"`
	Text     string `json:"text"`
}

type Page struct {
	Memory    *Drawer    `json:"memory,omitempty"`
	Room      *Room      `json:"room,omitempty"`
	Memories  []Drawer   `json:"memories,omitempty"`
	Versions  []Version  `json:"versions,omitempty"`
	Neighbors []Neighbor `json:"neighbors,omitempty"`
	Sources   []ChatKey  `json:"sources,omitempty"`
}

type Overview struct {
	Rooms   []Room   `json:"rooms"`
	Waiting []Drawer `json:"waiting"`
	Latest  []Drawer `json:"latest"`
}

var everything = Scope{AllProjects: true}

func Browse(ctx context.Context) (*Overview, error) {
	overview := &Overview{Rooms: []Room{}, Waiting: []Drawer{}, Latest: []Drawer{}}
	return overview, whenStored(ctx, read, func(tx *sql.Tx) error {
		found, err := rooms(tx, everything, -1)
		if err != nil {
			return err
		}
		slices.SortFunc(found, func(a, b Room) int {
			return cmp.Or(cmp.Compare(strings.ToLower(a.Wing), strings.ToLower(b.Wing)), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
		})
		waiting, err := queryDrawers(tx, "WHERE d.pending ORDER BY d.updated_ns DESC, d.id DESC")
		if err != nil {
			return err
		}
		recent, err := latest(tx, everything, Query{Limit: defaultLimit})
		overview.Rooms = append(overview.Rooms, found...)
		overview.Waiting = append(overview.Waiting, waiting...)
		overview.Latest = append(overview.Latest, recent...)
		return err
	})
}

func Open(ctx context.Context, id string) (*Page, error) {
	kind, number, err := parseID(id)
	if err != nil {
		return nil, err
	}
	if kind == 'l' {
		return nil, fmt.Errorf("%s is a link; open one of its ends", id)
	}
	page := &Page{}
	err = read(ctx, func(tx *sql.Tx) error {
		if err := requireVisible(tx, everything, id); err != nil {
			return err
		}
		if kind == 'r' {
			return openRoom(tx, page, id, number)
		}
		return openDrawer(tx, page, id, number)
	})
	return page, err
}

func openRoom(tx *sql.Tx, page *Page, id string, number int64) (err error) {
	if page.Memories, err = queryDrawers(tx, "WHERE r.id = ? ORDER BY d.updated_ns DESC, d.id DESC", number); err != nil {
		return err
	}
	first := page.Memories[0]
	page.Room = &Room{ID: id, Wing: first.Wing, Name: first.Room, Memories: len(page.Memories)}
	if err := meet(tx, page, Drawer{RoomID: id}); err != nil {
		return err
	}
	all, err := rooms(tx, everything, -1)
	for _, other := range all {
		if other.ID != id && strings.EqualFold(other.Name, first.Room) {
			page.Neighbors = append(page.Neighbors, Neighbor{ID: other.ID, Why: "same room name", Text: other.Wing + " / " + other.Name})
		}
	}
	return err
}

func openDrawer(tx *sql.Tx, page *Page, id string, number int64) error {
	drawer, err := loadDrawer(tx, number)
	if err != nil {
		return err
	}
	page.Memory = &drawer
	if err := meet(tx, page, Drawer{ID: id}); err != nil {
		return err
	}
	if page.Versions, err = versions(tx, number); err != nil {
		return err
	}
	rows, err := tx.Query("SELECT project_id, chat_id FROM source WHERE drawer_id = ? ORDER BY epoch_ns", number)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var source ChatKey
		if err := rows.Scan(&source.Project, &source.Chat); err != nil {
			return err
		}
		page.Sources = append(page.Sources, source)
	}
	return rows.Err()
}

func meet(tx *sql.Tx, page *Page, center Drawer) error {
	links, err := linksOf(tx, center)
	if err != nil {
		return err
	}
	for _, link := range links {
		neighbor := Neighbor{ID: link.From, Link: link.ID, Why: link.Text}
		if link.From == center.ID+center.RoomID {
			neighbor.ID, neighbor.Outgoing = link.To, true
		}
		reached, err := drawersAt(tx, everything, neighbor.ID)
		if err != nil {
			return err
		}
		if len(reached) == 0 {
			continue
		}
		neighbor.Text = reached[0].Text
		if neighbor.ID == reached[0].RoomID {
			neighbor.Text = reached[0].Wing + " / " + reached[0].Room
		}
		page.Neighbors = append(page.Neighbors, neighbor)
	}
	return nil
}

func versions(tx *sql.Tx, number int64) ([]Version, error) {
	rows, err := tx.Query("SELECT position, kind, text, keywords, wing, room, replaced_ns FROM drawer_version WHERE drawer_id = ? ORDER BY position DESC", number)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []Version
	for rows.Next() {
		var version Version
		var replaced int64
		if err := rows.Scan(&version.Position, &version.Kind, &version.Text, &version.Keywords, &version.Wing, &version.Room, &replaced); err != nil {
			return nil, err
		}
		version.ReplacedAt = time.Unix(0, replaced).UTC().Format(time.RFC3339)
		found = append(found, version)
	}
	return found, rows.Err()
}

func Approve(ctx context.Context, id, text string) (Drawer, error) {
	return revise(ctx, id, func(tx *sql.Tx, number int64, old Drawer) error {
		if old.Kind != "rule" {
			return fmt.Errorf("%s is a %s; only rules need approval", id, old.Kind)
		}
		if text != "" && text != old.Text {
			return errors.New("the rule changed in the meantime; read it again before approving it")
		}
		return setPending(tx, number, false)
	})
}

func Edit(ctx context.Context, id string, next Entry) (Drawer, error) {
	return revise(ctx, id, func(tx *sql.Tx, number int64, old Drawer) error {
		next.Quote = old.Quote
		if err := next.clean(); err != nil {
			return err
		}
		project := old.Project
		if next.Everywhere {
			project = ""
		}
		next.Everywhere = false
		current := Entry{Kind: old.Kind, Text: old.Text, Quote: old.Quote, Keywords: old.Keywords, Wing: old.Wing, Room: old.Room}
		if next == current && project == old.Project {
			return nil
		}
		if err := replaceDrawer(tx, number, old, project, next, time.Now().UnixNano()); err != nil {
			return err
		}
		return setPending(tx, number, old.Pending && next.Kind == "rule")
	})
}

func Restore(ctx context.Context, id string, position int) (Drawer, error) {
	return revise(ctx, id, func(tx *sql.Tx, number int64, old Drawer) error {
		var entry Entry
		var project string
		var pending bool
		err := tx.QueryRow("SELECT project, wing, room, kind, text, quote, keywords, pending FROM drawer_version WHERE drawer_id = ?1 AND (position = ?2 OR ?2 < 0) ORDER BY position DESC LIMIT 1", number, position).
			Scan(&project, &entry.Wing, &entry.Room, &entry.Kind, &entry.Text, &entry.Quote, &entry.Keywords, &pending)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%s has no such earlier version", id)
		}
		if err != nil {
			return err
		}
		if err := replaceDrawer(tx, number, old, project, entry, time.Now().UnixNano()); err != nil {
			return err
		}
		return setPending(tx, number, pending)
	})
}

func revise(ctx context.Context, id string, change func(tx *sql.Tx, number int64, old Drawer) error) (result Drawer, err error) {
	number, err := drawerNumber(id)
	if err != nil {
		return result, err
	}
	err = write(ctx, func(tx *sql.Tx) error {
		if err := requireVisible(tx, everything, id); err != nil {
			return err
		}
		old, err := loadDrawer(tx, number)
		if err != nil {
			return err
		}
		if err := change(tx, number, old); err != nil {
			return err
		}
		result, err = loadDrawer(tx, number)
		return err
	})
	return result, err
}

func setPending(tx *sql.Tx, number int64, pending bool) error {
	_, err := tx.Exec("UPDATE drawer SET pending = ? WHERE id = ?", pending, number)
	return err
}
