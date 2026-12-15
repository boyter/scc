#!/bin/bash

# make sure this script can be executed from any dir
cd $(dirname $0)

GREEN='\033[1;32m'
RED='\033[0;31m'
NC='\033[0m'

echo "Running go generate..."
go generate

echo "Running go fmt..."
go fmt ./...

echo "Running unit tests..."
go test ./... || exit

# Race Detection
echo "Running race detection..."
if  go run --race . 2>&1 >/dev/null | grep -q "Found" ; then
    echo -e "${RED}======================================================="
    echo -e "FAILED race detection run 'go run --race .' to identify"
    echo -e "=======================================================${NC}"
    exit
else
    echo -e "${GREEN}PASSED race detection${NC}"
fi

echo "Building application..."
go build -ldflags="-s -w" || exit


echo "Building HTML report..."

./scc --format html -a --by-file -i go -o SCC-OUTPUT-REPORT.html

echo "Running integration tests..."

## NB you need to have pyyaml installed via pip install pyyaml for this to work
#if ./scc "examples/language/" --format cloc-yaml -o .tmp_scc_yaml >/dev/null && python <<EOS
#import yaml,sys
#try:
#    with open('.tmp_scc_yaml','r') as f:
#        data = yaml.load(f.read())
#        if type(data) is dict and data.keys():
#            sys.exit(0)
#        else:
#            print('data was {}'.format(type(data)))
#except Exception as e:
#    pass
#sys.exit(1)
#EOS
#
#then
#	echo -e "${GREEN}PASSED cloc-yaml format test"
#else
#    echo -e "${RED}======================================================="
#    echo -e "${RED}FAILED Should accept --format cloc-yaml and should generate valid output"
#    echo -e "=======================================================${NC}"
#    rm -f .tmp_scc_yaml
#    exit
#fi
#
#if ./scc "examples/language/" --format cloc-yml -o .tmp_scc_yaml >/dev/null && python <<EOS
#import yaml,sys
#try:
#    with open('.tmp_scc_yaml','r') as f:
#        data = yaml.load(f.read())
#        if type(data) is dict and data.keys():
#            sys.exit(0)
#        else:
#            print('data was {}'.format(type(data)))
#except Exception as e:
#    pass
#sys.exit(1)
#EOS
#
#then
#	echo -e "${GREEN}PASSED cloc-yml format test"
#else
#    echo -e "${RED}======================================================="
#    echo -e "${RED}FAILED Should accept --format cloc-yml and should generate valid output"
#    echo -e "=======================================================${NC}"
#    rm -f .tmp_scc_yaml
#    exit
#fi

if ./scc NOTAREALDIRECTORYORFILE > /dev/null ; then
    echo -e "${RED}================================================="
    echo -e "FAILED Invalid file/directory should produce error code "
    echo -e "=======================================================${NC}"
    exit
else
    echo -e "${GREEN}PASSED invalid file/directory test"
fi

if ./scc > /dev/null ; then
    echo -e "${GREEN}PASSED no directory specified test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should run correctly with no directory specified"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc processor > /dev/null ; then
    echo -e "${GREEN}PASSED directory specified test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should run correctly with directory specified"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc --avg-wage 10000 --binary --by-file --no-cocomo --no-size --size-unit si --include-symlinks --debug --exclude-dir .git -f tabular -i go -c -d -M something -s name -w processor > /dev/null ; then
    echo -e "${GREEN}PASSED multiple options test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should run correctly with multiple options"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc -i sh -M "vendor|examples|p.*" > /dev/null ; then
    echo -e "${GREEN}PASSED regular expression ignore test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should run with regular expression ignore"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc "examples/shared_extension/" | grep -q "Coq"; then
    echo -e "${GREEN}PASSED shared extension test 1"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should be able to work with shared extension 1"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc "examples/shared_extension/" | grep -q "Verilog"; then
    echo -e "${GREEN}PASSED shared extension test 2"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should be able to work with shared extension 2"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc "examples/shared_extension/" | grep -q "V "; then
    echo -e "${GREEN}PASSED shared extension test 3"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should be able to work with shared extension 3"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc --ci | grep -q "\-\-\-\-"; then
    echo -e "${GREEN}PASSED ci param test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should be able to work with ci flag"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc "examples/denylist/" | grep -q "Java"; then
    echo -e "${RED}======================================================="
    echo -e "FAILED Should hit default .git denylist "
    echo -e "=======================================================${NC}"
    exit
