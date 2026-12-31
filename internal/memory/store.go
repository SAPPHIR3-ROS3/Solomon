package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const (
	textLimit     = 500
	quoteLimit    = 2000
	keywordsLimit = 300
	nameLimit     = 80
)

var Kinds = []string{"fact", "decision", "preference", "rule"}

type Scope struct {
	Project     string
	AllProjects bool
}

type Origin struct {
	Project   string
	Chat      string
	Reference string
	At        time.Time
}

func (origin Origin) time() time.Time {
	if origin.At.IsZero() {
		return time.Now()
	}
	return origin.At
}

type Entry struct {
	Kind       string
	Text       string
	Quote      string
	Keywords   string
	Wing       string
	Room       string
	Everywhere bool
}

type Drawer struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Text      string   `json:"text"`
	Quote     string   `json:"quote,omitempty"`
	Keywords  string   `json:"keywords,omitempty"`
	Wing      string   `json:"wing"`
	Room      string   `json:"room"`
	RoomID    string   `json:"roomId"`
	Project   string   `json:"project"`
	Pending   bool     `json:"pending,omitempty"`
	Previous  string   `json:"previous,omitempty"`
	Chats     []string `json:"chats,omitempty"`
	UpdatedAt string   `json:"updated_at"`
	Why       string   `json:"why,omitempty"`
}

type Link struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	Text string `json:"text"`
}

func read(ctx context.Context, use func(*sql.Tx) error) error {
	home, err := paths.SolomonHome()
	if err != nil {
		return err
	}
	db, err := database.Open(ctx, home, database.Memory)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return use(tx)
}

func write(ctx context.Context, use func(*sql.Tx) error) error {
	home, err := paths.SolomonHome()
	if err != nil {
		return err
	}
	db, err := database.Open(ctx, home, database.Memory)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := use(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func Remember(ctx context.Context, origin Origin, entry Entry) (result Drawer, err error) {
	if err := entry.clean(); err != nil {
		return result, err
	}
	project := origin.Project
	if entry.Everywhere {
		project = ""
	} else if project == "" {
		return result, errors.New("no current project; save it with everywhere")
	}
	err = write(ctx, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRow("SELECT id FROM drawer WHERE project = ? AND text = ? COLLATE NOCASE", project, entry.Text).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			id, err = insertDrawer(tx, project, entry, origin.time().UnixNano())
		}
		if err != nil {
			return err
		}
		if err := addSource(tx, id, origin); err != nil {
			return err
		}
		result, err = loadDrawer(tx, id)
		return err
	})
	return result, err
}

func insertDrawer(tx *sql.Tx, project string, entry Entry, now int64) (int64, error) {
	room, err := ensureRoom(tx, entry.Wing, entry.Room)
	if err != nil {
		return 0, err
	}
	var id int64
	err = tx.QueryRow("INSERT INTO drawer(room_id, project, kind, text, quote, keywords, pending, created_ns, updated_ns) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id",
		room, project, entry.Kind, entry.Text, entry.Quote, entry.Keywords, entry.Kind == "rule", now, now).Scan(&id)
	return id, err
}

func ensureRoom(tx *sql.Tx, wing, name string) (int64, error) {
	var id int64
	err := tx.QueryRow("INSERT INTO room(wing, name) VALUES (?, ?) ON CONFLICT DO UPDATE SET name = name RETURNING id", wing, name).Scan(&id)
	return id, err
}

func addSource(tx *sql.Tx, drawer int64, origin Origin) error {
	if origin.Chat == "" {
		return nil
	}
	_, err := tx.Exec("INSERT INTO source(drawer_id, project_id, chat_id, reference, epoch_ns) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING",
		drawer, origin.Project, origin.Chat, origin.Reference, time.Now().UnixNano())
	return err
}

