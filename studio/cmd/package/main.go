package main

import (
	"log"
	"os"

	"github.com/ZiyuZ/Prismanta/studio/release"
)

func main() {
	if len(os.Args) != 5 {
		log.Fatal("expected TAG STUDIO_DIR FIRMWARE OUTPUT")
	}
	if err := release.Bundle(os.Args[1], os.Args[2], os.Args[3], os.Args[4]); err != nil {
		log.Fatal(err)
	}
}
