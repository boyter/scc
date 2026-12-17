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
for those tests. Both fuzz targets also run every prefix of examples that
cross from code into a string and back. This puts EOF on either side of
escapes, closing quotes, CRLF and a NUL. Run the seeds alone with
`go test -count=1 ./processor -run '^FuzzSpecialisedCounter'`.

```bash
set -eo pipefail
go version
go test -count=1 ./...
GORACE=atexit_sleep_ms=0 go test -race -count=1 ./...
go vet ./processor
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

The default baseline includes the pair scanners and the PHP shortcut.
It isolates the changes to dispatch and string handling across languages.
Use `ffa790fc1e75c3f3a2493c7035b545c458c80861` for the original comparison
or `5f71d11` to include the remaining scanners, lazy initialization and
PHP string handling. Use a temporary directory outside the corpora. Building both
revisions in the same directory also avoids changing source paths between
builds.

```bash
base=8d50ef3f312766fb0b1808778218ff53d48c2418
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

For a shorter survey of all 16 scanners, alternate builds and collect
four measurements per counter. Compare the median ns/op in each log.
A positive saving is 100 × (1 − after / before).

```bash
for v in before after; do : > "$tmp/$v.micro"; done
for v in before after after before before after after before; do
  SCC_DIFF_C_CORPUS="$linux/drivers/net" taskset -c 3 "$tmp/$v.test" \
    -test.run '^$' -test.bench '^BenchmarkCountStats.*CorpusSpecialised$' \
    -test.benchmem -test.benchtime=250ms -test.count=1 >> "$tmp/$v.micro"
done
```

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
the original single-byte scanner. For 32 or 40 pairs change `{1..12}` to
`{1..16}` or `{1..20}` respectively. Avoid other CPU-intensive work during runs.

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

## Line starts and direct scanner calls

The first nonblank byte can enter the code state directly when the stop
table rules out all special handling. Python also checks `r` and `f` for
string prefixes. TypeScript still consumes equality operators starting
with `!` or `=` when complexity is disabled. Keep these cases in mind when
adding a new line-start token.

Each counter branches on the pair table pointer. The choice stays constant
throughout a file. Keeping the branch at the call site lets Go call both
scanners directly. Each pair lookup contributes a single bit, so adding the
shifted results cannot carry. On Go 1.27.1 linux/amd64, the compiler used
three scaled LEAQ instructions for the first three shifted additions.

