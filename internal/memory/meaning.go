package memory

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vectors"
)

const (
	questionLimit  = 1000
	rankSmoothing  = 60
	searchLikeness = 0.2
	promptLikeness = 0.28
	promptSimilar  = 5
)

const (
	MeaningOff         = "off"
	MeaningDownloading = "downloading"
	MeaningIndexing    = "indexing"
	MeaningReady       = "ready"
	MeaningFailed      = "failed"
)

type Meaning struct {
	State   string `json:"state"`
	Percent int    `json:"percent,omitempty"`
	Missing int    `json:"missing,omitempty"`
	Problem string `json:"problem,omitempty"`
}

type hit struct {
	id  int64
	why string
}

type question struct {
	model  string
	vector []byte
}

func ReadMeaning(ctx context.Context) (Meaning, error) {
	model, status, err := readMeaning(ctx)
	if model != "" && model != vectors.Default.Model() {
		status = Meaning{State: MeaningOff}
	}
	return status, err
}

func readMeaning(ctx context.Context) (model string, status Meaning, err error) {
	status.State = MeaningOff
	err = whenStored(ctx, read, func(tx *sql.Tx) error {
		var data string
		err := tx.QueryRow("SELECT model, status FROM meaning").Scan(&model, &data)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal([]byte(data), &status)
	})
	return model, status, err
}

func SaveMeaning(ctx context.Context, status Meaning) error {
	data, err := json.Marshal(status)
	if err != nil {
		return err
	}
	model := ""
	if status.State == MeaningIndexing || status.State == MeaningReady {
		model = vectors.Default.Model()
	}
	run := write
	if status.State == MeaningOff {
		run = func(ctx context.Context, use func(*sql.Tx) error) error { return whenStored(ctx, write, use) }
	}
	return run(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO meaning(id, model, status) VALUES (1, ?, ?)", model, string(data))
		return err
	})
}

func WithoutVector(ctx context.Context, limit int) (drawers []Drawer, total int, err error) {
	const missing = "NOT EXISTS (SELECT 1 FROM drawer_vector v WHERE v.drawer_id = d.id AND v.model = ?1)"
	err = whenStored(ctx, read, func(tx *sql.Tx) (err error) {
		model := vectors.Default.Model()
		if err := tx.QueryRow("SELECT count(*) FROM drawer d WHERE "+missing, model).Scan(&total); err != nil || total == 0 {
			return err
		}
		drawers, err = queryDrawers(tx, "WHERE "+missing+" ORDER BY d.id DESC LIMIT ?2", model, limit)
		return err
	})
	return drawers, total, err
}

func IndexDrawer(ctx context.Context, drawer Drawer) error {
	id, err := drawerNumber(drawer.ID)
	if err != nil {
		return err
	}
	vector, err := vectors.Default.Document(ctx, drawer.Room, drawer.Text)
	if err != nil {
		return err
	}
	return write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO drawer_vector(drawer_id, model, vector) SELECT d.id, ?, ? FROM drawer d JOIN room r ON r.id = d.room_id WHERE d.id = ? AND d.text = ? AND r.name = ?",
			vectors.Default.Model(), vectorBytes(vector), id, drawer.Text, drawer.Room)
		return err
	})
}

func vectorBytes(vector []float32) []byte {
	data := make([]byte, 0, 4*len(vector))
	for _, value := range vector {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(value))
	}
	return data
}

func ask(ctx context.Context, texts ...string) ([]question, error) {
	model, _, err := readMeaning(ctx)
	if err != nil || model != vectors.Default.Model() {
		return nil, err
	}
	var questions []question
	for _, text := range texts {
		letters := []rune(text)
		vector, err := vectors.Default.Question(ctx, string(letters[:min(len(letters), questionLimit)]))
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "the search by meaning failed, using words only", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			return nil, SaveMeaning(ctx, Meaning{State: MeaningFailed, Problem: err.Error()})
		}
		questions = append(questions, question{model, vectorBytes(vector)})
	}
	return questions, nil
}

func nearest(tx *sql.Tx, scope Scope, query Query, question question, likeness float64, pending bool) ([]hit, error) {
	rows, err := tx.Query("SELECT id, likeness FROM (SELECT d.id, d.updated_ns, 1 - vec1_cos_distance(v.vector, ?7) AS likeness FROM drawer_vector v JOIN drawer d ON d.id = v.drawer_id JOIN room r ON r.id = d.room_id WHERE v.model = ?8 AND d.pending <= ?9 AND"+
		selected+") WHERE likeness >= ?10 ORDER BY likeness DESC, updated_ns DESC LIMIT ?1",
		append(selection(scope, query), question.vector, question.model, pending, likeness)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []hit
	for rows.Next() {
		var found hit
		var likeness float64
		if err := rows.Scan(&found.id, &likeness); err != nil {
			return nil, err
		}
		found.why = "similar meaning"
		hits = append(hits, found)
	}
	return hits, rows.Err()
}

func blend(limit int, lists ...[]hit) []hit {
	scores := map[int64]float64{}
	var all []hit
	for _, list := range lists {
		for rank, next := range list {
			if index := slices.IndexFunc(all, func(known hit) bool { return known.id == next.id }); index < 0 {
				all = append(all, next)
			} else if next.why != "" {
				all[index].why += ", " + next.why
			}
			scores[next.id] += 1 / float64(rankSmoothing+rank)
		}
	}
	slices.SortStableFunc(all, func(a, b hit) int {
		return cmp.Compare(scores[b.id], scores[a.id])
	})
	return all[:min(len(all), limit)]
}
