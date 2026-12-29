package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
)

const pmftMagic = 0x54464D50 // 'PMFT'

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: fwfooter <G100DLDR.BIN>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(data) < 8 || string(data[:4]) != "G100" {
		fmt.Fprintln(os.Stderr, "fwfooter: missing G100 magic")
		os.Exit(1)
	}
	if len(data) >= 24 && binary.LittleEndian.Uint32(data[len(data)-16:]) == pmftMagic &&
		int(binary.LittleEndian.Uint32(data[len(data)-12:])) == len(data)-16 {
		data = data[:len(data)-16]
	}
	var footer [16]byte
	binary.LittleEndian.PutUint32(footer[0:], pmftMagic)
	binary.LittleEndian.PutUint32(footer[4:], uint32(len(data)))
	binary.LittleEndian.PutUint32(footer[8:], crc32.ChecksumIEEE(data))
	if err := os.WriteFile(os.Args[1], append(data, footer[:]...), 0644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
