package main

import (
	"strings"
	"testing"
)

func TestDecodeJobsUnknownField(t *testing.T) {
	_, err := DecodeJobs(strings.NewReader("{\"id\":\"a\",\"bogus\":1}\n"))
	if err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Fatalf("expected a line 1 error, got %v", err)
	}
}

func TestDecodeJobsDefaultsID(t *testing.T) {
	jobs, err := DecodeJobs(strings.NewReader("\n{\"args\":[\"x\"]}\n"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(jobs) != 1 || jobs[0].ID != "line-2" {
		t.Fatalf("unexpected jobs: %+v", jobs)
	}
}

func TestDecodeJobsEmptyInput(t *testing.T) {
	jobs, err := DecodeJobs(strings.NewReader(""))
	if err != nil || len(jobs) != 0 {
		t.Fatalf("jobs=%v err=%v", jobs, err)
	}
}
