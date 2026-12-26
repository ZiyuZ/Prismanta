// Offline smoke captures for a supplied simulator DLL.
package main

import (
	"flag"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/simulator"
)

func main() {
	dll := flag.String("dll", "", "simulator DLL")
	pack := flag.String("lut", "", "NLUT pack or virtual card")
	out := flag.String("out", "smoke_out", "capture directory")
	flag.Parse()
	if *dll == "" {
		log.Fatal("--dll is required")
	}
	path, err := filepath.Abs(*dll)
	if err != nil {
		log.Fatal(err)
	}
	e, err := simulator.LoadDLL(path)
	if err != nil {
		log.Fatal(err)
	}
	defer e.Close()
	if *pack != "" {
		err = e.Open(*pack)
	} else {
		fs, err := film.Library()
		if err != nil {
			log.Fatal(err)
		}
		shelf, err := film.Load("", fs, false)
		if err != nil {
			log.Fatal(err)
		}
		card, _, err := camera.Preview(shelf, "", -1)
		if err != nil {
			log.Fatal(err)
		}
		if err = e.Mount(card, -1, 0); err != nil {
			log.Fatal(err)
		}
	}
	if err != nil {
		log.Fatal(err)
	}
	if err = os.MkdirAll(*out, 0700); err != nil {
		log.Fatal(err)
	}
	e.Language(0)
	for i, name := range []string{"01_home_zh.png", "02_enter_zh.png", "03_enter_en.png"} {
		if i == 1 {
			e.Key(5)
		}
		if i == 2 {
			e.Language(1)
		}
		image, _ := e.Frame(0, 0, false)
		f, err := os.Create(filepath.Join(*out, name))
		if err != nil {
			log.Fatal(err)
		}
		err = png.Encode(f, image)
		if closeErr := f.Close(); closeErr != nil {
			log.Fatal(closeErr)
		}
		if err != nil {
			log.Fatal(err)
		}
	}
}