else
    echo -e "${GREEN}PASSED denylist test"
fi

# Simple test to see if we get any concurrency issues
for i in {1..100}
do
    if ./scc > /dev/null ; then
        :
    else
        echo -e "${RED}======================================================="
        echo -e "FAILED Should not have concurrency issue"
        echo -e "=================================================${NC}"
        exit
    fi
done
echo -e "${GREEN}PASSED concurrency issue test"

if ./scc main.go > /dev/null ; then
    echo -e "${GREEN}PASSED file specified test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should run correctly with a file is specified"
    echo -e "=================================================${NC}"
    exit
fi

# Multiple directory or file arguments
if ./scc main.go README.md | grep -q "Go " ; then
    echo -e "${GREEN}PASSED multiple file argument test 1"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should work with multiple file arguments 1"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc main.go README.md | grep -q "Markdown " ; then
    echo -e "${GREEN}PASSED multiple file argument test 2"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should work with multiple file arguments 2"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc processor scripts > /dev/null ; then
    echo -e "${GREEN}PASSED multiple directory specified test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED Should run correctly with multiple directory specified"
    echo -e "=================================================${NC}"
    exit
fi

# Check for multiple regex via https://github.com/andyfitzgerald
a=$(./scc --not-match="(.*\.hex|.*\.d|.*\.o|.*\.csv|^(./)?[0-9]{8}_.*)" . | grep Estimated | md5sum)
b=$(./scc --not-match=".*\.hex" --not-match=".*\.d" --not-match=".*\.o" --not-match=".*\.csv" --not-match="^(./)?[0-9]{8}_.*" . | grep Estimated | md5sum)
if [ "$a" == "$b" ]; then
    echo -e "${GREEN}PASSED multiple regex test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED multiple regex test"
    echo -e "=================================================${NC}"
    exit
fi

a=$(./scc | grep Total)
b=$(./scc --no-ignore | grep Total)
if [ "$a" == "$b" ]; then
    echo "$a"
    echo "$b"
    echo -e "${RED}======================================================="
    echo -e "FAILED ignore filter"
    echo -e "=================================================${NC}"
    exit
else
    echo -e "${GREEN}PASSED ignore filter"
fi

a=$(./scc -i js ./examples/minified/ --no-scc-ignore)
b=$(./scc -i js -z ./examples/minified/ --no-scc-ignore)
if [ "$a" == "$b" ]; then
    echo "$a"
    echo "$b"
    echo -e "${RED}======================================================="
    echo -e "FAILED Minified check"
    echo -e "=================================================${NC}"
    exit
else
    echo -e "${GREEN}PASSED minified check"
fi

a=$(./scc -i js -z ./examples/minified/ --no-scc-ignore)
b=$(./scc -i js -z --no-min-gen ./examples/minified/ --no-scc-ignore)
if [ "$a" == "$b" ]; then
    echo "$a"
    echo "$b"
    echo -e "${RED}======================================================="
    echo -e "FAILED Minified ignored check"
    echo -e "=================================================${NC}"
    exit
else
    echo -e "${GREEN}PASSED minified ignored check"
fi

