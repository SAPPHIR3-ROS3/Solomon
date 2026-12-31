package speech

import (
	"context"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/localmodel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const (
	ModelEnv  = "SOLOMON_SPEECH_MODEL"
	modelName = "ggml-base-q5_1.bin"
)

var source = localmodel.Source{
	URL:   "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/" + modelName,
	Name:  modelName,
	Bytes: 59707625,
	Hash:  "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898",
}

func modelPath(ctx context.Context) (string, error) {
	if path := strings.TrimSpace(os.Getenv(ModelEnv)); path != "" {
		return path, nil
	}
	dir, err := paths.ModelDir("speech")
	if err != nil {
		return "", err
	}
	return localmodel.Fetch(ctx, source, dir, nil)
}
