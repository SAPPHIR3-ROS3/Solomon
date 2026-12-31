package memory

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

const (
	defaultLimit = 10
	maximumLimit = 50
	maximumDepth = 3
	maximumTerms = 64
	roomSample   = 3
	matchStart   = "\x02"
	matchEnd     = "\x03"
)

const commonWords = " ancora adesso allora bene capisco così devi devo dopo fai fare fatto già grazie ok ora perfetto poi posso prima puoi quindi scusa sempre solo tutti tutto usa usare vai voglio vorrei " +
	"also go just let like make need now okay please thanks want " +
	"a ad ai al alla alle allo anche che chi ci col come con cosa cui da dal dalla dei del della delle di dove e ed era fa gli ha ho i il in io è la le lo ma mi ne nei nel nella no noi non o per perché più poi qual quale quando quello questa questo se sei si sia sono su sul sulla ti tra tu un una uno vi " +
	"an and are as at be but by can did do does for from had has have how if is it its me my not of on or our so that the their them then there these they this to us was we were what when where which who why will with you your "

type Query struct {
	Text  string
	Wing  string
	Room  string
	Kind  string
	Depth int
	Limit int
}

type Room struct {
	ID       string `json:"id"`
	Wing     string `json:"wing"`
	Name     string `json:"name"`
	Memories int    `json:"memories"`
}

type Recollection struct {
	Memories []Drawer `json:"memories"`
	Links    []Link   `json:"links,omitempty"`
	Rooms    []Room   `json:"rooms,omitempty"`
}

func Recall(ctx context.Context, scope Scope, query Query) (*Recollection, error) {
	if query.Limit <= 0 {
		query.Limit = defaultLimit
	}
	query.Limit = min(query.Limit, maximumLimit)
	query.Depth = min(max(query.Depth, 1), maximumDepth)
	if query.Kind != "" && !slices.Contains(Kinds, query.Kind) {
		return nil, fmt.Errorf("invalid kind %q; use one of %s", query.Kind, strings.Join(Kinds, ", "))
	}
	terms := searchTerms(query.Text)
	if len(terms) == 0 && strings.TrimSpace(query.Text) != "" {
		return nil, fmt.Errorf("the query %q has no words to search", query.Text)
	}
	result := &Recollection{}
	var questions []question
	if len(terms) > 0 {
		var err error
		if questions, err = ask(ctx, query.Text); err != nil {
			return nil, err
		}
	}
	err := read(ctx, func(tx *sql.Tx) (err error) {
		if len(terms) == 0 {
			if result.Memories, err = latest(tx, scope, query); err != nil {
				return err
			}
			result.Rooms, err = rooms(tx, scope, maximumLimit)
			return err
		}
		hits, err := matching(tx, scope, query, terms)
		if err != nil {
			return err
		}
		for _, question := range questions {
			similar, err := nearest(tx, scope, query, question, searchLikeness, true)
			if err != nil {
				return err
			}
			hits = blend(query.Limit, hits, similar)
		}
		if result.Memories, err = loadHits(tx, hits); err != nil {
			return err
		}
		return follow(tx, scope, result, query.Depth, query.Limit)
	})
	if result.Memories == nil {
		result.Memories = []Drawer{}
	}
	return result, err
}

const selected = " " + permitted + " AND (?4 = '' OR r.name = ?4) AND (?5 = '' OR d.kind = ?5) AND (?6 = '' OR r.wing = ?6) "

func selection(scope Scope, query Query) []any {
	return []any{query.Limit, scope.AllProjects, scope.Project, strings.TrimSpace(query.Room), query.Kind, strings.TrimSpace(query.Wing)}
}

func latest(tx *sql.Tx, scope Scope, query Query) ([]Drawer, error) {
	return queryDrawers(tx, "WHERE"+selected+"ORDER BY d.updated_ns DESC, d.id DESC LIMIT ?1", selection(scope, query)...)
}

