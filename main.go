package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags, command := splitArgs(argv)
	fs := flag.NewFlagSet("batchrun", flag.ContinueOnError)
	fs.SetOutput(stderr)
	concurrency := fs.Int("concurrency", 4, "jobs allowed to run at once")
	timeout := fs.Duration("timeout", 0, "per-job timeout such as 30s (0 disables)")
	failFast := fs.Bool("fail-fast", false, "cancel queued jobs after the first failure")
	asJSON := fs.Bool("json", false, "print the result set as JSON")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: batchrun [flags] jobs.jsonl -- command [args...]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(flags); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	if len(command) == 0 {
		fmt.Fprintln(stderr, "batchrun: no command given after --")
		return 2
	}
	if *concurrency < 1 {
		fmt.Fprintln(stderr, "batchrun: --concurrency must be at least 1")
		return 2
	}
	file, err := os.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, "batchrun:", err)
		return 2
	}
	jobs, err := DecodeJobs(file)
	file.Close()
	if err != nil {
		fmt.Fprintln(stderr, "batchrun:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	started := time.Now()
	results := RunAll(ctx, command, jobs, Options{Concurrency: *concurrency, Timeout: *timeout, FailFast: *failFast})
	failed := report(stdout, results, *asJSON)
	if !*asJSON {
		fmt.Fprintf(stdout, "%d jobs, %d failed, %s wall\n", len(results), failed, time.Since(started).Round(time.Millisecond))
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func report(stdout io.Writer, results []Result, asJSON bool) int {
	failed := 0
	for _, result := range results {
		if result.ExitCode != 0 {
			failed++
		}
	}
	if asJSON {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(results)
		return failed
	}
	for _, result := range results {
		fmt.Fprintf(stdout, "%s\texit=%d\t%dms\n", result.ID, result.ExitCode, result.DurationMS)
	}
	return failed
}

func splitArgs(argv []string) ([]string, []string) {
	for i, arg := range argv {
		if arg == "--" {
			return argv[:i], argv[i+1:]
		}
	}
	return argv, nil
}
