// source_identity fingerprints source inputs before compilation and version stamping.
package main

import (
	"fmt"
	"os"

	"solomon/internal/updater"
)

func main() {
	tree, err := updater.SnapshotSourceTree(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(tree)
}
