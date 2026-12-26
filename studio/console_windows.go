package main

import (
	"os"
	"syscall"
)

func init() {
	consoleOutput = func(f *os.File) *os.File {
		if _, err := f.Stat(); err == nil {
			return f
		}
		attach := syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole")
		if ok, _, _ := attach.Call(0xffffffff); ok != 0 {
			if out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
				return out
			}
		}
		return f
	}
}
