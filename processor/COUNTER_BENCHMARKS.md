# Checking C, Go, Java and token-free counters

Run these commands in Bash from the repository root on Linux. Use the same
Go toolchain, CPU affinity, corpus and flags for both revisions. The original
comparison used Go 1.27.1 on a Ryzen 9 9950X3D, Linux sources at
`e53642b87a4f4b03a8d7e5f8507fc3cd0c595ea6` and the toolchain's Go sources.
Record local changes to the corpus too. The whole-tree scans use a warm
page cache.

## Check correctness

Set `linux` and `SCC_DIFF_CORPUS` to Linux and Java source trees. Leave `SCC_DIFF_LIMIT` unset
to compare every C, header, Java and Go file against the generic counter. Check
that both modes log nonzero file counts and zero disagreements. The pair
test runs without a corpus and checks all 65,536 byte pairs for each table,
window alignment and short tails.

```bash
set -eo pipefail
linux=/absolute/path/to/linux
export SCC_DIFF_CORPUS=/absolute/path/to/java/sources
export SCC_DIFF_GO_CORPUS="$(go env GOROOT)/src"
unset SCC_DIFF_LIMIT
go version
git -C "$linux" rev-parse HEAD
go test -count=1 ./...
SCC_DIFF_C_CORPUS="$linux" go test -count=1 -v ./processor \
  -run '^Test(PairScanner|Text.*|NoToken.*|(C|Go|Java)CounterAgreesOnTheCorpus(WithComplexityOff)?)$'
```

## Compare two committed revisions

The default baseline predates the pair scanner. Set `base` to a different
commit to check a later change. Use a temporary directory outside the
corpora. Building both revisions in the same directory also avoids changing
source paths between builds.

```bash
base=ffa790fc1e75c3f3a2493c7035b545c458c80861
tmp=$(mktemp -d)
echo "$tmp"
for v in before after; do
  rev=$base
  if [[ $v == after ]]; then rev=HEAD; fi
  git rev-parse "$rev"
  mkdir "$tmp/src"
  git archive "$rev" | tar -x -C "$tmp/src"
  # Give the baseline the same benchmark harness as the new code.
  cp processor/counters_text_bench_test.go "$tmp/src/processor/"
  (cd "$tmp/src"
   go build -buildvcs=false -o "$tmp/$v" .
   go test -buildvcs=false -c -o "$tmp/$v.test" ./processor)
  mv "$tmp/src" "$tmp/$v-src"
done

for tree in "$linux" "$SCC_DIFF_GO_CORPUS" "$SCC_DIFF_CORPUS"; do
  for flag in '' -c; do
    for v in before after; do
      "$tmp/$v" $flag --by-file -f csv "$tree" | LC_ALL=C sort > "$tmp/$v.csv"
    done
    cmp "$tmp/before.csv" "$tmp/after.csv"
  done
done
```

## Measure the counters and CLI separately

The corpus benchmarks time counting files already in memory. Choose an
available logical CPU for `taskset`. Compare the median ns/op and allocations
for each benchmark. The C benchmark samples the first 400 C files under
`drivers/net`.

```bash
for v in before after; do
  SCC_DIFF_C_CORPUS="$linux/drivers/net" taskset -c 3 "$tmp/$v.test" \
    -test.run '^$' -test.bench '^(BenchmarkTextLines|BenchmarkCountStats(C|Go|Java)Corpus(Specialised|NoComplexity|NoComplexitySpecialised))$' \
    -test.benchmem -test.benchtime=500ms -test.count=5 | tee "$tmp/$v.txt"
done
```

The text benchmark covers short lines, CRLF, prose, indentation and long
space runs. To isolate the Java and text changes, set `base=44c00df` above.
The Java benchmark uses up to 400 files (Openfire 4.4.2 in the original run). For a short-line CLI input, copy
a dictionary to a file SCC recognises, for example
`cp /usr/share/dict/words "$tmp/words.txt"` on systems with that dictionary.

For the CLI, use all cores and include startup, traversal, reads and output.
Run 24 pairs in balanced random order after warming each binary twice.
Each line in the log contains the pair number, build, elapsed seconds,
user CPU seconds and system CPU seconds. Compare elapsed time within each
pair. Add user and system time for CPU cost. Repeat with `-c` to exercise
the original single-byte scanner. Avoid other CPU-intensive work during runs.

```bash
for mode in default off; do
  # Choose one workload per run. Keep both builds on the same input.
  args=("$linux")
  # args=(-i java "$SCC_DIFF_CORPUS")
  # args=("$tmp/words.txt")
  # args=(-i txt,rst "$linux/Documentation")
  if [[ $mode == off ]]; then args=(-c "${args[@]}"); fi
  log="$tmp/$mode.tsv"
  : > "$log"
  "$tmp/before" "${args[@]}" > "$tmp/ref"
  "$tmp/after" "${args[@]}" > /dev/null
  "$tmp/after" "${args[@]}" > /dev/null
  "$tmp/before" "${args[@]}" > /dev/null
  pair=0
  while read -r first second; do
    pair=$((pair+1))
    for v in "$first" "$second"; do
      TIMEFORMAT="$pair $v %3R %3U %3S"
      { time "$tmp/$v" "${args[@]}" > "$tmp/out"; } 2>> "$log"
      cmp "$tmp/ref" "$tmp/out"
    done
  done < <(printf 'before after\nafter before\n%.0s' {1..12} | shuf)
  awk '$2=="before" {b[$1]=$3; bc[$1]=$4+$5}
       $2=="after"  {a[$1]=$3; ac[$1]=$4+$5}
       END {for (i in b) {n++; w+=a[i]<b[i]; t+=1-a[i]/b[i]; c+=1-ac[i]/bc[i]}
            printf "%d/%d wins, mean paired savings %.2f%% wall, %.2f%% CPU\n",w,n,100*t/n,100*c/n}' "$log"
done
```
