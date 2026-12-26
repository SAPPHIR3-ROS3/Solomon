package whisper

func Vectors() bool { return vectors }

func DisableVectors() (restore func()) {
	previous := vectors
	vectors = false
	return func() { vectors = previous }
}
