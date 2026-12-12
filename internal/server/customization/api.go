package customization

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

// API is deliberately daemon-owned. The mutex serializes file
// rewrites so a rule reorder cannot race a simultaneous edit from another
// client (for example a browser and the Wails window).
type API struct {
	mu sync.Mutex
}

type apiCustomizationScore struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Value int    `json:"value"`
}

type apiCustomizationItem struct {
	Disabled bool                    `json:"disabled,omitempty"`
	Badge    string                  `json:"badge,omitempty"`
	Detail   string                  `json:"detail"`
	ID       string                  `json:"id"`
	Scores   []apiCustomizationScore `json:"scores,omitempty"`
	Title    string                  `json:"title"`
}

type apiRolesCharacteristic struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type apiRolesTable struct {
	Catalog         []apiRolesCharacteristic `json:"catalog"`
	Characteristics []string                 `json:"characteristics"`
	Max             int                      `json:"max"`
}

type apiPromptTemplate struct {
	Content  string `json:"content"`
	ID       string `json:"id"`
	Modified bool   `json:"modified"`
	Title    string `json:"title"`
}

func New() *API { return &API{} }

func (a *API) HandleGlobalAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var request struct {
		Content *string `json:"content"`
	}
	if r.Method == http.MethodPost {
		if err := decodeJSONBody(w, r, &request, 256<<10); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		if request.Content == nil {
			writeAPIError(w, http.StatusBadRequest, errors.New("content is required"))
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p, err := paths.EnsureGlobalAgentsPath()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	if request.Content != nil {
		if err := os.WriteFile(p, []byte(*request.Content), 0o600); err != nil {
			writeAPIError(w, http.StatusInternalServerError, err)
			return
		}
	}
	content, err := paths.ReadGlobalAgents(r.Context(), p)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"globalAgents": map[string]string{"path": p, "content": string(content)}})
}

func (a *API) handleCatalogGET(w http.ResponseWriter, r *http.Request, key string, reader func() ([]apiCustomizationItem, error)) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := reader()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{key: items})
}

func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("/__solomon/rules", a.handleRules)
	mux.HandleFunc("/__solomon/rules/reorder", a.handleReorderRules)
	mux.HandleFunc("/__solomon/rules/update", a.handleUpdateRule)
	mux.HandleFunc("/__solomon/rules/delete", a.handleDeleteRule)
	mux.HandleFunc("/__solomon/skills", a.handleSkills)
	mux.HandleFunc("/__solomon/mcps", a.handleMCPs)
	mux.HandleFunc("/__solomon/subagents", a.handleSubagents)
	mux.HandleFunc("/__solomon/subagents/update", a.handleUpdateSubagent)
	mux.HandleFunc("/__solomon/subagents/delete", a.handleDeleteSubagent)
	mux.HandleFunc("/__solomon/roles-table", a.handleRolesTable)
	mux.HandleFunc("/__solomon/promptTemplates", a.handlePromptTemplates)
	mux.HandleFunc("/__solomon/promptTemplate", a.handlePromptTemplate)
	mux.HandleFunc("/__solomon/promptTemplates/update", a.handleUpdatePromptTemplate)
	mux.HandleFunc("/__solomon/promptTemplates/reset", a.handleResetPromptTemplate)
	mux.HandleFunc("/__solomon/globalAgents", a.HandleGlobalAgents)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPIError(w http.ResponseWriter, status int, err error) {
	message := "request failed"
	if err != nil && strings.TrimSpace(err.Error()) != "" {
		message = err.Error()
	}
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, out any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(out)
}
