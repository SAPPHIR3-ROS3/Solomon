package customization

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

func (a *API) handleSkills(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPatch || r.Method == http.MethodDelete || (r.Method == http.MethodGet && r.URL.Query().Get("id") != "") {
		a.editSkill(w, r)
		return
	}
	if r.Method == http.MethodPost {
		a.addSkill(w, r)
		return
	}
	a.handleCatalogGET(w, r, "skills", readGlobalSkills)
}

func (a *API) handleMCPs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var request struct {
			ID       string `json:"id"`
			Disabled *bool  `json:"disabled"`
		}
		if err := decodeJSONBody(w, r, &request, 4096); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		if request.Disabled == nil {
			writeAPIError(w, http.StatusBadRequest, errors.New("disabled is required"))
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if err := setMCPDisabled(request.ID, *request.Disabled); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		items, err := readMCPs()
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"mcps": items})
		return
	}
	a.handleCatalogGET(w, r, "mcps", readMCPs)
}

// Preserve credentials and extension fields when toggling a server.
func setMCPDisabled(id string, disabled bool) error {
	return mcp.EditConfigFile(func(current []byte) ([]byte, error) {
		return withMCPDisabled(current, id, disabled)
	})
}

func withMCPDisabled(b []byte, id string, disabled bool) ([]byte, error) {
	var document map[string]json.RawMessage
	if err := json.Unmarshal(b, &document); err != nil {
		return nil, err
	}
	var servers map[string]json.RawMessage
	if err := json.Unmarshal(document["mcpServers"], &servers); err != nil {
		return nil, err
	}
	raw, ok := servers[id]
	if !ok {
		return nil, errors.New("MCP server not found")
	}
	var server map[string]json.RawMessage
	if err := json.Unmarshal(raw, &server); err != nil {
		return nil, err
	}
	if server == nil {
		return nil, errors.New("invalid MCP server object")
	}
	var err error
	server["disabled"], err = json.Marshal(disabled)
	if err != nil {
		return nil, err
	}
	servers[id], err = json.Marshal(server)
	if err != nil {
		return nil, err
	}
	document["mcpServers"], err = json.Marshal(servers)
	if err != nil {
		return nil, err
	}
	b, err = json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func readGlobalSkills() ([]apiCustomizationItem, error) {
	path, err := paths.SkillsRegistryPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []apiCustomizationItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	var document struct {
		Global map[string]struct {
			Name        string `json:"name"`
			Disabled    bool   `json:"disabled"`
			FrontMatter struct {
				Description string `json:"description"`
			} `json:"front_matter"`
		} `json:"global"`
	}
	if err := json.Unmarshal(b, &document); err != nil {
		return nil, err
	}
	items := make([]apiCustomizationItem, 0, len(document.Global))
	for id, value := range document.Global {
		title := strings.TrimSpace(value.Name)
		if title == "" {
			title = id
		}
		items = append(items, apiCustomizationItem{Detail: strings.TrimSpace(value.FrontMatter.Description), Disabled: value.Disabled, ID: id, Title: title})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Title < items[j].Title })
	return items, nil
}

func readMCPs() ([]apiCustomizationItem, error) {
	path, err := paths.MCPConfigPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []apiCustomizationItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	var document struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &document); err != nil {
		return nil, err
	}
	items := make([]apiCustomizationItem, 0, len(document.Servers))
	for id, raw := range document.Servers {
		var server struct {
			Disabled bool   `json:"disabled"`
			Command  string `json:"command"`
			Type     string `json:"type"`
			URL      string `json:"url"`
		}
		_ = json.Unmarshal(raw, &server)
		detail := strings.TrimSpace(server.URL)
		if detail == "" {
			detail = strings.TrimSpace(server.Command)
		}
		if detail == "" {
			detail = strings.TrimSpace(server.Type)
		}
		items = append(items, apiCustomizationItem{Detail: detail, ID: id, Title: id, Disabled: server.Disabled})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Title < items[j].Title })
	return items, nil
}
