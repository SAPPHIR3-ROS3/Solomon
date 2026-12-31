package console

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/capture"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/meaning"
)

const Usage = `memory                               wings, rooms, rules to approve and reading progress
memory search <words>                find memories, then follow their links
memory latest [<n>]                  most recent memories
memory open <id>                     a memory (d12) or a room (r3), with links and earlier versions
memory edit <id> <field> <value>     field: text, keywords, kind, wing, room
memory everywhere <id>               make a memory available in every project
memory approve <id>                  approve a rule
memory undo <id> [<version>]         go back to an earlier version
memory link <id> <id> <text>         connect two memories or rooms
memory forget <id> [--yes]           delete a memory, a link, or a room with --yes
memory read <n>                      read n chats now, ignoring pace and quota; 0 cancels
memory pause | resume                stop or restart the automatic reading
memory pace <n>                      chats read per hour, 1-60
memory import <app> [--confirm token] [text]   preview or save globally; import prompt for instructions
memory obsidian export|import <dir>  write new notes or read edits
memory meaning on | off              search by meaning; on downloads a 310 MB model`

type command struct {
	arguments int
	changes   bool
	run       func(ctx context.Context, args []string, out io.Writer) error
}

var commands = map[string]command{
	"import":     {arguments: 1, changes: true, run: importNotes},
	"obsidian":   {arguments: 2, changes: true, run: obsidian},
	"search":     {arguments: 1, run: search},
	"latest":     {run: recent},
	"open":       {arguments: 1, run: open},
	"edit":       {arguments: 3, changes: true, run: edit},
	"everywhere": {arguments: 1, changes: true, run: everywhere},
	"approve":    {arguments: 1, changes: true, run: approve},
	"undo":       {arguments: 1, changes: true, run: undo},
	"link":       {arguments: 3, changes: true, run: link},
	"forget":     {arguments: 1, changes: true, run: forget},
	"read":       {arguments: 1, changes: true, run: readNow},
	"pause": {changes: true, run: func(ctx context.Context, _ []string, out io.Writer) error {
		return set(ctx, out, "memory.capture", false)
	}},
	"resume": {changes: true, run: func(ctx context.Context, _ []string, out io.Writer) error {
		return set(ctx, out, "memory.capture", true)
	}},
	"pace":    {arguments: 1, changes: true, run: pace},
	"meaning": {arguments: 1, changes: true, run: byMeaning},
}

func Run(ctx context.Context, args []string, out io.Writer, mayChange bool) error {
	if len(args) == 0 {
		return overview(ctx, out)
	}
	name := strings.ToLower(args[0])
	if name == "help" || name == "-h" || name == "--help" {
		_, err := fmt.Fprintln(out, Usage)
		return err
	}
	command, ok := commands[name]
	if !ok {
		return fmt.Errorf("unknown memory command %q\n%s", args[0], Usage)
	}
	if len(args)-1 < command.arguments {
		return fmt.Errorf("memory %s needs more arguments\n%s", name, Usage)
	}
	if command.changes && !mayChange {
		return fmt.Errorf("memory %s changes the memory and needs an interactive terminal", name)
	}
	return command.run(ctx, args[1:], out)
}

func overview(ctx context.Context, out io.Writer) error {
	found, err := memory.Browse(ctx)
	if err != nil {
		return err
	}
	total := 0
	for _, room := range found.Rooms {
		total += room.Memories
	}
	fmt.Fprintf(out, "%d memories in %d rooms\n", total, len(found.Rooms))
	wing := ""
	for _, room := range found.Rooms {
		if !strings.EqualFold(room.Wing, wing) {
			wing = room.Wing
			fmt.Fprintf(out, "\n%s\n", wing)
		}
		fmt.Fprintf(out, "  %-6s %s (%d)\n", room.ID, room.Name, room.Memories)
	}
	if len(found.Waiting) > 0 {
		fmt.Fprintln(out, "\nrules waiting for your approval")
		for _, rule := range found.Waiting {
			fmt.Fprintf(out, "  %-6s %s\n", rule.ID, rule.Text)
		}
	}
	status, err := capture.ReadStatus(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(out)
	return progress(out, status)
}

func progress(out io.Writer, status *capture.Status) error {
	fmt.Fprintf(out, "chats: %d read, %d left, %d skipped, %d failed; %d memories saved\n", status.Read, status.Remaining, status.Skipped, status.Failed, status.Saved)
	if status.ChatsPerHour > 0 && status.Remaining > 0 {
		fmt.Fprintf(out, "pace: %d per hour, about %g hours left\n", status.ChatsPerHour, status.HoursLeft)
	}
	if status.Urgent > 0 {
		fmt.Fprintf(out, "to read now: %d\n", status.Urgent)
	}
	switch {
	case status.Reading != "":
		fmt.Fprintf(out, "reading: %s\n", status.Reading)
	case status.Waiting != "":
		fmt.Fprintf(out, "waiting: %s\n", status.Waiting)
	}
	if !status.NextAt.IsZero() {
		fmt.Fprintf(out, "next: %s\n", status.NextAt.Local().Format(time.DateTime))
	}
	if status.Problem != "" {
		fmt.Fprintf(out, "last problem: %s\n", status.Problem)
	}
	fmt.Fprintf(out, "search by meaning: %s\n", describeMeaning(status.Meaning))
	return nil
}

func search(ctx context.Context, args []string, out io.Writer) error {
	return list(ctx, out, memory.Query{Text: strings.Join(args, " ")})
}

func recent(ctx context.Context, args []string, out io.Writer) error {
	query := memory.Query{}
	if len(args) > 0 {
		limit, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("%q is not a number", args[0])
		}
		query.Limit = limit
	}
	return list(ctx, out, query)
}

