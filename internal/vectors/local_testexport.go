package vectors

import "context"

func LocalForTest(path string, vector []float32) Embedder {
	original := originalVector()
	if vector != nil {
		original = reference{Text: original.Text, Vector: vector, Question: make([]float32, len(vector)), Document: make([]float32, len(vector))}
	}
	return &local{
		fetch:     func(context.Context, func(percent int)) error { return nil },
		installed: func() (string, error) { return path, nil },
		reference: func() reference { return original },
	}
}

func ReferenceForTest() (text string, neutral []string, question, document []float32) {
	original := originalVector()
	return original.Text, original.Neutral, original.Question, original.Document
}
