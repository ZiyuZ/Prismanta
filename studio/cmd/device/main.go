// Windows camera diagnostics. Passive detection never opens a service session.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		os.Exit(2)
	}
	device := camera.Backend("")
	switch args[0] {
	case "usb-read-test":
		fs := flag.NewFlagSet("usb-read-test", flag.ExitOnError)
		settle := fs.Int("settle", 0, "seconds to wait before opening WinUSB")
		opts := camera.DefaultReadTrialOptions()
		delayMs := fs.Int("delay", int(opts.Delay.Milliseconds()), "milliseconds between reads")
		stageMs := fs.Int("stage-delay", int(opts.StageDelay.Milliseconds()), "milliseconds before header/body setup(1)")
		fs.BoolVar(&opts.PacePreflight, "pace-all", opts.PacePreflight, "also apply delay between initial 4 preflight reads")
		fs.BoolVar(&opts.ExactRead, "exact", opts.ExactRead, "request exact header/body byte lengths instead of max-packet multiples")
		trace := fs.Bool("trace", true, "print per-command USB read trace")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 || *settle < 0 || *delayMs < 0 || *stageMs < 0 {
			os.Exit(2)
		}
		fmt.Println("Read-only USB test. No firmware or RAM writes.")
		for rem := *settle; rem > 0; {
			fmt.Printf("Waiting %ds for USB service channel to settle...\n", rem)
			step := min(10, rem)
			time.Sleep(time.Duration(step) * time.Second)
			rem -= step
		}
		opts.Delay = time.Duration(*delayMs) * time.Millisecond
		opts.StageDelay = time.Duration(*stageMs) * time.Millisecond
		if *trace {
			opts.Log = func(line string) { fmt.Println(" ", line) }
		}
		result, err := device.MeasureReads(opts)
		if result.Target > 0 {
			fmt.Printf("Verified %d/%d reads, %d USB control requests (ep_out=0x%02x ep_in=0x%02x mps=%d).\n",
				result.Completed, result.Target, result.Controls, result.EndpointOut, result.EndpointIn, result.PacketSize)
		}
		if err != nil {
			return err
		}
		fmt.Println("Target reached. This does not establish the write limit.")
	case "ram-status", "ram-activate":
		if len(args) != 1 {
			os.Exit(2)
		}
		if args[0] == "ram-status" {
			return printStatus(device)
		}
		result, err := device.Activate(camera.Progress{}, nil)
		if err != nil {
			return err
		}
		fmt.Println(result.State)
	case "body-status":
		if len(args) != 1 {
			os.Exit(2)
		}
		var pub []byte
		if cfg, cfgErr := os.UserConfigDir(); cfgErr == nil {
			if pkgs, pkgErr := camera.LoadLocalPackages(filepath.Join(cfg, "Prismanta")); pkgErr == nil {
				pub = pkgs.PublicKeyLE
			}
		}
		st, err := device.InspectBody(pub)
		if err != nil {
			return err
		}
		fmt.Printf("kind=%s stock=0x%04x key=%s hook=%s loader=v%d flags=0x%04x calls=%d status=%d\n",
			st.Kind, st.StockVersion, st.KeyState, st.HookState,
			st.LoaderVersion, st.LoaderFlags, st.LoaderCalls, st.LoaderStatus)
	case "stage-key":
		if len(args) != 1 {
			os.Exit(2)
		}
		cfg, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		pkgs, err := camera.LoadLocalPackages(filepath.Join(cfg, "Prismanta"))
		if err != nil {
			return fmt.Errorf("local persistence packages not prepared: %w", err)
		}
		res, err := device.StagePublicKey(pkgs.PublicKeyLE, func(p camera.Progress) {
			fmt.Printf("  staged %d/%d halfwords\n", p.Done, p.Total)
		})
		if err != nil {
			return err
		}
		fmt.Printf("%s: %d/%d verified\n", res.State, res.Progress.Done, res.Progress.Total)
	case "usb-watch", "ram-watch":
		if len(args) > 2 || len(args) == 2 && args[1] != "--once" {
			os.Exit(2)
		}
		var previous camera.ServiceState
		start := time.Now()
		inspected := false
		for {
			state, err := device.DetectService()
			if err != nil {
				state = camera.ServiceState(err.Error())
			}
			if state == camera.Absent {
				inspected = false
			}
			if state != previous {
				fmt.Println(time.Since(start).Round(time.Millisecond), state)
				previous = state
			}
			if args[0] == "ram-watch" && state == camera.WinUSB && !inspected {
				inspected = true
				if err := printStatus(device); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
			}
			if len(args) == 2 {
				return nil
			}
			time.Sleep(500 * time.Millisecond)
		}
	default:
		os.Exit(2)
	}
	return nil
}
func printStatus(device *camera.USB) error {
	result, err := device.Status()
	if err == nil {
		fmt.Printf("%s: %d/%d verified\n", result.State, result.Progress.Done, result.Progress.Total)
	}
	return err
}