func list(ctx context.Context, out io.Writer, query memory.Query) error {
	found, err := memory.Recall(ctx, memory.Scope{AllProjects: true}, query)
	if err != nil {
		return err
	}
	if len(found.Memories) == 0 {
		_, err := fmt.Fprintln(out, "no memories found")
		return err
	}
	for _, drawer := range found.Memories {
		fmt.Fprintf(out, "%-6s %s\n       %s\n", drawer.ID, drawer.Text, details(drawer))
	}
	return nil
}

func details(drawer memory.Drawer) string {
	parts := []string{drawer.Kind, drawer.Wing + " / " + drawer.Room}
	if drawer.Pending {
		parts[0] = "rule waiting for approval"
	}
	if drawer.Why != "" {
		parts = append(parts, drawer.Why)
	}
	return strings.Join(parts, " · ")
}

func open(ctx context.Context, args []string, out io.Writer) error {
	page, err := memory.Open(ctx, args[0])
	if err != nil {
		return err
	}
	if page.Room != nil {
		fmt.Fprintf(out, "%s / %s (%s)\n", page.Room.Wing, page.Room.Name, page.Room.ID)
		for _, drawer := range page.Memories {
			fmt.Fprintf(out, "  %-6s %s\n", drawer.ID, drawer.Text)
		}
	} else if err := show(out, *page.Memory); err != nil {
		return err
	}
	if len(page.Neighbors) > 0 {
		fmt.Fprintln(out, "\nlinks")
		for _, neighbor := range page.Neighbors {
			arrow := "<-"
			if neighbor.Outgoing {
				arrow = "->"
			}
			fmt.Fprintf(out, "  %-6s %s %s: %s\n", neighbor.Link, arrow, neighbor.Why, neighbor.ID+" "+neighbor.Text)
		}
	}
	if len(page.Versions) > 0 {
		fmt.Fprintln(out, "\nearlier versions")
		for _, version := range page.Versions {
			fmt.Fprintf(out, "  %-6d %s (%s / %s, until %s)\n", version.Position, version.Text, version.Wing, version.Room, day(version.ReplacedAt))
		}
	}
	return nil
}

func show(out io.Writer, drawer memory.Drawer) error {
	project := drawer.Project
	if err := memory.NameProjects(&project); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s %s\n%s\n", drawer.ID, drawer.Text, details(drawer))
	for _, field := range [][2]string{{"room", drawer.RoomID}, {"project", project}, {"keywords", drawer.Keywords}, {"quote", drawer.Quote}, {"chats", strings.Join(drawer.Chats, ", ")}, {"updated", day(drawer.UpdatedAt)}} {
		if field[1] != "" {
			fmt.Fprintf(out, "%s: %s\n", field[0], field[1])
		}
	}
	return nil
}

func day(stamp string) string {
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return stamp
	}
	return at.Local().Format(time.DateOnly)
}

func edit(ctx context.Context, args []string, out io.Writer) error {
	return change(ctx, args[0], out, func(entry *memory.Entry) error {
		fields := map[string]*string{"text": &entry.Text, "keywords": &entry.Keywords, "kind": &entry.Kind, "wing": &entry.Wing, "room": &entry.Room}
		field, ok := fields[strings.ToLower(args[1])]
		if !ok {
			return fmt.Errorf("unknown field %q; use text, keywords, kind, wing or room", args[1])
		}
		*field = strings.Join(args[2:], " ")
		return nil
	})
}

func everywhere(ctx context.Context, args []string, out io.Writer) error {
	return change(ctx, args[0], out, func(entry *memory.Entry) error {
		entry.Everywhere = true
		return nil
	})
}

