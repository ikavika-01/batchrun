# batchrun

Runs one command per line of a JSONL file with a fixed number of jobs in flight.

```
batchrun jobs.jsonl --concurrency 4 -- ./job.sh
```
