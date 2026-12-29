package codex

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/versionkey"
)

const lunaLifetime = time.Hour

type lunaEntry struct {
	model string
	until time.Time
}

var (
	lunaMu     sync.Mutex
	lunaModels = map[string]lunaEntry{}
)

// LunaModel returns the newest Luna model of the account, or "" when it has none.
func LunaModel(ctx context.Context, bearer, accountID string) (string, error) {
	lunaMu.Lock()
	defer lunaMu.Unlock()
	if entry, ok := lunaModels[accountID]; ok && time.Now().Before(entry.until) {
		return entry.model, nil
	}
	models, err := ListModels(ctx, bearer, accountID)
	if err != nil {
		return "", err
	}
	model := NewestLuna(models)
	lunaModels[accountID] = lunaEntry{model: model, until: time.Now().Add(lunaLifetime)}
	return model, nil
}

func NewestLuna(models []string) string {
	newest := ""
	for _, model := range models {
		if slices.Contains(strings.Split(strings.ToLower(model), "-"), "luna") && (newest == "" || versionkey.Compare(versionkey.Digits(model), versionkey.Digits(newest)) > 0) {
			newest = model
		}
	}
	return newest
}
