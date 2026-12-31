package vectors

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/localmodel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const (
	Size      = 256
	modelName = "embeddinggemma-2-Q8_0.gguf"
	revision  = "6ea3e3a309d12a4779cfda98b8c19800d2d5da71"
)

type Embedder interface {
	Model() string
	Prepare(ctx context.Context, progress func(percent int)) error
	Question(ctx context.Context, text string) ([]float32, error)
	Document(ctx context.Context, title, text string) ([]float32, error)
	Stop()
}

var source = localmodel.Source{
	URL:   "https://huggingface.co/ggml-org/embeddinggemma-2-GGUF/resolve/" + revision + "/" + modelName,
	Name:  modelName,
	Bytes: 309855456,
	Hash:  "2188ac1deca4b77dffefd603c2776a9d76d9d74ec01841392982ebb840b09135",
}

//go:embed reference.json
var referenceData []byte

type reference struct {
	Text   string    `json:"text"`
	Vector []float32 `json:"vector"`

	Neutral  []string  `json:"neutral"`
	Question []float32 `json:"question"`
	Document []float32 `json:"document"`
}

var originalVector = sync.OnceValue(func() (original reference) {
	if err := json.Unmarshal(referenceData, &original); err != nil {
		panic(err)
	}
	return original
})

var Default Embedder = &local{fetch: fetchModel, installed: installedModel, reference: originalVector}

func fetchModel(ctx context.Context, progress func(percent int)) error {
	dir, err := paths.ModelDir("embedding")
	if err != nil {
		return err
	}
	_, err = localmodel.Fetch(ctx, source, dir, progress)
	return err
}

func installedModel() (string, error) {
	dir, err := paths.ModelDir("embedding")
	if err != nil {
		return "", err
	}
	path, installed := localmodel.Installed(source, dir)
	if !installed {
		return "", errors.New("the model for the search by meaning is not downloaded")
	}
	return path, nil
}
