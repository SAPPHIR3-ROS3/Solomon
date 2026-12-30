package memory

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const drawerColumns = `
SELECT d.id, d.kind, d.text, d.quote, d.keywords, d.pending, d.updated_ns, r.id, r.name, r.wing,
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

func visibleWing(tx *sql.Tx, scope Scope, id string) (string, error) {
	kind, number, err := parseID(id)
	if err != nil {
		return "", err
	}
	query := map[byte]string{
		'd': "SELECT r.wing FROM drawer d JOIN room r ON r.id = d.room_id WHERE d.id = ?1",
		'r': "SELECT wing FROM room WHERE id = ?1",
		'l': "SELECT r.wing FROM link l LEFT JOIN drawer d ON d.id IN (l.from_drawer, l.to_drawer) JOIN room r ON r.id IN (l.from_room, l.to_room, d.room_id) WHERE l.id = ?1",
	}[kind]
	var wing string
	err = tx.QueryRow("SELECT wing FROM ("+query+") WHERE ?2 OR wing IN ('', ?3) LIMIT 1", number, scope.AllProjects, scope.Project).Scan(&wing)
	if errors.Is(err, sql.ErrNoRows) {
		err = fmt.Errorf("%s does not exist among the personal memories and those of this project", id)
	}
	return wing, err
}

func loadDrawer(tx *sql.Tx, id int64) (Drawer, error) {
	return scanDrawer(tx.QueryRow(drawerColumns+"WHERE d.id = ?", id))
}

func scanDrawer(row interface{ Scan(...any) error }) (Drawer, error) {
	var drawer Drawer
	var id, room, updated int64
	var chats string
	err := row.Scan(&id, &drawer.Kind, &drawer.Text, &drawer.Quote, &drawer.Keywords, &drawer.Pending, &updated,
		&room, &drawer.Room, &drawer.Project, &drawer.Previous, &chats)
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
