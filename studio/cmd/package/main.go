package main

import (
	"log"
	"os"

	"github.com/ZiyuZ/Prismanta/studio/release"
)

func main() {
	if len(os.Args) != 4 {
		log.Fatal("expected TAG INPUT OUTPUT")
	}
	if err := release.Bundle(os.Args[1], os.Args[2], os.Args[3]); err != nil {
		log.Fatal(err)
	}
}
