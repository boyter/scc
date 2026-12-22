// SPDX-License-Identifier: MIT

package processor

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// Counting the lines of tests, which is what --tests asks for.
//
// The figure is how many of a file's lines of code belong to tests. It is a
// part of Code and never a fourth kind of line beside it, so every other
// column reads exactly as it does without the flag and the lines that are not
// tests are Code less Tests.
//
// Two things make a line a test. The first is the file it is in: most
// languages keep their tests in files of their own, told apart by a name or a
// directory, and every line of code in one of those is a test. The second is
// the language itself: Rust keeps its unit tests in the file they test, behind
// an attribute, and those are read out of the file by a scanner written for
// it. See testRules for the first and inlineTestCounters for the second.

// defaultTestPatterns are the directories that hold tests whatever language is
// in them, which is why a fixture written in JSON counts along with the code
// that reads it. They are the names that say test outright. spec/ is left to
// the languages that use it for tests, since to the rest it is where a
// specification lives, and a directory named for the tool that runs what is
// in it, cypress/ or playwright/, is left to --test-pattern.
var defaultTestPatterns = []string{
	"test/",
	"tests/",
	"*Test/",
	"*Tests/",
	"*-test/",
	"*-tests/",
	"*_test/",
	"*_tests/",
	"*.test/",
	"*.tests/",
	"unittest/",
	"unittests/",
	"__tests__/",
	"__mocks__/",
	"testdata/",
	"e2e/",
}

// testGlob is one glob, compiled. Nearly every pattern there is turns out to be
// a name, a name with one star in it or a word with a star either side, and
// each of those is a comparison or two. path.Match reads its pattern afresh on
// every call, and with a dozen patterns asked of every directory above every
// file that was most of what --tests cost, so it is kept for the patterns that
// need it: the ones with a question mark, a class or a second star elsewhere.
type testGlob struct {
	kind testGlobKind
	// prefix and suffix are the text either side of the star of an affix,
	// and prefix alone is the whole of an exact name and the middle of a
	// contains.
	prefix  string
	suffix  string
	pattern string
}

type testGlobKind int

const (
	testGlobExact    testGlobKind = iota // conftest.py
	testGlobAffix                        // *_test.go, test_*.py, *Tests
	testGlobContains                     // *.test.*
	testGlobGeneral                      // anything else, left to path.Match
)