func Update(ctx context.Context, scope Scope, origin Origin, id string, change Entry) (result Drawer, err error) {
	kind, number, err := parseID(id)
	if err != nil {
		return result, err
	}
	if kind != 'd' {
		return result, fmt.Errorf("%s is not a memory; update changes only memories, whose IDs start with d", id)
	}
	err = write(ctx, func(tx *sql.Tx) error {
		if err := requireVisible(tx, scope, id); err != nil {
			return err
		}
		old, err := loadDrawer(tx, number)
		if err != nil {
			return err
		}
		current := Entry{Kind: old.Kind, Text: old.Text, Quote: old.Quote, Keywords: old.Keywords, Wing: old.Wing, Room: old.Room}
		next := current
		for _, field := range []struct {
			target *string
			value  string
		}{{&next.Kind, change.Kind}, {&next.Text, change.Text}, {&next.Quote, change.Quote}, {&next.Keywords, change.Keywords}, {&next.Wing, change.Wing}, {&next.Room, change.Room}} {
			if strings.TrimSpace(field.value) != "" {
				*field.target = field.value
			}
		}
		if err := next.clean(); err != nil {
			return err
		}
		var updated int64
		if err := tx.QueryRow("SELECT updated_ns FROM drawer WHERE id = ?", number).Scan(&updated); err != nil {
			return err
		}
		if origin.time().UnixNano() < updated {
			result = old
			return addSource(tx, number, origin)
		}
		project := old.Project
		if change.Everywhere {
			project = ""
		}
		if next != current || project != old.Project {
			if err := replaceDrawer(tx, number, old, project, next, origin.time().UnixNano()); err != nil {
				return err
			}
		}
		if err := addSource(tx, number, origin); err != nil {
			return err
		}
		result, err = loadDrawer(tx, number)
		return err
	})
	return result, err
}

func replaceDrawer(tx *sql.Tx, id int64, old Drawer, project string, next Entry, now int64) error {
	if _, err := tx.Exec(`
INSERT INTO drawer_version(drawer_id, position, project, wing, room, kind, text, quote, keywords, pending, replaced_ns)
SELECT d.id, (SELECT count(*) FROM drawer_version WHERE drawer_id = d.id), d.project, r.wing, r.name, d.kind, d.text, d.quote, d.keywords, d.pending, ?
FROM drawer d JOIN room r ON r.id = d.room_id WHERE d.id = ?`, now, id); err != nil {
		return err
	}
	room, err := ensureRoom(tx, next.Wing, next.Room)
	if err != nil {
		return err
	}
	unchangedRule := old.Kind == "rule" && old.Text == next.Text && !old.Pending
	_, err = tx.Exec("UPDATE drawer SET room_id = ?, project = ?, kind = ?, text = ?, quote = ?, keywords = ?, pending = ?, updated_ns = ? WHERE id = ?",
		room, project, next.Kind, next.Text, next.Quote, next.Keywords, next.Kind == "rule" && !unchangedRule, now, id)
	return err
}

func Connect(ctx context.Context, scope Scope, from, to, text string) (result Link, err error) {
	text = strings.TrimSpace(text)
	if err := checkLength("text", text, textLimit, true); err != nil {
		return result, err
	}
	if from == to {
		return result, errors.New("a link needs two different ends")
	}
	var ends [4]any
	for index, id := range []string{from, to} {
		kind, number, err := parseID(id)
		if err != nil {
			return result, err
		}
		switch kind {
		case 'r':
			ends[index*2] = number
		case 'd':
			ends[index*2+1] = number
		default:
			return result, fmt.Errorf("%s is a link; link joins memories and rooms", id)
		}
	}
	err = write(ctx, func(tx *sql.Tx) error {
		for _, id := range []string{from, to} {
			if err := requireVisible(tx, scope, id); err != nil {
				return err
			}
		}
		var number int64
		err := tx.QueryRow("INSERT INTO link(from_room, from_drawer, to_room, to_drawer, text) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO UPDATE SET text = excluded.text RETURNING id",
			ends[0], ends[1], ends[2], ends[3], text).Scan(&number)
		result = Link{ID: formatID('l', number), From: from, To: to, Text: text}
		return err
	})
	return result, err
}

