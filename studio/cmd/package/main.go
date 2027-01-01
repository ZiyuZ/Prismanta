package main

import (
	"log"
	"os"

	"github.com/ZiyuZ/Prismanta/studio/release"
)

func main() {
	if len(os.Args) != 5 || (os.Args[4] != "legacy" && os.Args[4] != "standalone") {
		log.Fatal("expected TAG INPUT OUTPUT legacy|standalone")
	}
	if err := release.Bundle(os.Args[1], os.Args[2], os.Args[3], os.Args[4] == "legacy"); err != nil {
		log.Fatal(err)
	}
}
