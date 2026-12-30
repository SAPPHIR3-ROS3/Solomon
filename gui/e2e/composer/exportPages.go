//go:build ignore

// Reads a JSON list of pages and prints the list of exported files.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets/standalone"
)

func main() {
	var pages []string
	if err := json.NewDecoder(os.Stdin).Decode(&pages); err != nil {
		log.Fatal(err)
	}
	for i, page := range pages {
		pages[i] = standalone.Page("Probe", page)
	}
	if err := json.NewEncoder(os.Stdout).Encode(pages); err != nil {
		log.Fatal(err)
	}
}
