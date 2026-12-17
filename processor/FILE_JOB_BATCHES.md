# Why the reader queue carries up to 16 jobs

Every accepted file used to require a send and a receive on one shared
channel between the workers that stat files and the workers that read them.
For many small files the workers spend appreciable time competing for that
channel. A synthetic queue benchmark with 32 senders and 32 readers took
101 ns per job with individual sends and 9.3 ns with batches of 16. Those
are throughput figures for the handoff alone. The choice of 16 came from
timing the whole CLI.

Each producer sends its first job immediately so readers can start on short
walks. Its target doubles after each send up to 16. It also sends when the
sum of file sizes reaches 128 KiB, so one reader is less likely to get
several large files while others are idle. The file that crosses the
threshold goes in that batch. The producer sends any remainder before
exiting. Explicit file arguments still go through individually.

A channel send copies the array of pointers. A reader can keep working
while the producer clears and reuses its local array. The first nil marks
the end of a partial batch. The reader queue holds up to
`16 × --file-list-queue-size` pending jobs, excluding work held by workers.
With the default of 32 slots on the test machine, that is up to 512 jobs
and 4 KiB of pointer storage in the channel. File contents are read later.

## Choosing the cap

The table shows median elapsed milliseconds on Linux with Go 1.27.1 and a
Ryzen 9 9950X3D using all 32 logical CPUs. The baseline was `b53c7d3`.
Only the maximum array length varied among the batched builds. Each round
ran all builds in shuffled order on a warm page cache and checked stdout
against the baseline. The mixed tree contained 30,443 files in 12 languages.
The Java run counted 183,162 files across 210 project directories. Both
collections were local. The Linux tree was at
`e53642b87a4f4b03a8d7e5f8507fc3cd0c595ea6`.

| Maximum jobs | Mixed, 24 rounds | Linux, 14 rounds | Java, 14 rounds |
|---:|---:|---:|---:|
| Individual sends | 44.25 | 173.98 | 287.73 |
| 4 | 39.32 | 162.09 | 261.90 |
| 8 | 39.88 | 162.28 | 257.12 |
| 12 | 39.19 | 163.05 | 263.44 |
| **16** | **38.74** | **161.23** | **259.21** |
| 24 | 40.03 | 160.33 | 258.28 |
| 32 | 38.62 | 159.50 | 258.79 |
| 64 | 39.61 | 158.56 | 257.54 |
| 128 | 38.93 | 161.85 | 257.57 |

Sixteen was the smallest cap within 2% of the fastest median on all three
trees. Smaller caps cost more sends. On the mixed tree, raising the cap
from 8 to 16 reduced sends from 4,080 to 2,390 in a separate instrumented
run. No larger cap consistently beat 16. Even on Linux, where 64 had the
lowest median, the mean paired saving over 16 was 1.1% with a 95%
bootstrap interval from −0.4% to +2.5%. A separate run counting occupied
slots at each send showed why larger arrays bought little.
At 16 the average batches held 12.7, 10.8 and 14.9 jobs respectively.
At 64 they held 17.6, 13.1 and 25.0. Only 0.7% of Linux batches filled
all 64 slots. Each send would still copy 512 bytes on a 64-bit machine,
four times the size of the 16-pointer array.

Small projects can pay a little extra latency. With 120 to 360 paired
runs per input, median paired changes for 14 to 30 files ranged from
+0.03 to +0.09 ms. The 19-file case was about 0.08 ms slower. Delaying
batching for the first 16 files per producer gave no consistent improvement.
On four logical CPUs the mixed tree took 126.61 ms with individual sends
and 123.04 ms with a cap of 16. Recheck on representative hardware and
trees before changing the cap.

## Repeating the checks

Run from the repository root at the batching revision with Bash and GNU
tools. The tests exercise empty input, the initial ramp, the byte threshold,
oversized files, the final partial batch and real files shared between a
walk and an explicit argument. The batch fuzzer varies queue capacity,
reader and producer counts, repeated paths and file sizes around the
threshold. It checks that every requested path reaches the output exactly
once. The two counter fuzzers separately compare counts with complexity
enabled and disabled.

```bash
set -eo pipefail
go test ./processor -run '^TestFile(JobBatches|ProcessorWorker)$' -count=5
go test -count=1 ./...
GORACE=atexit_sleep_ms=0 go test -race -count=1 ./...
go vet ./processor
go test ./processor -run '^$' -fuzz '^FuzzFileJobBatches$' -fuzztime=2m -parallel=4
for target in FuzzSpecialisedCounter FuzzSpecialisedCounterNoComplexity; do
  go test ./processor -run '^$' -fuzz "^$target$" -fuzztime=3m -parallel=10
done

tmp=$(mktemp -d)
echo "$tmp"
mkdir "$tmp/src"
git archive b53c7d38e9631e4c1a64be615d896313f98c112d | tar -x -C "$tmp/src"
(cd "$tmp/src" && go build -buildvcs=false -o "$tmp/individual" .)
mv "$tmp/src" "$tmp/base"
mkdir "$tmp/src"
git archive HEAD | tar -x -C "$tmp/src"
caps=(4 8 12 16 24 32 64 128)
for n in "${caps[@]}"; do
  sed "s/type fileJobBatch \\[16\\]/type fileJobBatch [$n]/" processor/workers.go > "$tmp/src/processor/workers.go"
  (cd "$tmp/src" && go build -buildvcs=false -o "$tmp/$n" .)
done
```

Choose one workload per run. Keep the binaries and logs outside the input
tree. The loop below records elapsed seconds using Bash's timer. Compare
the medians by build and compare timings within each round to see how
much they vary. Repeat with `-c` and with a small project.

```bash
args=(/absolute/path/to/linux)
rounds=14
# args=(/absolute/path/to/mixed); rounds=24
# args=(-i java /absolute/path/to/java-projects/java*)
# args=("$PWD/processor"); rounds=120
builds=(individual "${caps[@]}")
"$tmp/individual" "${args[@]}" > "$tmp/ref"
for v in "${caps[@]}"; do
  "$tmp/$v" "${args[@]}" > "$tmp/out"
  cmp "$tmp/ref" "$tmp/out"
done
log=$(mktemp "$tmp/times.XXXXXX")
for ((round=1; round<=rounds; round++)); do
  while read -r v; do
    TIMEFORMAT="$round $v %3R"
    { time "$tmp/$v" "${args[@]}" > "$tmp/out"; } 2>> "$log"
    cmp "$tmp/ref" "$tmp/out"
  done < <(printf '%s\n' "${builds[@]}" | shuf)
done
for v in "${builds[@]}"; do
  awk -v v="$v" '$2==v {print $3}' "$log" | sort -n |
    awk -v v="$v" '{a[NR]=$1} END {print v, 500*(a[int((NR+1)/2)]+a[int((NR+2)/2)]), "ms"}'
done

for flag in '' -c; do
  for v in individual 16; do
    "$tmp/$v" $flag --by-file -f csv "${args[@]}" | LC_ALL=C sort > "$tmp/$v.csv"
  done
  cmp "$tmp/individual.csv" "$tmp/16.csv"
done
```

For sub-millisecond differences on small projects, use a high-resolution
monotonic timer around each CLI invocation. The original sweep used
sub-millisecond timing. Bash rounds each elapsed time to a millisecond.
