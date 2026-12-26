package main

import (
	"log"
	"os"

	"github.com/ZiyuZ/Prismanta/studio/release"
)

func main() {
	if len(os.Args) != 6 {
		log.Fatal("expected MODE TAG INPUT OUTPUT FIRMWARE_VERSION")
	}
	if err := release.Bundle(os.Args[1], os.Args[2], os.Args[3], os.Args[4], os.Args[5]); err != nil {
		log.Fatal(err)
	}
}
