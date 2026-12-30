package sdk

import (
	"fmt"
	"strings"
)

type MemoryEntry struct {
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Quote      string `json:"quote,omitempty"`
	Keywords   string `json:"keywords,omitempty"`
	Wing       string `json:"wing"`
	Room       string `json:"room"`
	Everywhere bool   `json:"everywhere,omitempty"`
}

type MemoryChange struct {
	ID          string `json:"id"`
	Kind        string `json:"kind,omitempty"`
	Text        string `json:"text,omitempty"`
	Quote       string `json:"quote,omitempty"`
	Keywords    string `json:"keywords,omitempty"`
	Wing        string `json:"wing,omitempty"`
	Room        string `json:"room,omitempty"`
	Everywhere  bool   `json:"everywhere,omitempty"`
	AllProjects bool   `json:"allProjects,omitempty"`
}

type RecallOptions struct {
	Query       string `json:"query,omitempty"`
	Wing        string `json:"wing,omitempty"`
	Room        string `json:"room,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Depth       int    `json:"depth,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	AllProjects bool   `json:"allProjects,omitempty"`
}

type Memory struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Text      string   `json:"text"`
	Quote     string   `json:"quote"`
	Keywords  string   `json:"keywords"`
	Wing      string   `json:"wing"`
	Room      string   `json:"room"`
	RoomID    string   `json:"roomId"`
	Project   string   `json:"project"`
	Pending   bool     `json:"pending"`
	Previous  string   `json:"previous"`
	Chats     []string `json:"chats"`
	UpdatedAt string   `json:"updated_at"`
	Why       string   `json:"why"`
}

type MemoryLink struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	Text string `json:"text"`
}

type MemoryRoom struct {
	ID       string `json:"id"`
	Wing     string `json:"wing"`
	Name     string `json:"name"`
	Memories int    `json:"memories"`
}

type Memories struct {
	Memories []Memory     `json:"memories"`
	Links    []MemoryLink `json:"links"`
	Rooms    []MemoryRoom `json:"rooms"`
}

func Remember(entry MemoryEntry, intent string) (Memory, error) {
	return callStructured[Memory]("remember", entry, intent)
}

func Recall(options RecallOptions, intent string) (Memories, error) {
	return callStructured[Memories]("recall", options, intent)
}

func Update(change MemoryChange, intent string) (Memory, error) {
	return callStructured[Memory]("update", change, intent)
}

func Link(from, to, text string, allProjects bool, intent string) (MemoryLink, error) {
	return callStructured[MemoryLink]("link", map[string]any{"from": from, "to": to, "text": text, "allProjects": allProjects}, intent)
}

func Forget(id string, allProjects bool, intent string) error {
	_, err := callStructured[struct{}]("forget", map[string]any{"id": id, "allProjects": allProjects}, intent)
	return err
}

func (m Memory) String() string {
	kind := m.Kind
	if m.Pending {
		kind += " waiting for the user's approval"
	}
	lines := []string{
		fmt.Sprintf("%s | %s | wing %s, room %s (%s) | %s | %s", m.ID, kind, m.Wing, m.Room, m.RoomID, m.Project, m.UpdatedAt),
		"    " + m.Text,
	}
	for _, detail := range [][2]string{{"quote", m.Quote}, {"before", m.Previous}, {"why", m.Why}, {"chats", strings.Join(m.Chats, " ")}} {
		if detail[1] != "" {
			lines = append(lines, "    "+detail[0]+": "+cellText(detail[1]))
		}
	}
	return strings.Join(lines, "\n")
}

func (m Memories) String() string {
	var out []string
	for _, memory := range m.Memories {
		out = append(out, memory.String())
	}
	for _, link := range m.Links {
		out = append(out, fmt.Sprintf("%s | %s -> %s | %s", link.ID, link.From, link.To, link.Text))
	}
	for _, room := range m.Rooms {
		out = append(out, fmt.Sprintf("%s | wing %s, room %s | %d memories", room.ID, room.Wing, room.Name, room.Memories))
	}
	return strings.Join(append(out, fmt.Sprintf("(%d memories)", len(m.Memories))), "\n")
}
