package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

// maxOutput caps the bytes captured per stream for a single job.
const maxOutput = 1 << 20

// Job is one line of the input file.
type Job struct {
	ID    string            `json:"id"`
	Args  []string          `json:"args,omitempty"`
	Dir   string            `json:"dir,omitempty"`
	Env   map[string]string `json:"env,omitempty"`
	Stdin string            `json:"stdin,omitempty"`
}

// Result is the outcome of a single job.
type Result struct {
	ID         string `json:"id"`
	Index      int    `json:"index"`
	ExitCode   int    `json:"exit_code"`
	DurationMS int64  `json:"duration_ms"`
	Stdout     string `json:"stdout,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Options controls how the pool behaves.
type Options struct {
	Concurrency int
	Timeout     time.Duration
	FailFast    bool
}

func (o Options) sane() Options {
	if o.Concurrency < 1 {
		o.Concurrency = 1
	}
	if o.Timeout < 0 {
		o.Timeout = 0
	}
	return o
}

// DecodeJobs reads JSONL records, skipping blank lines and # comments.
func DecodeJobs(r io.Reader) ([]Job, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	jobs := make([]Job, 0, 16)
	seen := make(map[string]int)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		job := Job{}
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&job); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if job.ID == "" {
			job.ID = fmt.Sprintf("line-%d", line)
		}
		if first, ok := seen[job.ID]; ok {
			return nil, fmt.Errorf("line %d: duplicate id %q (first seen on line %d)", line, job.ID, first)
		}
		seen[job.ID] = line
		jobs = append(jobs, job)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read jobs: %w", err)
	}
	return jobs, nil
}

// RunAll executes command once per job and returns results in input order.
func RunAll(ctx context.Context, command []string, jobs []Job, opts Options) []Result {
	opts = opts.sane()
	results := make([]Result, len(jobs))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sem := make(chan struct{}, opts.Concurrency)
	var wg sync.WaitGroup
	for i, job := range jobs {
		wg.Add(1)
		go func(index int, job Job) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			result := runOne(ctx, command, job, opts.Timeout)
			result.Index = index
			results[index] = result
			if opts.FailFast && result.ExitCode != 0 {
				cancel()
			}
		}(i, job)
	}
	wg.Wait()
	return results
}

func runOne(ctx context.Context, command []string, job Job, timeout time.Duration) Result {
	started := time.Now()
	result := Result{ID: job.ID}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	args := make([]string, 0, len(command)-1+len(job.Args))
	args = append(args, command[1:]...)
	args = append(args, job.Args...)
	cmd := exec.CommandContext(ctx, command[0], args...)
	cmd.Dir = job.Dir
	cmd.Env = append(os.Environ(), envPairs(job.Env)...)
	if job.Stdin != "" {
		cmd.Stdin = strings.NewReader(job.Stdin)
	}
	stdout := &cappedBuffer{max: maxOutput}
	stderr := &cappedBuffer{max: maxOutput}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	result.DurationMS = time.Since(started).Milliseconds()
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = -1
			result.Error = err.Error()
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			result.Error = ctxErr.Error()
		}
	}
	return result
}

func envPairs(env map[string]string) []string {
	if len(env) == 0 {
		return nil
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, key+"="+env[key])
	}
	return pairs
}

// cappedBuffer keeps at most max bytes and silently drops the rest.
type cappedBuffer struct {
	buf bytes.Buffer
	max int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	room := c.max - c.buf.Len()
	if room > 0 {
		if len(p) < room {
			room = len(p)
		}
		c.buf.Write(p[:room])
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string { return c.buf.String() }