Use the [two-revision build loop](#compare-two-committed-revisions) with
`base=b6b843b31e1a9bafb541404bb4bbba14be5e69cc`. The same corpus benchmarks
exist on both revisions. Check the line-start results against the generic
loop, the table entries and the concurrent first use of a scanner.

```bash
go test ./processor -count=1 -run '^(TestCounterLineStarts|TestPairScanner|TestCounterScannerFirstUse)$'
for target in FuzzSpecialisedCounter FuzzSpecialisedCounterNoComplexity; do
  go test ./processor -run '^$' -fuzz "^$target$" -parallel=6 -fuzztime=60s
done
go tool objdump -s 'processor.cCodeState$' "$tmp/after" | grep CALL
go tool objdump -s 'processor.\(\*pairTable\).scan$' "$tmp/after" | grep LEAQ
```

Use the [counter and CLI procedures](#measure-the-counters-and-cli-separately).
For the in-memory comparison, use `-test.cpu 1 -test.benchtime=150ms` and
four samples per build, alternating in the order shown there. The CLI
comparison used 48 pairs each for Linux and mixed sources, 40 for Go
sources, and 40 and 36 respectively for Linux and mixed sources with `-c`.
Check sorted per-file output separately in both modes.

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

## Duplicate detection

With `-d` the generic counter can skip ordinary code bytes. Only byte
classification needs to label each byte. The file digest is computed in
`processFile` after counting. The fuzzers compare both scans with duplicate
detection enabled, checking line counts, complexity and the binary flag.
The CLI and MCP tests exercise hashing and repeated runs.

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./processor
for target in FuzzDuplicateCounts FuzzDuplicateCountsNoComplexity; do
  go test ./processor -run '^$' -fuzz "^$target$" -fuzztime=60s -parallel=6
done
```

Use the build loop in [Compare two committed revisions](#compare-two-committed-revisions)
with `base=8f23f6d5bcd81deda5d84f2c4c14cbaa6c8631e1` and copy
`processor/duplicates_scan_test.go` into each build in place of the text
benchmark. Measure counting in memory on up to 400 C files, excluding
the unchanged file digest.

```bash
for v in before after after before; do
  SCC_DIFF_C_CORPUS="$linux/drivers/net" "$tmp/$v.test" -test.run '^$' \
    -test.bench '^BenchmarkDuplicateCounts$' -test.cpu 1 \
    -test.count 2 -test.benchtime 300ms >> "$tmp/$v.dup"
done
```

Repeat the [paired CLI runs](#measure-the-counters-and-cli-separately)
with `args=("$linux")` and then `args=(-d "$linux")`. Each loop measures
both complexity settings. Keep the default runs as controls. Compare
summary output on every run. For per-file comparisons under `-d`, compare
the multiset of language, file content digest and all numeric CSV fields.
The first worker to finish can retain a different path for identical files.

## Consecutive C and C Header lines

When a line ends in code, the C scanner can count that line and start
scanning the next one at its first nonblank byte. The preceding whitespace
or newline gives the complexity matcher a word boundary. Blank lines,
structural bytes and the file tail still go through the shared loop.

`TestConsecutiveCodeLines` compares the specialised and generic counters
for every possible pair of bytes after indentation and for truncated lines.
It covers all registered counters with complexity on and off. Like the
fuzz targets, it disables the intentional regex and character literal
differences from the generic counter.

```bash
go test ./processor -count=1 -run '^TestConsecutiveCodeLines$'
for target in FuzzSpecialisedCounter FuzzSpecialisedCounterNoComplexity; do
  go test ./processor -run '^$' -fuzz "^$target$" -parallel=6 -fuzztime=60s
done
```

Use the [two-revision build loop](#compare-two-committed-revisions) with
`base=585b3a91bd07025c399ed1820ae02a8949ed291d`. Set `linux` to a Linux
source tree (measured at `e53642b87a4f4b03a8d7e5f8507fc3cd0c595ea6`).
Compare median ns/op across eight samples per build for each benchmark.

```bash
for v in before after; do : > "$tmp/$v.cbench"; done
for v in before after after before after before before after; do
  SCC_DIFF_C_CORPUS="$linux/drivers/net" "$tmp/$v.test" -test.run '^$' \
    -test.bench '^BenchmarkCountStatsCCorpus(Specialised|NoComplexity)$' \
    -test.cpu 1 -test.benchtime 250ms -test.count 2 >> "$tmp/$v.cbench"
done
```

Repeat the [paired CLI runs](#measure-the-counters-and-cli-separately)
on the full Linux tree in each mode. Change `{1..12}` to `{1..24}` for
48 pairs. Check sorted per-file CSV in both modes. For each pair calculate
100 × (1 − after / before) separately for wall time and total CPU time.
Average these savings across pairs. For a 95% interval, resample 48 pairs
with replacement 10,000 times and take the 2.5th and 97.5th percentiles
of the resulting means.

## Consecutive lines across the other 15 counters

Use the [build loop](#compare-two-committed-revisions) with
`base=328d83d7d70b5a562a427084496872605ae29230`. C and C Header already
stay in code across ordinary lines in this revision. Use C as a control.
Python still sends initial `r` and `f` to its blank handler for string
prefixes. TypeScript does the same for `!` and `=` for equality operators.
The other counters resume at the first nonblank byte unless it can change
state or is too close to the end of the file.

Run `go test ./processor -run '^TestConsecutiveLineTokens$'` to compare
indented and unindented complexity tokens with the generic loop. Run both
fuzz targets from [Check correctness](#check-correctness). With the corpus
variables set, compare median ns/op per benchmark across four samples per
binary. Confirm each language has results for both complexity settings.

```bash
for v in before after; do : > "$tmp/$v.lines"; done
for v in before after after before after before before after; do
  "$tmp/$v.test" -test.run '^$' -test.cpu 1 -test.benchtime 120ms \
    -test.bench '^BenchmarkCountStats.*Corpus(Specialised|NoComplexity|NoComplexitySpecialised)$' \
    >> "$tmp/$v.lines"
done
```

Repeat the [paired CLI runs](#measure-the-counters-and-cli-separately)
with 48 pairs per mode on mixed sources and 24 pairs on Linux. Check
sorted per-file CSV separately. Measure full trees as well as in-memory
counters because startup and traversal can dominate small projects.
