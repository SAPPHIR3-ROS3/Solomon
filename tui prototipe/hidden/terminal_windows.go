package hidden

import "os"

func hide(*os.File) (func(), error) { return func() {}, nil }
