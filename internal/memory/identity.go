package memory

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const permitted = "(?2 OR d.project IN ('', ?3))"

const drawerColumns = `
SELECT d.id, d.kind, d.text, d.quote, d.keywords, d.pending, d.updated_ns, r.id, r.name, r.wing, d.project,
    ifnull((SELECT text FROM drawer_version WHERE drawer_id = d.id AND text <> d.text ORDER BY position DESC LIMIT 1), ''),
    ifnull((SELECT group_concat(chat_id, ' ' ORDER BY epoch_ns) FROM source WHERE drawer_id = d.id), '')
FROM drawer d JOIN room r ON r.id = d.room_id `

func parseID(id string) (byte, int64, error) {
	if len(id) > 1 && strings.IndexByte("drl", id[0]) >= 0 {
		if number, err := strconv.ParseInt(id[1:], 10, 64); err == nil && number > 0 {
			return id[0], number, nil
		}
	}
	return 0, 0, fmt.Errorf("invalid ID %q; use an ID returned by recall, such as d12 for a memory, r3 for a room or l5 for a link", id)
}

func formatID(kind byte, number int64) string {
	return string(kind) + strconv.FormatInt(number, 10)
}

func requireVisible(tx *sql.Tx, scope Scope, id string) error {
	kind, number, err := parseID(id)
	if err != nil {
		return err
	}
	condition := map[byte]string{
		'd': "EXISTS (SELECT 1 FROM drawer d WHERE d.id = ?1 AND " + permitted + ")",
		'r': "EXISTS (SELECT 1 FROM drawer d WHERE d.room_id = ?1 AND " + permitted + ")",
		'l': "EXISTS (SELECT 1 FROM link l WHERE l.id = ?1 AND EXISTS (SELECT 1 FROM drawer d WHERE (d.id = l.from_drawer OR d.room_id = l.from_room) AND " + permitted +
			") AND EXISTS (SELECT 1 FROM drawer d WHERE (d.id = l.to_drawer OR d.room_id = l.to_room) AND " + permitted + "))",
	}[kind]
	var visible bool
	if err := tx.QueryRow("SELECT "+condition, number, scope.AllProjects, scope.Project).Scan(&visible); err != nil {
		return err
	}
	if !visible {
		return fmt.Errorf("%s does not exist among the memories of this project and those for every project", id)
	}
	return nil
}

func loadDrawer(tx *sql.Tx, id int64) (Drawer, error) {
	return scanDrawer(tx.QueryRow(drawerColumns+"WHERE d.id = ?", id))
}

func scanDrawer(row interface{ Scan(...any) error }) (Drawer, error) {
	var drawer Drawer
	var id, room, updated int64
	var chats string
	err := row.Scan(&id, &drawer.Kind, &drawer.Text, &drawer.Quote, &drawer.Keywords, &drawer.Pending, &updated,
		&room, &drawer.Room, &drawer.Wing, &drawer.Project, &drawer.Previous, &chats)
	drawer.ID, drawer.RoomID = formatID('d', id), formatID('r', room)
	drawer.Chats = strings.Fields(chats)
	drawer.UpdatedAt = time.Unix(0, updated).UTC().Format(time.RFC3339)
	return drawer, err
}

func queryDrawers(tx *sql.Tx, condition string, arguments ...any) ([]Drawer, error) {
	rows, err := tx.Query(drawerColumns+condition, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var drawers []Drawer
	for rows.Next() {
		drawer, err := scanDrawer(rows)
		if err != nil {
			return nil, err
		}
		drawers = append(drawers, drawer)
	}
	return drawers, rows.Err()
}
