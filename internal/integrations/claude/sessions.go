package claude

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

type SessionStore struct{}

func (SessionStore) Load(ctx context.Context, conversation string) (string, error) {
	db, err := openSessions(ctx)
	if err != nil {
		return "", err
	}
	defer db.Close()
	content, err := database.ClaudeSession(ctx, db.DB, conversation)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(content), nil
}

func (SessionStore) Save(ctx context.Context, conversation, session string) error {
	content, err := base64.StdEncoding.DecodeString(session)
	if err != nil {
		return fmt.Errorf("decode Claude session: %w", err)
	}
	db, err := openSessions(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	return database.SaveClaudeSession(ctx, db.DB, conversation, content)
}

func openSessions(ctx context.Context) (*database.Lease, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return nil, err
	}
	return database.BorrowData(ctx, home)
}
