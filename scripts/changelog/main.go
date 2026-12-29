// Command changelog validates bilingual changelogs and fragments, and folds
// pending fragments into a formatted release.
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

type cliOptions struct {
	version string
	release string
	date    string
	dryRun  bool
}

func main() {
	opts, err := parseCLIOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if opts.release != "" {
		if err := runRelease(root, opts); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if err := runChangelog(root, opts.version); err != nil {
		var exitErr *exitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.code)
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func parseCLIOptions(args []string) (cliOptions, error) {
	var opts cliOptions
	nextValue := func(index *int, flag string) (string, error) {
		if *index+1 >= len(args) {
			return "", fmt.Errorf("%s 需要一个值", flag)
		}
		*index = *index + 1
		value := args[*index]
		if value == "" {
			return "", fmt.Errorf("%s 需要一个值", flag)
		}
		return value, nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--version" || arg == "-version":
			value, err := nextValue(&i, "--version")
			if err != nil {
				return opts, err
			}
			opts.version = value
		case strings.HasPrefix(arg, "--version=") || strings.HasPrefix(arg, "-version="):
			opts.version = strings.TrimPrefix(strings.TrimPrefix(arg, "--version="), "-version=")
			if opts.version == "" {
				return opts, errors.New("--version 需要一个版本号")
			}
		case arg == "--release":
			value, err := nextValue(&i, "--release")
			if err != nil {
				return opts, err
			}
			opts.release = value
		case strings.HasPrefix(arg, "--release="):
			opts.release = strings.TrimPrefix(arg, "--release=")
			if opts.release == "" {
				return opts, errors.New("--release 需要一个版本号")
			}
		case arg == "--date":
			value, err := nextValue(&i, "--date")
			if err != nil {
				return opts, err
			}
			opts.date = value
		case strings.HasPrefix(arg, "--date="):
			opts.date = strings.TrimPrefix(arg, "--date=")
			if opts.date == "" {
				return opts, errors.New("--date 需要一个 YYYY-MM-DD 日期")
			}
		case arg == "--dry-run":
			opts.dryRun = true
		default:
			return opts, fmt.Errorf("未知参数: %s", arg)
		}
	}
	if opts.version != "" && opts.release != "" {
		return opts, errors.New("--version 与 --release 不能同时使用")
	}
	if opts.date != "" && opts.release == "" {
		return opts, errors.New("--date 只能与 --release 一起使用")
	}
	if opts.dryRun && opts.release == "" {
		return opts, errors.New("--dry-run 只能与 --release 一起使用")
	}
	return opts, nil
}
