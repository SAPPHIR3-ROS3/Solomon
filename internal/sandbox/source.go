package sandbox

import "embed"

//go:embed sdk/*.go
var SDK embed.FS
