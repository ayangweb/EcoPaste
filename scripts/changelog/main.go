// Command changelog validates structural parity between the English and Chinese changelogs.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type exitError struct {
	code int
}

func (e *exitError) Error() string {
	return fmt.Sprintf("exit status %d", e.code)
}

func main() {
	version, err := parseVersionFlag(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if err := runChangelog(root, version); err != nil {
		var exitErr *exitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.code)
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func parseVersionFlag(args []string) (string, error) {
	var version string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--version" || arg == "-version":
			if i+1 >= len(args) {
				return "", errors.New("--version 需要一个版本号")
			}
			i++
			version = args[i]
		case strings.HasPrefix(arg, "--version="):
			version = strings.TrimPrefix(arg, "--version=")
		case strings.HasPrefix(arg, "-version="):
			version = strings.TrimPrefix(arg, "-version=")
		default:
			return "", fmt.Errorf("未知参数: %s", arg)
		}
		if version == "" {
			return "", errors.New("--version 需要一个版本号")
		}
	}
	return version, nil
}
