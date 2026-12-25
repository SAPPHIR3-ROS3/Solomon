package sidebar

import (
	"slices"
	"time"

	"solomon-tui-prototypes/daemon"
)

type Kind string

const (
	Project   Kind = "project"
	Chat      Kind = "chat"
	More      Kind = "more"
	Completed Kind = "completed"
)

type Row struct {
	Kind      Kind
	Project   string
	Chat      string
	Title     string
	Detail    string
	At        time.Time
	Count     int
	Folded    bool
	Pinned    bool
	Working   bool
	Awaiting  bool
	Done      bool
	Inbox     bool
	Subagents []string
}

func (r Row) Key() string { return string(r.Kind) + ":" + r.Project + ":" + r.Chat }

func (r Row) Height() int {
	if r.Kind == Chat && r.Inbox && !r.Done || r.Kind == Completed {
		return 2
	}
	return 1
}

func (r Row) CanComplete() bool {
	return r.Kind == Chat && r.Inbox && (r.Done || !r.Pinned && !r.Working && !r.Awaiting)
}

func (s State) Rows() []Row {
	inbox := s.Data.Version != daemon.SidebarList
	var rows, done []Row
	hidden := 0
	for _, project := range s.Data.Projects {
		folded, changed := s.Folded[project.ID]
		if !changed {
			folded = project.ChatsCollapsed
		}
		heading := Row{Kind: Project, Project: project.ID, Title: clean(project.Name), Folded: folded}
		var pinned, recent []Row
		hidden += project.CompletedCount
		for _, chat := range project.Chats {
			row := Row{
				Kind: Chat, Project: project.ID, Chat: chat.ID, Title: clean(chat.Title), At: chat.LastMessageAt, Inbox: inbox,
				Pinned: slices.Contains(project.PinnedChats, chat.ID), Working: s.Activity.Working[chat.ID],
				Awaiting: s.Activity.Awaiting[chat.ID], Subagents: s.Activity.Subagents[chat.ID],
			}
			if chat.Completed {
				hidden--
			}
			switch {
			case inbox && chat.Completed && !row.Pinned && !row.Working && !row.Awaiting:
				row.Done, row.Detail = true, heading.Title
				done = append(done, row)
			case row.Pinned:
				pinned = append(pinned, row)
			default:
				recent = append(recent, row)
			}
		}
		slices.SortStableFunc(pinned, func(a, b Row) int {
			return slices.Index(project.PinnedChats, a.Chat) - slices.Index(project.PinnedChats, b.Chat)
		})
		newestFirst(recent)
		more := false
		if !inbox {
			limit := max(1, s.limit(project.ID)-len(pinned))
			more = len(recent) > limit
			recent = recent[:min(limit, len(recent))]
		}
		if folded {
			for _, row := range slices.Concat(pinned, recent) {
				heading.Awaiting = heading.Awaiting || row.Awaiting
			}
			rows = append(rows, heading)
			continue
		}
		rows = append(rows, heading)
		rows = append(rows, pinned...)
		rows = append(rows, recent...)
		if more {
			rows = append(rows, Row{Kind: More, Project: project.ID, Title: "Show more"})
		}
	}
	total := len(done) + max(0, hidden)
	if !inbox || total == 0 {
		return rows
	}
	rows = append(rows, Row{Kind: Completed, Title: "Completed", Count: total, Folded: s.CompletedFolded})
	if s.CompletedFolded {
		return rows
	}
	newestFirst(done)
	limit := s.CompletedLimit()
	rows = append(rows, done[:min(limit, len(done))]...)
	if total > limit {
		rows = append(rows, Row{Kind: More, Title: "Show more"})
	}
	return rows
}

func newestFirst(rows []Row) {
	slices.SortStableFunc(rows, func(a, b Row) int { return b.At.Compare(a.At) })
}