func change(ctx context.Context, id string, out io.Writer, apply func(*memory.Entry) error) error {
	page, err := memory.Open(ctx, id)
	if err != nil {
		return err
	}
	if page.Memory == nil {
		return fmt.Errorf("%s is a room; only memories can be edited", id)
	}
	old := page.Memory
	entry := memory.Entry{Kind: old.Kind, Text: old.Text, Keywords: old.Keywords, Wing: old.Wing, Room: old.Room}
	if err := apply(&entry); err != nil {
		return err
	}
	return shown(out)(memory.Edit(ctx, id, entry))
}

func shown(out io.Writer) func(memory.Drawer, error) error {
	return func(drawer memory.Drawer, err error) error {
		if err != nil {
			return err
		}
		return show(out, drawer)
	}
}

func approve(ctx context.Context, args []string, out io.Writer) error {
	return shown(out)(memory.Approve(ctx, args[0], ""))
}

func undo(ctx context.Context, args []string, out io.Writer) error {
	position := -1
	if len(args) > 1 {
		number, err := strconv.Atoi(args[1])
		if err != nil || number < 0 {
			return fmt.Errorf("%q is not a version number", args[1])
		}
		position = number
	}
	return shown(out)(memory.Restore(ctx, args[0], position))
}

func link(ctx context.Context, args []string, out io.Writer) error {
	link, err := memory.Connect(ctx, memory.Scope{AllProjects: true}, args[0], args[1], strings.Join(args[2:], " "))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s %s -> %s: %s\n", link.ID, link.From, link.To, link.Text)
	return err
}

func forget(ctx context.Context, args []string, out io.Writer) error {
	id := args[0]
	if strings.HasPrefix(id, "r") && (len(args) < 2 || args[1] != "--yes") {
		page, err := memory.Open(ctx, id)
		if err != nil {
			return err
		}
		return fmt.Errorf("%s holds %d memories; to delete them all: memory forget %s --yes", id, len(page.Memories), id)
	}
	if err := memory.Forget(ctx, memory.Scope{AllProjects: true}, id); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "%s deleted\n", id)
	return err
}

func readNow(ctx context.Context, args []string, out io.Writer) error {
	chats, err := strconv.Atoi(args[0])
	if err != nil {
		return fmt.Errorf("%q is not a number", args[0])
	}
	status, err := capture.ReadNow(ctx, chats)
	if err != nil {
		return err
	}
	return progress(out, status)
}

func pace(ctx context.Context, args []string, out io.Writer) error {
	chats, err := strconv.Atoi(args[0])
	if err != nil {
		return errors.New("the pace is a number of chats per hour, 1-60")
	}
	return set(ctx, out, "memory.chats_per_hour", chats)
}

func byMeaning(ctx context.Context, args []string, out io.Writer) error {
	choice := strings.ToLower(args[0])
	if choice != "on" && choice != "off" {
		return errors.New("use memory meaning on or memory meaning off")
	}
	return set(ctx, out, "memory.search_by_meaning", choice == "on")
}

func describeMeaning(status memory.Meaning) string {
	switch status.State {
	case memory.MeaningDownloading:
		return fmt.Sprintf("downloading the model, %d%%", status.Percent)
	case memory.MeaningIndexing:
		return fmt.Sprintf("%d memories to index", status.Missing)
	case memory.MeaningFailed:
		return "not available, " + status.Problem
	}
	return status.State
}

func set(ctx context.Context, out io.Writer, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if _, err := config.UpdateGUIPreferences(config.GUISettingsPatch{Advanced: map[string]json.RawMessage{key: raw}}); err != nil {
		return err
	}
	capture.Wake()
	meaning.Wake()
	_, err = fmt.Fprintf(out, "%s = %s\n", key, raw)
	return err
}

func obsidian(ctx context.Context, args []string, out io.Writer) error {
	n, err := memory.Obsidian(ctx, args[0], strings.Join(args[1:], " "))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%d notes\n", n)
	return err
}

func importNotes(ctx context.Context, args []string, out io.Writer) error {
	if args[0] == "prompt" {
		_, err := fmt.Fprintln(out, memory.ExportPrompt)
		return err
	}
	req := memory.ImportRequest{App: args[0]}
	args = args[1:]
	if len(args) >= 2 && args[0] == "--confirm" {
		req.Confirm = args[1]
		args = args[2:]
	}
	req.Text = strings.Join(args, " ")
	p, err := memory.Import(ctx, req)
	if err != nil {
		return err
	}
	if req.Confirm != "" {
		_, err = fmt.Fprintf(out, "Saved %d memories\n", p.Saved)
		return err
	}
	for _, item := range p.Items {
		fmt.Fprintf(out, "%q [%s] %q\n", item.Quote, item.Kind, item.Text)
	}
	_, err = fmt.Fprintf(out, "%d skipped. Save for all projects by repeating with --confirm %s after the app name.\n", p.Skipped, p.Token)
	return err
}