func compileTestGlob(pattern string) (testGlob, error) {
	if _, err := path.Match(pattern, ""); err != nil {
		return testGlob{}, err
	}

	glob := testGlob{kind: testGlobGeneral, pattern: pattern}

	stars := strings.Count(pattern, "*")
	if strings.ContainsAny(pattern, `?[\`) {
		return glob, nil
	}

	switch {
	case stars == 0:
		glob.kind = testGlobExact
		glob.prefix = pattern
	case stars == 1:
		glob.kind = testGlobAffix
		glob.prefix, glob.suffix, _ = strings.Cut(pattern, "*")
	case stars == 2 && len(pattern) > 2 && pattern[0] == '*' && pattern[len(pattern)-1] == '*':
		glob.kind = testGlobContains
		glob.prefix = pattern[1 : len(pattern)-1]
	}

	return glob, nil
}

func (g *testGlob) match(name string) bool {
	switch g.kind {
	case testGlobExact:
		return name == g.prefix
	case testGlobAffix:
		return len(name) >= len(g.prefix)+len(g.suffix) && strings.HasPrefix(name, g.prefix) && strings.HasSuffix(name, g.suffix)
	case testGlobContains:
		return strings.Contains(name, g.prefix)
	}

	// The pattern was checked when it was compiled, so this cannot fail on it.
	ok, _ := path.Match(g.pattern, name)
	return ok
}

// testRule is a set of test patterns compiled into the shapes they are matched
// in.
type testRule struct {
	// files are globs matched against the name of the file.
	files []testGlob
	// names are the directories named outright, test and tests and the like,
	// which is most of them and one lookup for each directory above a file.
	names map[string]bool
	// dirs are the rest: globs matched against the names of the directories
	// above the file. One entry is a run of them that has to match directories
	// that follow one another, so src/it/ is held as src then it.
	dirs [][]testGlob
}

// add compiles one pattern into the rule. A trailing slash makes it a
// directory, anything else is the name of a file.
func (r *testRule) add(pattern string) error {
	if strings.HasSuffix(pattern, "/") {
		var run []testGlob
		for _, segment := range strings.Split(strings.Trim(pattern, "/"), "/") {
			if segment == "" {
				return fmt.Errorf("empty directory name")
			}
			glob, err := compileTestGlob(segment)
			if err != nil {
				return err
			}
			run = append(run, glob)
		}

		if len(run) == 1 && run[0].kind == testGlobExact {
			if r.names == nil {
				r.names = map[string]bool{}
			}
			r.names[run[0].prefix] = true
			return nil
		}
		r.dirs = append(r.dirs, run)
		return nil
	}

	if pattern == "" {
		return fmt.Errorf("empty pattern")
	}
	if strings.Contains(pattern, "/") {
		return fmt.Errorf("a file name cannot hold a /, end the pattern with one to name a directory")
	}
	glob, err := compileTestGlob(pattern)
	if err != nil {
		return err
	}
	r.files = append(r.files, glob)
	return nil
}

// matches reports whether a file of this name under these directories is a
// test.
func (r *testRule) matches(dirs []string, name string) bool {
	for i := range r.files {
		if r.files[i].match(name) {
			return true
		}
	}

	if len(r.names) != 0 {
		for _, dir := range dirs {
			if r.names[dir] {
				return true
			}
		}
	}

	for _, run := range r.dirs {
		for start := 0; start+len(run) <= len(dirs); start++ {
			matched := true
			for i := range run {
				if !run[i].match(dirs[start+i]) {
					matched = false
					break
				}
			}
			if matched {
				return true
			}
		}
	}

	return false
}

// ValidateTestPattern reports what is wrong with a test pattern, or nil. It is
// what the generator holds every testfiles entry of languages.json to, so a
// pattern that could never match fails the build rather than a count.
func ValidateTestPattern(pattern string) error {
	return (&testRule{}).add(pattern)
}

// testRules is what decides a test by its path. common holds the patterns
// that apply to every file, which are the defaults and whatever --test-pattern
// added, and languages holds the testfiles of each language that has any.
//
// Built once by setupTestRules and only read after that, so the counting
// workers share it without a lock.
var testRules struct {
	common    testRule
	languages map[string]*testRule
}

// setupTestRules compiles the test patterns. Called from ProcessConstants on
// every run, so it starts from nothing each time.
func setupTestRules() {
	testRules.common = testRule{}
	testRules.languages = map[string]*testRule{}

	for _, pattern := range defaultTestPatterns {
		_ = testRules.common.add(pattern)
	}

	for _, pattern := range TestPatterns {
		if err := testRules.common.add(filepath.ToSlash(pattern)); err != nil {
			printError(fmt.Sprintf("ignoring test-pattern %q: %s", pattern, err))
		}
	}

	for name, language := range languageDatabase {
		if len(language.TestFiles) == 0 {
			continue
		}

		rule := &testRule{}
		for _, pattern := range language.TestFiles {
			// A built-in pattern was validated when constants.go was
			// generated, so this can only be one from a --languages-file.
			if err := rule.add(pattern); err != nil {
				printError(fmt.Sprintf("ignoring testfiles pattern %q of language %s: %s", pattern, name, err))
			}
		}
		testRules.languages[name] = rule
	}
}

// testRoots are the paths given on the command line whose leading directories
// say nothing about the files under them, each held as the path and how much
// of it to drop. Counting /home/me/test/project must not make a test of every
// file in it, so for a root given as an absolute path, or one that climbs out
// of the working directory, only its own name and what lies below it are
// matched against the directory patterns. A root given relative to the working
// directory is matched whole, because src/test was typed by someone who meant
// it.
var testRoots []testRoot

type testRoot struct {
	path string
	skip int
}

// setTestRoots records the cleaned paths a run was given. Called once per run
// before any file is counted.
func setTestRoots(paths ...[]string) {
	testRoots = nil

	for _, list := range paths {
		for _, root := range list {
			outside := root == ".." || strings.HasPrefix(root, ".."+string(filepath.Separator))
			if !filepath.IsAbs(root) && !outside {
				continue
			}
			testRoots = append(testRoots, testRoot{
				path: root,
				skip: len(root) - len(filepath.Base(root)),
			})
		}
	}
}

// testPath returns the part of a location the directory patterns look at.
func testPath(location string) string {
	skip := 0
	for _, root := range testRoots {
		if root.skip <= skip || !strings.HasPrefix(location, root.path) {
			continue
		}
		// The root itself, or something under it, and not a sibling that
		// merely starts with the same letters.
		rest := location[len(root.path):]
		if rest == "" || rest[0] == filepath.Separator || strings.HasSuffix(root.path, string(filepath.Separator)) {
			skip = root.skip
		}
	}

	return location[skip:]
}

// isTestFile reports whether a file is a test going by where it is and what it
// is called, which is asked of the patterns every file answers to and then of
// the ones its language adds.
func isTestFile(fileJob *FileJob) bool {
	location := filepath.ToSlash(testPath(fileJob.Location))
	dir, name := path.Split(location)
	if name == "" {
		name = fileJob.Filename
	}

	// Nearly every path is shallower than this, so the names of its
	// directories fit without an allocation.
	var buffer [16]string
	dirs := buffer[:0]
	for dir != "" {
		var segment string
		segment, dir, _ = strings.Cut(dir, "/")
		if segment != "" && segment != "." {
			dirs = append(dirs, segment)
		}
	}

	if testRules.common.matches(dirs, name) {
		return true
	}

	if rule, ok := testRules.languages[fileJob.Language]; ok {
		return rule.matches(dirs, name)
	}

	return false
}

// inlineTestCounters are the languages that keep tests in the same file as the
// code they test, each with the scanner that finds them. A scanner returns the
// lines of code its tests take up.
//
// Keyed on the name of the built-in language, so one a custom file replaced
// is left alone the way its counter is: the scanner knows the syntax of the
// language scc ships and not what the replacement describes.
var inlineTestCounters = map[string]func(fileJob *FileJob) int64{
	"Rust": rustInlineTests,
}

// countTests fills in fileJob.Tests. Called by CountStats once the lines of the
// file have been counted, and before anything renames its language.
func countTests(fileJob *FileJob) {
	fileJob.Tests = 0
	if fileJob.Code == 0 {
		return
	}

	if isTestFile(fileJob) {
		fileJob.Tests = fileJob.Code
		return
	}

	if count, ok := inlineTestCounters[fileJob.Language]; ok && !customOverriddenNames[fileJob.Language] {
		// The regions are counted by the same loop that counted the file, so
		// they cannot hold more code than it does. The bound is here for the
		// file that ends inside a string or a comment, where a region read on
		// its own may see the tail of it differently.
		fileJob.Tests = min(count(fileJob), fileJob.Code)
	}
}

// countRegionCode returns the lines of code in one region of a file, counted
// by the same loop that counted the file. The region has to start at the
// start of a line and end at the end of one, and start outside any comment or
// string, which is what makes its lines count as they did in the file.
func countRegionCode(fileJob *FileJob, region []byte) int64 {
	if len(region) == 0 {
		return 0
	}

	// A job of its own, so nothing the caller asked of the file, a callback
	// or a per byte classification, is run a second time over part of it.
	// The location says what it is, because the loop names it under --trace
	// and numbers its lines from the start of the region.
	job := FileJob{
		Language: fileJob.Language,
		Filename: fileJob.Filename,
		Location: fileJob.Location + " (tests)",
		Content:  region,
		Bytes:    int64(len(region)),
	}
	countLines(&job, 0, len(region)-1)

	return job.Code
}