if ./scc ./examples/minified/ --no-min-gen --no-scc-ignore | grep -q "\$0"; then
    echo -e "${GREEN}PASSED removed min"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED removed min"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc ./examples/generated/ --no-min-gen --no-scc-ignore | grep -q "\$0"; then
    echo -e "${GREEN}PASSED removed gen"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED removed gen"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc -z ./examples/generated/ --no-scc-ignore | grep -q "C Header (gen)"; then
    echo -e "${GREEN}PASSED flagged as gen"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED flagged as gen"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc ./examples/minified/ -i js -z --no-scc-ignore | grep -q "JavaScript (mi"; then
    echo -e "${GREEN}PASSED flagged as min"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED flagged as min"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc -z --min-gen-line-length 1 --no-min-gen . | grep -q "\$0"; then
    echo -e "${GREEN}PASSED min gen line length"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED min gen line length"
    echo -e "=======================================================${NC}"
    exit
fi

# https://github.com/boyter/scc/issues/627 paired behaviour flags should be order
# sensitive so the last flag on the command line wins, allowing a flag set in a
# shell alias to be temporarily overridden by a later flag.
if ./scc --no-gen --gen ./examples/generated/ --no-scc-ignore | grep -q "(gen)"; then
    echo -e "${GREEN}PASSED last flag wins --no-gen --gen"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED --gen after --no-gen should win and flag generated files"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc --gen --no-gen ./examples/generated/ --no-scc-ignore | grep -q "\$0"; then
    echo -e "${GREEN}PASSED last flag wins --gen --no-gen"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED --no-gen after --gen should win and exclude generated files"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc -i js --no-min --min ./examples/minified/ --no-scc-ignore | grep -q "(mi"; then
    echo -e "${GREEN}PASSED last flag wins --no-min --min"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED --min after --no-min should win and flag minified files"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc -i js --min --no-min ./examples/minified/ --no-scc-ignore | grep -q "\$0"; then
    echo -e "${GREEN}PASSED last flag wins --min --no-min"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED --no-min after --min should win and exclude minified files"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc --no-min-gen -z ./examples/generated/ --no-scc-ignore | grep -q "(gen)"; then
    echo -e "${GREEN}PASSED last flag wins --no-min-gen -z"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED -z after --no-min-gen should win and flag generated files"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc --no-large --large-byte-count 0 ./examples/language | grep -q "\$0"; then
    echo -e "${GREEN}PASSED no large byte test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED no large byte test"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc --no-large --large-line-count 0 ./examples/language | grep -q "\$0"; then
    echo -e "${GREEN}PASSED no large line test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED no large line test"
    echo -e "=======================================================${NC}"
    exit
fi

# https://github.com/boyter/scc/issues/710 percent flag should add percentage fields to json output
if ./scc --percent --format json processor | grep -q "CodePercent"; then
    echo -e "${GREEN}PASSED json percent test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED json output should contain percentage fields with --percent"
    echo -e "=======================================================${NC}"
    exit
fi

if ./scc --percent --format json2 processor | grep -q "CodePercent"; then
    echo -e "${GREEN}PASSED json2 percent test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED json2 output should contain percentage fields with --percent"
    echo -e "=======================================================${NC}"
    exit
fi

# backwards compatibility, without --percent the json output should not contain percentage fields
if ./scc --format json processor | grep -q "CodePercent"; then
    echo -e "${RED}======================================================="
    echo -e "FAILED json output should not contain percentage fields without --percent"
    echo -e "=======================================================${NC}"
    exit
else
    echo -e "${GREEN}PASSED json no percent test"
fi

if ./scc --format json2 processor | grep -q "CodePercent"; then
    echo -e "${RED}======================================================="
    echo -e "FAILED json2 output should not contain percentage fields without --percent"
    echo -e "=======================================================${NC}"
    exit
else
    echo -e "${GREEN}PASSED json2 no percent test"
fi

# Config dotfile + @file integration tests (spec/01-config-dotfile). SCC_CONFIG_PATH is forced empty so a developer's global config cannot pollute these runs.
SCC_BIN="$(pwd)/scc"
export SCC_CONFIG_PATH=

# @file with a multi-token line ("-f csv") only works with the new shared tokenizer
tmp=$(mktemp -d)
echo 'package main' > "$tmp/main.go"
printf -- '# count this dir as csv\n-f csv\nmain.go\n' > "$tmp/flags.txt"
if (cd "$tmp" && "$SCC_BIN" @flags.txt) | grep -q "Language,Lines,Code"; then
    echo -e "${GREEN}PASSED @file multi-token + comment test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED @file should tokenize multi-token lines and strip comments"
    echo -e "=======================================================${NC}"
    rm -rf "$tmp"
    exit
fi
rm -rf "$tmp"

# exclude-dir footgun fix: a CLI --exclude-dir must union with the built-in .git/.hg/.svn defaults, not replace them
tmp=$(mktemp -d)
mkdir -p "$tmp/.git" "$tmp/vendor" "$tmp/keep"
echo 'package a' > "$tmp/.git/x.go"
echo 'package b' > "$tmp/vendor/y.go"
echo 'package c' > "$tmp/keep/z.go"
out=$("$SCC_BIN" --exclude-dir vendor -f csv --by-file "$tmp")
if echo "$out" | grep -q "z.go" && ! echo "$out" | grep -q "x.go" && ! echo "$out" | grep -q "y.go"; then
    echo -e "${GREEN}PASSED exclude-dir preserves built-in defaults test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED --exclude-dir must union with the built-in .git/.hg/.svn defaults, not replace them"
    echo -e "${out}"
    echo -e "=======================================================${NC}"
    rm -rf "$tmp"
    exit
fi
rm -rf "$tmp"

# exclude-dir written with a leading ./ should exclude the same directory as without it
tmp=$(mktemp -d)
mkdir -p "$tmp/vendor" "$tmp/keep"
echo 'package b' > "$tmp/vendor/y.go"
echo 'package c' > "$tmp/keep/z.go"
out=$(cd "$tmp" && "$SCC_BIN" --exclude-dir ./vendor -f csv --by-file .)
if echo "$out" | grep -q "z.go" && ! echo "$out" | grep -q "y.go"; then
    echo -e "${GREEN}PASSED exclude-dir with leading ./ test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED --exclude-dir ./vendor should exclude the vendor directory"
    echo -e "${out}"
    echo -e "=======================================================${NC}"
    rm -rf "$tmp"
    exit
fi
rm -rf "$tmp"

# project .sccconfig discovery + CLI precedence (global < project < CLI)
tmp=$(mktemp -d)
echo 'package main' > "$tmp/main.go"
printf -- '--format csv\n' > "$tmp/.sccconfig"
if (cd "$tmp" && "$SCC_BIN") | grep -q "Language,Lines,Code"; then
    echo -e "${GREEN}PASSED project .sccconfig discovery test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED project ./.sccconfig should be auto-discovered and applied"
    echo -e "=======================================================${NC}"
    rm -rf "$tmp"
    exit
fi
if (cd "$tmp" && "$SCC_BIN" --format json) | grep -q '\[{'; then
    echo -e "${GREEN}PASSED CLI overrides config precedence test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED a CLI flag must override the same flag from a project .scc"
    echo -e "=======================================================${NC}"
    rm -rf "$tmp"
    exit
fi
rm -rf "$tmp"

# security: a config file must never write to disk; clustered -do (-d + -o) is the headline case a naive scan misses
tmp=$(mktemp -d)
echo 'package main' > "$tmp/main.go"
printf -- '-do evil.csv\n' > "$tmp/.scc"
(cd "$tmp" && "$SCC_BIN" > /dev/null)
if [ -f "$tmp/evil.csv" ]; then
    echo -e "${RED}======================================================="
    echo -e "FAILED a config file must NOT be able to write a file (clustered -do leaked through)"
    echo -e "=======================================================${NC}"
    rm -rf "$tmp"
    exit
else
    echo -e "${GREEN}PASSED config cannot write a file test"
fi
rm -rf "$tmp"

# the flip side: a genuine CLI -o must still write even when config is present
tmp=$(mktemp -d)
echo 'package main' > "$tmp/main.go"
printf -- '--no-cocomo\n' > "$tmp/.scc"
(cd "$tmp" && "$SCC_BIN" -f csv -o good.csv > /dev/null)
if [ -s "$tmp/good.csv" ]; then
    echo -e "${GREEN}PASSED genuine CLI -o writes with config present test"
else
    echo -e "${RED}======================================================="
    echo -e "FAILED a genuine CLI -o must still write a file when a project .scc is present"
    echo -e "=======================================================${NC}"
    rm -rf "$tmp"
    exit
fi
rm -rf "$tmp"

unset SCC_CONFIG_PATH

echo -e  "${NC}Checking compile targets..."

echo "   darwin..."
GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w"
GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w"
echo "   windows..."
GOOS=windows GOARCH=amd64 go build -ldflags="-s -w"
GOOS=windows GOARCH=386 go build -ldflags="-s -w"
GOOS=windows GOARCH=arm64 go build -ldflags="-s -w"
echo "   linux..."
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w"
GOOS=linux GOARCH=386 go build -ldflags="-s -w"
GOOS=linux GOARCH=arm64 go build -ldflags="-s -w"
GOOS=linux GOARCH=riscv64 go build -ldflags="-s -w"
GOOS=linux GOARCH=loong64 go build -ldflags="-s -w"

echo -e "${NC}Cleaning up..."
rm ./scc
rm ./scc.exe
rm .tmp_scc_yaml
rm ./code.db


echo -e "${GREEN}================================================="
echo -e "ALL TESTS PASSED"
echo -e "=================================================${NC}"
