package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/ZiyuZ/Prismanta/studio/release"
)

type launch struct {
	fresh, reset, sim bool
	dryRun            bool
	page              int
	start             step
	updated           bool
	dll, source       string
	capture, check    bool
}

const help = `Prismanta Studio (MyGo)
  prismanta-studio [--fresh] [--films | --luts | --preferences]
  prismanta-studio --reset

  --fresh           临时使用默认设置，不读写本机配置
                    Use defaults without reading or saving local settings.
  --reset           确认后清空本地配置，返回欢迎页
                    Confirm clearing local settings and return to Welcome.
` + simulatorHelp + `  --welcome         欢迎页 / Welcome
  --install         安装向导 / Installer
  --dry-run         离线体验安装向导，不连接设备 / Offline installer preview
  -V, --version     版本 / Version
  --films           胶片模拟 / Films
  --luts            LUT 库 / LUTs
  --preferences     偏好 / Preferences
  -h, --help        帮助 / Help
`

func parseLaunch(args []string) (launch, string, error) {
	var l launch
	if slices.Contains(args, "-h") || slices.Contains(args, "--help") {
		return l, help, nil
	}
	if slices.Contains(args, "-V") || slices.Contains(args, "--version") {
		return l, "Prismanta Studio " + release.Version + "\n", nil
	}
	if len(args) == 1 && args[0] == "--updated" {
		l.updated = true
		return l, "", nil
	}
	if len(args) == 1 && args[0] == "--reset" {
		l.reset = true
		return l, "", nil
	}
	if slices.Contains(args, "--dry-run") {
		for _, arg := range args {
			if arg != "--dry-run" && arg != "--install" && arg != "--fresh" {
				return l, "", fmt.Errorf("--dry-run cannot be combined with %s", arg)
			}
		}
		return launch{dryRun: true, fresh: true, start: chooseAction}, "", nil
	}
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if developmentBuild && (arg == "--dll" || arg == "--lut" || arg == "--card" || arg == "--check-ui" || arg == "--snap") {
			if l.page != 0 || l.start != desktop {
				return l, "", fmt.Errorf("choose one start page")
			}
			l.sim = true
			if arg == "--check-ui" || arg == "--snap" {
				l.check = true
				l.capture = arg == "--snap"
				continue
			}
			if len(args) == 0 || args[0] == "" {
				return l, "", fmt.Errorf("missing path for %s", arg)
			}
			path, err := filepath.Abs(args[0])
			if err != nil {
				return l, "", err
			}
			args = args[1:]
			if arg == "--dll" {
				l.dll = path
			} else if l.source != "" {
				return l, "", fmt.Errorf("choose one source")
			} else {
				l.source = path
			}
			continue
		}
		if arg == "--fresh" {
			l.fresh = true
			continue
		}
		if l.sim || l.page != 0 || l.start != desktop {
			return l, "", fmt.Errorf("choose only one start page")
		}
		switch arg {
		case "--sim":
			if !developmentBuild {
				return l, "", fmt.Errorf("unknown option %q", arg)
			}
			l.sim = true
			continue
		case "--welcome":
			l.start = welcome
			continue
		case "--install":
			l.start = chooseAction
			continue
		}
		page := slices.Index([]string{"--films", "--luts", "--preferences"}, arg) + 1
		if page == 0 {
			return l, "", fmt.Errorf("unknown option %q", arg)
		}

		l.page = page
	}
	return l, "", nil
}

func (l launch) path() (string, error) {
	if l.fresh {
		return "", nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Prismanta", "studio-go-shelf.json"), nil
}

// GUI builds need the parent console only for command-line output.
var consoleOutput = func(f *os.File) *os.File { return f }