func rooms(tx *sql.Tx, scope Scope, limit int) ([]Room, error) {
	rows, err := tx.Query(`
SELECT r.id, r.wing, r.name, count(*) FROM room r JOIN drawer d ON d.room_id = r.id
WHERE ?1 OR d.project IN ('', ?2) GROUP BY r.id ORDER BY max(d.updated_ns) DESC LIMIT ?3`, scope.AllProjects, scope.Project, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []Room
	for rows.Next() {
		var room Room
		var id int64
		if err := rows.Scan(&id, &room.Wing, &room.Name, &room.Memories); err != nil {
			return nil, err
		}
		room.ID = formatID('r', id)
		found = append(found, room)
	}
	return found, rows.Err()
}

func matching(tx *sql.Tx, scope Scope, query Query, terms []string) ([]hit, error) {
	marked := make([]string, 4)
	for column := range marked {
		marked[column] = fmt.Sprintf("highlight(drawer_index, %d, char(2), char(3))", column)
	}
	rows, err := tx.Query("SELECT d.id, "+strings.Join(marked, " || ' ' || ")+`
FROM drawer_index JOIN drawer d ON d.id = drawer_index.rowid JOIN room r ON r.id = d.room_id
WHERE drawer_index MATCH ?7 AND`+selected+"ORDER BY bm25(drawer_index, 3.0, 1.0, 2.0, 2.0), d.updated_ns DESC LIMIT ?1",
		append(selection(scope, query), matchExpression(terms))...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []hit
	for rows.Next() {
		var found hit
		if err := rows.Scan(&found.id, &found.why); err != nil {
			return nil, err
		}
		found.why = "matches " + markedWords(found.why)
		hits = append(hits, found)
	}
	return hits, rows.Err()
}

func loadHits(tx *sql.Tx, hits []hit) ([]Drawer, error) {
	var drawers []Drawer
	for _, hit := range hits {
		drawer, err := loadDrawer(tx, hit.id)
		if err != nil {
			return nil, err
		}
		drawer.Why = hit.why
		drawers = append(drawers, drawer)
	}
	return drawers, nil
}

func follow(tx *sql.Tx, scope Scope, result *Recollection, depth, limit int) error {
	seen := map[string]bool{}
	for _, drawer := range result.Memories {
		seen[drawer.ID] = true
	}
	known := map[string]bool{}
	frontier := result.Memories
	remaining := limit
	for range depth {
		var next []Drawer
		add := func(other Drawer, why string) {
			if seen[other.ID] || remaining == 0 {
				return
			}
			seen[other.ID] = true
			remaining--
			other.Why = why
			next = append(next, other)
		}
		for _, drawer := range frontier {
			links, err := linksOf(tx, drawer)
			if err != nil {
				return err
			}
			for _, link := range links {
				if known[link.ID] {
					continue
				}
				target := link.To
				if target == drawer.ID || target == drawer.RoomID {
					target = link.From
				}
				reached, err := drawersAt(tx, scope, target)
				if err != nil {
					return err
				}
				if len(reached) == 0 {
					continue
				}
				known[link.ID] = true
				result.Links = append(result.Links, link)
				for _, other := range reached {
					add(other, fmt.Sprintf("linked to %s by %s: %s", drawer.ID, link.ID, link.Text))
				}
			}
		}
		for _, drawer := range frontier {
			reached, err := throughTunnels(tx, scope, drawer)
			if err != nil {
				return err
			}
			for _, other := range reached {
				add(other, fmt.Sprintf("tunnel from %s: room %s is also in wing %s", drawer.ID, other.Room, other.Wing))
			}
		}
		result.Memories = append(result.Memories, next...)
		frontier = next
	}
	return nil
}

func throughTunnels(tx *sql.Tx, scope Scope, drawer Drawer) ([]Drawer, error) {
	return queryDrawers(tx, "WHERE r.name = ?1 AND "+permitted+" AND r.wing <> ?4 ORDER BY d.updated_ns DESC, d.id DESC LIMIT ?5",
		drawer.Room, scope.AllProjects, scope.Project, drawer.Wing, roomSample)
}

func linksOf(tx *sql.Tx, drawer Drawer) ([]Link, error) {
	rows, err := tx.Query(`
SELECT id, ifnull('d' || from_drawer, 'r' || from_room), ifnull('d' || to_drawer, 'r' || to_room), text FROM link
WHERE ?1 IN ('d' || from_drawer, 'd' || to_drawer) OR ?2 IN ('r' || from_room, 'r' || to_room)
ORDER BY id`, drawer.ID, drawer.RoomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var links []Link
	for rows.Next() {
		var link Link
		var id int64
		if err := rows.Scan(&id, &link.From, &link.To, &link.Text); err != nil {
			return nil, err
		}
		link.ID = formatID('l', id)
		links = append(links, link)
	}
	return links, rows.Err()
}

func drawersAt(tx *sql.Tx, scope Scope, id string) ([]Drawer, error) {
	kind, number, err := parseID(id)
	if err != nil {
		return nil, err
	}
	if kind == 'd' {
		return queryDrawers(tx, "WHERE d.id = ?1 AND "+permitted, number, scope.AllProjects, scope.Project)
	}
	return queryDrawers(tx, "WHERE r.id = ?1 AND "+permitted+" ORDER BY d.updated_ns DESC, d.id DESC LIMIT ?4", number, scope.AllProjects, scope.Project, roomSample)
}

func searchTerms(text string) []string {
	all := words(text)
	if useful := usefulWords(all); len(useful) > 0 {
		return stems(useful)
	}
	return stems(all)
}

func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char) && !unicode.IsMark(char)
	})
}

func usefulWords(all []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(word string) bool {
		return strings.Contains(commonWords, " "+word+" ")
	})
}

func stems(words []string) []string {
	var terms []string
	for _, word := range words {
		if term := stem(word); !slices.Contains(terms, term) && len(terms) < maximumTerms {
			terms = append(terms, term)
		}
	}
	return terms
}

func stem(word string) string {
	letters := []rune(word)
	if len(letters) >= 5 && strings.ContainsRune("aeious", letters[len(letters)-1]) {
		return string(letters[:len(letters)-1])
	}
	return word
}

func matchExpression(terms []string) string {
	quoted := make([]string, len(terms))
	for index, term := range terms {
		quoted[index] = "\"" + term + "\""
		if len([]rune(term)) >= 4 {
			quoted[index] += "*"
		}
	}
	return strings.Join(quoted, " OR ")
}

func markedWords(text string) string {
	var words []string
	for _, part := range strings.Split(text, matchStart)[1:] {
		word, _, _ := strings.Cut(part, matchEnd)
		if word = strings.ToLower(word); !slices.Contains(words, word) {
			words = append(words, word)
		}
	}
	return strings.Join(words, ", ")
}
