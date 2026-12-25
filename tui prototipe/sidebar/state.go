package sidebar

import (
	"slices"
	"strings"

	"solomon-tui-prototypes/daemon"
)

const Step = 5

type State struct {
	Open            bool
	Focused         bool
	Loaded          bool
	Data            daemon.Sidebar
	Activity        daemon.Activity
	Workspace       string
	Notice          string
	Cursor          string
	Scroll          int
	Folded          map[string]bool
	Shown           map[string]int
	CompletedFolded bool
	CompletedShown  int
}

func (s State) CompletedLimit() int { return max(Step, s.CompletedShown) }

func (s State) index(rows []Row) int {
	return slices.IndexFunc(rows, func(row Row) bool { return row.Key() == s.Cursor })
}

func (s State) Selected() (Row, bool) {
	rows := s.Rows()
	if index := s.index(rows); index >= 0 {
		return rows[index], true
	}
	return Row{}, false
}

func (s State) Find(key string) (Row, bool) {
	s.Cursor = key
	return s.Selected()
}

func (s State) Focus(chat string) State {
	s.Focused = true
	rows := s.Rows()
	if s.index(rows) >= 0 || len(rows) == 0 {
		return s
	}
	s.Cursor = rows[0].Key()
	for _, row := range rows {
		if row.Kind == Chat && row.Chat == chat {
			s.Cursor = row.Key()
			break
		}
	}
	return s
}

func (s State) Move(delta, height int) State {
	rows := s.Rows()
	if len(rows) == 0 {
		return s
	}
	index := min(len(rows)-1, max(0, max(0, s.index(rows))+delta))
	s.Cursor = rows[index].Key()
	top := 0
	for _, row := range rows[:index] {
		top += row.Height()
	}
	visible := bodyHeight(height)
	s.Scroll = max(min(s.Scroll, top), top+rows[index].Height()-visible)
	return s
}

func (s State) Toggle(row Row) State {
	switch row.Kind {
	case Project:
		folded := map[string]bool{row.Project: !row.Folded}
		for id, value := range s.Folded {
			if id != row.Project {
				folded[id] = value
			}
		}
		s.Folded = folded
	case Completed:
		s.CompletedFolded = !s.CompletedFolded
	case More:
		if row.Project == "" {
			s.CompletedShown = s.CompletedLimit() + Step
			break
		}
		shown := map[string]int{row.Project: s.limit(row.Project) + Step}
		for id, value := range s.Shown {
			if id != row.Project {
				shown[id] = value
			}
		}
		s.Shown = shown
	}
	return s
}

func (s State) limit(project string) int { return max(Step, s.Shown[project]) }

func clean(value string) string {
	return strings.Join(strings.FieldsFunc(value, func(r rune) bool { return r < 32 || r >= 127 && r < 160 }), " ")
}
