# Worker contention checks

Specialised counters use their own tables. Only the fallback needs the
shared language feature lookup in CountStats. Each producer remembers the
languages it loaded for this walk. Readers only collect requested timings
and stop incrementing the shared file count once a worker claims the GC
threshold.

A single CLI directory walk assumes a stable tree where each path is
enumerated once. Multiple roots, explicit files, symlink following and
other callers retain the visited set. Content deduplication with `-d`
still applies in both paths.

## Check correctness

Run from the repository root with Bash. The CLI test checks single,
repeated, overlapping and explicit inputs plus identical content. The
batch fuzzer exercises the guarded queue. The counter fuzzers compare
specialised and generic results.

```bash
set -eo pipefail
go test -count=1 -run '^(TestDirectoryPathDeduplication|TestIncludeSymlinks|TestFileGCCount)$' .
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./processor
for target in FuzzFileJobBatches FuzzSpecialisedCounter FuzzSpecialisedCounterNoComplexity; do
  go test ./processor -run '^$' -fuzz "^$target$" -fuzztime=60s -parallel=5 -timeout=4m
done
```

With `--include-symlinks`, the baseline can report either the link or the
target when both are in the tree. Check that the target is counted exactly
once and compare counts after resolving aliases.

## Reproduce the measurements

Use the build loop in [Compare two committed revisions](COUNTER_BENCHMARKS.md#compare-two-committed-revisions)
with `base=8f23f6d5bcd81deda5d84f2c4c14cbaa6c8631e1` and copy
`processor/worker_bench_test.go` into each build in place of the text
benchmark. Use the same shell and a fresh temporary directory.

```bash
for v in before after after before; do
  "$tmp/$v.test" -test.run '^$' -test.bench '^BenchmarkConcurrentSmallCounter$' \
    -test.cpu 1,32 -test.benchmem -test.benchtime=300ms -test.count=2 >> "$tmp/$v.micro"
done
```

On Linux with Go 1.27.1 and a Ryzen 9 9950X3D, median ns/op across four
samples for the single Java line fell from 150 to 54 with 32 logical CPUs
and from 246 to 220 with one. For 32 lines the medians were 203 to 99
and 1324 to 1320 respectively. This isolates counting in memory.

Use the [paired CLI procedure](COUNTER_BENCHMARKS.md#measure-the-counters-and-cli-separately)
with two warmups per binary, balanced shuffled order, warm caches and
identical stdout. Compare sorted per-file CSV separately. For Java use
`args=(-i java "$java"/java*)` with the directory containing the projects.
The mixed and Java collections were local. Linux used revision
`e53642b87a4f4b03a8d7e5f8507fc3cd0c595ea6`.

| CLI workload | Pairs | Median ms before | Median ms after | Mean paired time saved (95% interval) |
| --- | ---: | ---: | ---: | ---: |
| Mixed, 30,443 files | 36 | 39.72 | 37.64 | 4.97% (3.09 to 6.77) |
| Linux, 85,900 files | 32 | 165.09 | 159.21 | 3.74% (2.74 to 4.73) |
| Java, 210 projects | 32 | 259.50 | 255.29 | 1.17% (0.17 to 2.10) |
| Mixed `-c` | 28 | 37.05 | 34.61 | 6.94% (5.10 to 8.94) |
| Linux `-c` | 24 | 149.05 | 143.04 | 3.49% (2.37 to 4.67) |
| WordPress | 40 | 27.16 | 26.68 | 1.51% (−2.63 to 5.69) |
| SCC processor directory | 64 | 6.34 | 6.28 | 0.41% (−3.28 to 3.93) |

Compute 100 × (1 − after / before) for each elapsed time pair and average
those percentages. Resample the pairs with replacement 10,000 times and
take the 2.5th and 97.5th percentiles of the means. Both WordPress and the
small directory had intervals spanning zero.
