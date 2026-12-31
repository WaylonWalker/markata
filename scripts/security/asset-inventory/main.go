// Command asset-inventory exports the default CDN asset registry for security checks.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/WaylonWalker/markata/pkg/assets"
)

func main() {
	if err := json.NewEncoder(os.Stdout).Encode(assets.Registry()); err != nil {
		log.Fatal(err)
	}
}
