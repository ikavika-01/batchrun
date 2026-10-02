package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("BATCHRUN_HELPER") == "1" {
		if raw := os.Getenv("BATCHRUN_HELPER_SLEEP"); raw != "" {
			if d, err := time.ParseDuration(raw); err == nil {
				time.Sleep(d)
			}
		}
		fmt.Print(os.Getenv("BATCHRUN_HELPER_STDOUT"))
		fmt.Fprint(os.Stderr, os.Getenv("BATCHRUN_HELPER_STDERR"))
		code := 0
		if raw := os.Getenv("BATCHRUN_HELPER_EXIT"); raw != "" {
			code, _ = strconv.Atoi(raw)
		}
		os.Exit(code)
	}
	os.Exit(m.Run())
}

func helperJob(id string, extra map[string]string) Job {
	env := map[string]string{"BATCHRUN_HELPER": "1"}
	for key, value := range extra {
		env[key] = value
	}
	return Job{ID: id, Env: env}
}

func TestDecodeJobsSkipsCommentsAndBlanks(t *testing.T) {
	input := "# first batch\n\n{\"id\":\"a\"}\n{\"id\":\"b\",\"args\":[\"x\"]}\n"
	jobs, err := DecodeJobs(strings.NewReader(input))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(jobs) != 2 || jobs[0].ID != "a" || jobs[1].Args[0] != "x" {
		t.Fatalf("unexpected jobs: %+v", jobs)
	}
}

func TestDecodeJobsReportsLineNumber(t *testing.T) {
	_, err := DecodeJobs(strings.NewReader("{\"id\":\"a\"}\nnot json\n"))
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("expected line 2 error, got %v", err)
	}
}

func TestDecodeJobsRejectsDuplicateIDs(t *testing.T) {
	_, err := DecodeJobs(strings.NewReader("{\"id\":\"a\"}\n{\"id\":\"a\"}\n"))
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestRunAllKeepsInputOrder(t *testing.T) {
	jobs := []Job{
		helperJob("slow", map[string]string{"BATCHRUN_HELPER_SLEEP": "40ms"}),
		helperJob("fast", nil),
		helperJob("mid", map[string]string{"BATCHRUN_HELPER_SLEEP": "10ms"}),
	}
	results := RunAll(context.Background(), []string{os.Args[0]}, jobs, Options{Concurrency: 3})
	if len(results) != 3 {
		t.Fatalf("got %d results", len(results))
	}
	for i, want := range []string{"slow", "fast", "mid"} {
		if results[i].ID != want || results[i].Index != i {
			t.Fatalf("result %d = %+v", i, results[i])
		}
		if results[i].ExitCode != 0 {
			t.Fatalf("result %d failed: %+v", i, results[i])
		}
	}
}

func TestRunAllCapturesStreams(t *testing.T) {
	job := helperJob("noisy", map[string]string{
		"BATCHRUN_HELPER_STDOUT": "hello",
		"BATCHRUN_HELPER_STDERR": "careful",
	})
	results := RunAll(context.Background(), []string{os.Args[0]}, []Job{job}, Options{Concurrency: 1})
	if results[0].Stdout != "hello" || results[0].Stderr != "careful" {
		t.Fatalf("streams not captured: %+v", results[0])
	}
}

func TestRunAllFailFastCancelsQueue(t *testing.T) {
	jobs := []Job{
		helperJob("first", map[string]string{"BATCHRUN_HELPER_EXIT": "3"}),
		helperJob("second", map[string]string{"BATCHRUN_HELPER_EXIT": "3"}),
		helperJob("third", map[string]string{"BATCHRUN_HELPER_EXIT": "3"}),
	}
	results := RunAll(context.Background(), []string{os.Args[0]}, jobs, Options{Concurrency: 1, FailFast: true})
	cancelled := 0
	for _, result := range results {
		if result.ExitCode == 0 {
			t.Fatalf("expected every job to fail: %+v", result)
		}
		if strings.Contains(result.Error, "context canceled") {
			cancelled++
		}
	}
	if cancelled == 0 {
		t.Fatalf("expected queued jobs to be cancelled: %+v", results)
	}
}
