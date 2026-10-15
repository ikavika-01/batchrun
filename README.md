# batchrun

Runs one command per line of a JSONL file with a fixed number of jobs in flight. Results come back in input order, so the output diffs cleanly between runs.

```
go install github.com/ikavika-01/batchrun@latest
```

## Quick start

`jobs.jsonl`:

```json
{"id":"hook-lint","args":["lint"],"env":{"HOOK":"pre-commit"}}
{"id":"hook-test","args":["test"],"dir":"services/api"}
```

Run it:

```
batchrun jobs.jsonl --concurrency 4 -- ./scripts/run-hook.sh
```

Output:

```
hook-lint	exit=0	212ms
hook-test	exit=0	1841ms
2 jobs, 0 failed, 2.1s wall
```

## Job fields

| field | type | notes |
| --- | --- | --- |
| id | string | defaults to `line-N`; duplicates are rejected |
| args | []string | appended after the command given on the CLI |
| dir | string | working directory for that job |
| env | object | merged into the inherited environment |
| stdin | string | fed to the process as standard input |

Blank lines and lines starting with `#` are skipped. Output is capped at 1 MiB per stream per job.

## Flags

| flag | default | meaning |
| --- | --- | --- |
| --concurrency | 4 | jobs allowed to run at once |
| --timeout | 0 | per-job limit like `30s`; 0 means none |
| --fail-fast | false | cancel queued work after the first failure |
| --json | false | emit the result set as JSON |

Exit codes: 0 all jobs passed, 1 at least one job failed, 2 usage or input error.

## How it works

The file is decoded up front, then a worker pool sized by `--concurrency` pulls jobs from a shared queue. Each job gets its own context, so `--timeout` and Ctrl-C both kill the child process group cleanly. Results are written back by index, not by completion order.

## Development

```
go vet ./...
go test ./...
```

Tests drive the test binary through a helper process, so real exit codes and environment handling are exercised.

## Limits

- stdout and stderr are buffered in memory, capped at 1 MiB each
- no retries; wrap the command if you need them
- the whole file is read before the first job starts
