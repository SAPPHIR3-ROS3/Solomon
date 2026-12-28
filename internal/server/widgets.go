package server

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

type apiWidgetItem struct {
	Name   string `json:"name"`
	MIME   string `json:"mime"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	URL    string `json:"url"`
}

type apiWidget struct {
	ID        string             `json:"id"`
	Type      string             `json:"type"`
	Title     string             `json:"title,omitempty"`
	Intent    string             `json:"intent,omitempty"`
	Network   []widgets.Endpoint `json:"network,omitempty"`
	CreatedAt time.Time          `json:"createdAt"`
	Valid     bool               `json:"valid"`
	Error     string             `json:"error,omitempty"`
	Items     []apiWidgetItem    `json:"items"`
}

func (a *chatAPI) handleChatWidgetRoute(w http.ResponseWriter, r *http.Request, projectID, chatID string, parts []string) {
	isFetch := r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "fetch"
	if (r.Method != http.MethodGet && !isFetch) || len(parts) < 1 || len(parts) > 2 || !widgets.ValidID(parts[0]) {
		writeAPIError(w, http.StatusNotFound, widgets.ErrNotFound)
		return
	}
	root := widgets.RootChat(projectID, chatID)
	widget, err := widgets.Get(projectID, root, parts[0])
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, widgets.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeAPIError(w, status, err)
		return
	}
	if isFetch {
		a.handleWidgetFetch(w, r, projectID, chatID, widget)
		return
	}
	if len(parts) == 1 {
		writeJSON(w, http.StatusOK, widgetForAPI(projectID, root, chatID, widget))
		return
	}
	index, err := strconv.Atoi(parts[1])
	if err != nil || index < 0 || index >= len(widget.Items) {
		writeAPIError(w, http.StatusNotFound, widgets.ErrNotFound)
		return
	}
	item := widget.Items[index]
	data, err := widgets.ReadItem(projectID, root, item)
	if err != nil {
		writeAPIError(w, http.StatusConflict, err)
		return
	}
	w.Header().Set("Content-Type", item.MIME)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", strconv.Quote(item.SHA256))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

func widgetForAPI(projectID, root, chatID string, widget widgets.Widget) apiWidget {
	out := apiWidget{ID: widget.ID, Type: widget.Type, Title: widget.Title, Intent: widget.Intent, Network: widget.Network, CreatedAt: widget.CreatedAt, Valid: true, Items: make([]apiWidgetItem, 0, len(widget.Items))}
	if err := widgets.Verify(projectID, root, widget); err != nil {
		out.Valid = false
		out.Error = err.Error()
	}
	for index, item := range widget.Items {
		out.Items = append(out.Items, apiWidgetItem{
			Name:   item.Name,
			MIME:   item.MIME,
			Width:  item.Width,
			Height: item.Height,
			URL:    fmt.Sprintf("%s/%s/chats/%s/widgets/%s/%d", chatAPIPath, url.PathEscape(projectID), url.PathEscape(chatID), widget.ID, index),
		})
	}
	return out
}
