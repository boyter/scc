# Checking the language and token-free counters

Run these commands in Bash from the repository root on Linux. Use the same
Go toolchain, CPU affinity, corpus and flags for both revisions. The original
comparison used Go 1.27.1 on a Ryzen 9 9950X3D, Linux sources at
`e53642b87a4f4b03a8d7e5f8507fc3cd0c595ea6` and the toolchain's Go sources.
Record local changes to the corpus too. The whole-tree scans use a warm
page cache.

## Check correctness

Start with the suite, then check concurrent first use and fuzz both modes.
The pair test covers all 65,536 byte pairs per registered language, every
window offset and the short tail. No external source trees are required
for those tests.

```bash
set -eo pipefail
go version
go test -count=1 ./...
go test -race -count=1 ./processor -run '^Test(CounterScannerFirstUse|PairScanner|PhpCounterAgreesOnHandWrittenFiles)$'
for target in FuzzSpecialisedCounter FuzzSpecialisedCounterNoComplexity; do
  go test ./processor -run '^$' -fuzz "^$target$" -fuzztime=12s -parallel=4
done
```

## Compare real files with the generic counter

Use absolute paths. Each variable can point at a separate tree, or several
can point at one mixed tree. The example uses WordPress at
`118f68d8bad73ffbbe91692cb0663ad3917780c7` for PHP. Set the other paths
to local checkouts. The same exports select the corpus benchmarks below.

```bash
linux=/absolute/path/to/linux
mixed=/absolute/path/to/mixed/sources
export SCC_DIFF_CORPUS=/absolute/path/to/java/sources
export SCC_DIFF_PHP_CORPUS=/absolute/path/to/wordpress
export SCC_DIFF_GO_CORPUS="$(go env GOROOT)/src"
export SCC_DIFF_C_CORPUS="$linux"
for lang in ASSEMBLY CPP CSHARP JS KOTLIN LLVMIR PYTHON RUBY RUST SCALA SWIFT TS; do
  export "SCC_DIFF_${lang}_CORPUS=$mixed"
done
unset SCC_DIFF_LIMIT
git -C "$linux" rev-parse HEAD
git -C "$SCC_DIFF_PHP_CORPUS" rev-parse HEAD
go test -count=1 -v ./processor -run 'CounterAgreesOnThe(CapitalS)?Corpus'
```

Check the logged file counts. Missing extensions cause skips, including
`.cc`, `.cpp` and `.hpp` for C++ and `.s` and `.S` for Assembly. Case matters.
The JavaScript, TypeScript and Rust tests also log known differences with
regex or character literal handling enabled. The comparisons with those
features disabled should have zero disagreements. Compare sorted CLI rows
to the previous version in both modes to catch any change to those features.

## Compare two committed revisions

The default baseline predates the pair scanner. Set `base` to a different
commit to check a later change. Use `5f71d11` to isolate the addition of
the remaining scanners, lazy initialization and PHP string handling. Use a temporary directory outside the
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

for tree in "$linux" "$SCC_DIFF_GO_CORPUS" "$SCC_DIFF_CORPUS" "$mixed" "$SCC_DIFF_PHP_CORPUS"; do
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
    -test.run '^$' -test.bench '^(BenchmarkTextLines|BenchmarkCountStats.*Corpus(Specialised|NoComplexity|NoComplexitySpecialised))$' \
    -test.benchmem -test.benchtime=500ms -test.count=5 | tee "$tmp/$v.txt"
done
```

For the shorter survey of all 16 scanners, use
`-test.bench '^BenchmarkCountStats.*CorpusSpecialised$' -test.benchtime=250ms -test.count=3`.
Benchmark Java on a project such as Openfire 4.4.2, and use `.cc` and `.s`
files for the C++ and Assembly benchmarks. Samples include up to 400 files
per language. Record the source revisions and keep the same files for both
binaries. The mixed sample used in the PR is a local collection, so timings
on another collection will vary.

The text benchmark covers short lines, CRLF, prose, indentation and long
space runs. To isolate the Java and text changes, set `base=44c00df` above.
For a short-line CLI input, copy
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
  # args=("$mixed")
  # args=("$SCC_DIFF_PHP_CORPUS")
  # args=(-i php "$SCC_DIFF_PHP_CORPUS")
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

## Inspect scanner initialization

Each scanner builds its 16 KiB table once, when first used with complexity.
C and C++ share their scanners with the corresponding header languages.
A run with `-c` allocates no pair tables. Check the static data sizes and
package initialization separately from the first scan.

```bash
size "$tmp/before" "$tmp/after"
for v in before after; do
  GODEBUG=inittrace=1 "$tmp/$v" --version 2>&1 | grep '/processor '
done
```