func Forget(ctx context.Context, scope Scope, id string) error {
	kind, number, err := parseID(id)
	if err != nil {
		return err
	}
	return write(ctx, func(tx *sql.Tx) error {
		if err := requireVisible(tx, scope, id); err != nil {
			return err
		}
		if kind == 'r' {
			var others int
			if err := tx.QueryRow("SELECT count(*) FROM drawer d WHERE d.room_id = ?1 AND NOT "+permitted, number, scope.AllProjects, scope.Project).Scan(&others); err != nil {
				return err
			}
			if others > 0 {
				return fmt.Errorf("%s also holds memories of other projects; deleting it needs allProjects", id)
			}
		}
		table := map[byte]string{'d': "drawer", 'r': "room", 'l': "link"}[kind]
		_, err := tx.Exec("DELETE FROM "+table+" WHERE id = ?", number)
		return err
	})
}

func ForgetChats(ctx context.Context, project string, chats []string) error {
	return whenStored(ctx, write, func(tx *sql.Tx) error {
		for _, chat := range chats {
			if err := dropSources(tx, "project_id = ? AND chat_id = ?", project, chat); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM capture WHERE project_id = ? AND chat_id = ?", project, chat); err != nil {
				return err
			}
		}
		return nil
	})
}

func ForgetProject(ctx context.Context, project string) error {
	if project == "" {
		return errors.New("no project to forget")
	}
	return whenStored(ctx, write, func(tx *sql.Tx) error {
		for _, statement := range []string{"DELETE FROM drawer WHERE project = ?", "DELETE FROM capture WHERE project_id = ?", "DELETE FROM review WHERE project = ?"} {
			if _, err := tx.Exec(statement, project); err != nil {
				return err
			}
		}
		return dropSources(tx, "project_id = ?", project)
	})
}

func RenameChat(ctx context.Context, project, from, to string) error {
	return whenStored(ctx, write, func(tx *sql.Tx) error {
		for _, table := range []string{"source", "capture"} {
			if _, err := tx.Exec("UPDATE OR REPLACE "+table+" SET chat_id = ? WHERE project_id = ? AND chat_id = ?", to, project, from); err != nil {
				return err
			}
		}
		return nil
	})
}

func whenStored(ctx context.Context, run func(context.Context, func(*sql.Tx) error) error, use func(*sql.Tx) error) error {
	home, err := paths.SolomonHome()
	if err != nil {
		return err
	}
	path, err := database.Path(home, database.Memory)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return run(ctx, use)
}

func dropSources(tx *sql.Tx, condition string, arguments ...any) error {
	if _, err := tx.Exec("DELETE FROM drawer WHERE id IN (SELECT drawer_id FROM source WHERE "+condition+
		") AND NOT EXISTS (SELECT 1 FROM source WHERE drawer_id = drawer.id AND NOT ("+condition+"))", append(arguments, arguments...)...); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM source WHERE "+condition, arguments...)
	return err
}

func (entry *Entry) clean() error {
	for _, field := range []*string{&entry.Text, &entry.Keywords, &entry.Wing, &entry.Room} {
		*field = strings.Join(strings.Fields(*field), " ")
	}
	entry.Quote = strings.TrimSpace(entry.Quote)
	if !slices.Contains(Kinds, entry.Kind) {
		return fmt.Errorf("invalid kind %q; use one of %s", entry.Kind, strings.Join(Kinds, ", "))
	}
	if HasSecret(strings.Join([]string{entry.Text, entry.Quote, entry.Keywords, entry.Wing, entry.Room}, "\n")) {
		return errors.New("the memory seems to contain a password, token or key; save it without the secret")
	}
	return errors.Join(
		checkLength("text", entry.Text, textLimit, true),
		checkLength("wing", entry.Wing, nameLimit, true),
		checkLength("room", entry.Room, nameLimit, true),
		checkLength("quote", entry.Quote, quoteLimit, false),
		checkLength("keywords", entry.Keywords, keywordsLimit, false),
	)
}

func checkLength(name, value string, limit int, required bool) error {
	if required && value == "" {
		return fmt.Errorf("%s is empty", name)
	}
	if utf8.RuneCountInString(value) > limit {
		return fmt.Errorf("%s is longer than %d characters", name, limit)
	}
	return nil
}
