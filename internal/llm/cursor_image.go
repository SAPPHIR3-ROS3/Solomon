package llm

import (
	"context"

	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
)

// cursorImageGenerator uses the native image tool of the Cursor Agent, which
// chooses the image model and has no quality setting.
type cursorImageGenerator struct {
	backend *cursorSubBackend
}

func (g cursorImageGenerator) Generate(ctx context.Context, req imagegen.Request) (imagegen.Image, error) {
	ctx, cancel := context.WithTimeout(ctx, imageRequestTimeout)
	defer cancel()
	references := make([]cursorauth.AgentImage, 0, len(req.References))
	for _, reference := range req.References {
		references = append(references, cursorauth.AgentImage{Data: reference.Data, Mime: reference.MIME, Filename: reference.Name})
	}
	prompt := cursorauth.ImagePrompt(req.Prompt, req.Aspect.CursorRatio(), references)
	session, err := g.backend.openCursorAgent(ctx, func(key string) (*cursorauth.AgentSession, error) {
		return cursorauth.OpenAgentSession(ctx, key, cursorauth.ImageAgentModel, "", prompt, cursorAgentParams("", false), nil, nil, nil)
	})
	if err != nil {
		return imagegen.Image{}, err
	}
	defer session.Close()
	data, err := session.ReceiveImage(ctx, references)
	if err != nil {
		return imagegen.Image{}, err
	}
	model := imagegen.SoftwareAgent(data)
	if model == "" {
		model = imagegen.CursorModel
	}
	return imagegen.Image{Data: data, Model: model}, nil
}
