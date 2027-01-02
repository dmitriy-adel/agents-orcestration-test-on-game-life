package main

import (
	"fmt"
	"os"
	"strings"
)

type cliOptions struct {
	checkPath string
	outPath   string
}

// parseCLI accepts only `--check <scenario> --out <result>` (also `--flag=value`
// form) and returns an error for anything else.
func parseCLI(args []string) (cliOptions, error) {
	var opts cliOptions
	seenCheck, seenOut := false, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--check":
			if seenCheck || i+1 >= len(args) {
				return opts, fmt.Errorf("usage: life-go.exe --check <scenario.json> --out <result.json>")
			}
			i++
			opts.checkPath = args[i]
			seenCheck = true
		case strings.HasPrefix(arg, "--check="):
			if seenCheck {
				return opts, fmt.Errorf("usage: life-go.exe --check <scenario.json> --out <result.json>")
			}
			opts.checkPath = strings.TrimPrefix(arg, "--check=")
			seenCheck = true
		case arg == "--out":
			if seenOut || i+1 >= len(args) {
				return opts, fmt.Errorf("usage: life-go.exe --check <scenario.json> --out <result.json>")
			}
			i++
			opts.outPath = args[i]
			seenOut = true
		case strings.HasPrefix(arg, "--out="):
			if seenOut {
				return opts, fmt.Errorf("usage: life-go.exe --check <scenario.json> --out <result.json>")
			}
			opts.outPath = strings.TrimPrefix(arg, "--out=")
			seenOut = true
		default:
			return opts, fmt.Errorf("unknown argument: %s", arg)
		}
	}
	if !seenCheck || !seenOut || opts.checkPath == "" || opts.outPath == "" {
		return opts, fmt.Errorf("usage: life-go.exe --check <scenario.json> --out <result.json>")
	}
	return opts, nil
}

func run(args []string) int {
	if len(args) == 0 {
		return runGUI()
	}
	opts, err := parseCLI(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := RunCheckFiles(opts.checkPath, opts.outPath); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:]))
}
