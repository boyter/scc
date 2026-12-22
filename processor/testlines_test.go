// SPDX-License-Identifier: MIT

package processor

import (
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// withTests turns --tests on for one test, with the rules built the way a run
// builds them, and puts everything back afterwards.
func withTests(t *testing.T, patterns ...string) {
	t.Helper()

	prevTests, prevPatterns, prevRoots := Tests, TestPatterns, testRoots
	t.Cleanup(func() {
		Tests, TestPatterns, testRoots = prevTests, prevPatterns, prevRoots
		ProcessConstants()
	})

	Tests = true
	TestPatterns = patterns
	testRoots = nil
	ProcessConstants()
}

func TestTestRuleAdd(t *testing.T) {
	valid := []string{"*_test.go", "test_*.py", "conftest.py", "tests/", "*Tests/", "src/it/", "/tests/", "Test[A-Z]*.java"}
	for _, pattern := range valid {
		if err := ValidateTestPattern(pattern); err != nil {
			t.Errorf("ValidateTestPattern(%q) = %v, want nil", pattern, err)
		}
	}

	invalid := []string{"", "/", "a//b/", "src/*_test.go", "[", "bad[/"}
	for _, pattern := range invalid {
		if err := ValidateTestPattern(pattern); err == nil {
			t.Errorf("ValidateTestPattern(%q) = nil, want an error", pattern)
		}
	}
}

func TestTestRuleMatches(t *testing.T) {
	rule := &testRule{}
	for _, pattern := range []string{"*_test.go", "spec/", "src/it/"} {
		if err := rule.add(pattern); err != nil {
			t.Fatalf("add(%q): %v", pattern, err)
		}
	}

	cases := []struct {
		dirs []string
		name string
		want bool
	}{
		{nil, "main_test.go", true},
		{nil, "main.go", false},
		{[]string{"pkg"}, "main_test.go", true},
		{[]string{"spec"}, "anything.rb", true},
		{[]string{"lib", "spec", "models"}, "user.rb", true},
		// A directory pattern is a whole name and never part of one.
		{[]string{"specs"}, "user.rb", false},
		{[]string{"inspect"}, "user.rb", false},
		// A run of directories has to be a run.
		{[]string{"src", "it", "java"}, "Foo.java", true},
		{[]string{"src", "main", "it"}, "Foo.java", false},
		{[]string{"it", "src"}, "Foo.java", false},
		{[]string{"it"}, "Foo.java", false},
		// A directory pattern is not matched against the name of the file.
		{nil, "spec", false},
	}

	for _, c := range cases {
		if got := rule.matches(c.dirs, c.name); got != c.want {
			t.Errorf("matches(%v, %q) = %t, want %t", c.dirs, c.name, got, c.want)
		}
	}
}

// A glob is compiled into a comparison where it can be, and the comparison has
// to answer what path.Match answers for the same pattern, which is the meaning
// the patterns are documented with.
func TestCompiledGlobAgreesWithPathMatch(t *testing.T) {
	patterns := []string{
		"conftest.py", "test", "*", "**", "*_test.go", "test_*", "test_*.py", "*Test", "*Tests", "*.test.*", "*.cy.*",
		"a*b", "a*b*c", "*a*b", "a*b*", "?est", "Test[A-Z]*.java", "[a-c]*", `\*_test.go`, "*.t", "*.t.sol", "t",
	}
	for _, language := range languageDatabase {
		for _, pattern := range language.TestFiles {
			patterns = append(patterns, strings.TrimSuffix(pattern, "/"))
		}
	}
	for _, pattern := range defaultTestPatterns {
		patterns = append(patterns, strings.TrimSuffix(pattern, "/"))
	}

	names := []string{
		"", "t", "test", "tests", "Test", "Tests", "_test", "test_", "a_test.go", "_test.go", "test_.py", "test_a.py",
		"conftest.py", "xconftest.py", "conftest.pyc", "a.test.js", ".test.", "a.test", "test.js", "a.cy.ts", "ab", "aXb",
		"abc", "aXbYc", "best", "TestA.java", "Testa.java", "FooTest", "FooTests", "Contest", "*_test.go", "a.t", "a.t.sol",
		"MyApp.Tests", "integration-tests", "spec", "specs", "e2e", "testdata", "__tests__", "unittest", "FooSpec.scala",
		"tb_cpu.v", "cpu_tb.vhd", "Foo.Tests.ps1", "login.feature", "x.tftest.hcl", "é_test.go", "test_é",
	}

	for _, pattern := range patterns {
		glob, err := compileTestGlob(pattern)
		if err != nil {
			t.Errorf("compileTestGlob(%q): %v", pattern, err)
			continue
		}
		for _, name := range names {
			want, _ := path.Match(pattern, name)
			if got := glob.match(name); got != want {
				t.Errorf("pattern %q (kind %d) on %q = %t, path.Match says %t", pattern, glob.kind, name, got, want)
			}
		}
	}
}

// Every pattern scc ships has to be one the matcher can read. The generator
// holds languages.json to the same check, and this holds the compiled table.
func TestBuiltInTestPatternsAreValid(t *testing.T) {
	for _, pattern := range defaultTestPatterns {
		if err := ValidateTestPattern(pattern); err != nil {
			t.Errorf("default pattern %q: %v", pattern, err)
		}
	}

	withPatterns := 0
	for name, language := range languageDatabase {
		for _, pattern := range language.TestFiles {
			if err := ValidateTestPattern(pattern); err != nil {
				t.Errorf("language %s pattern %q: %v", name, pattern, err)
			}
		}
		if len(language.TestFiles) != 0 {
			withPatterns++
		}
	}

	if withPatterns == 0 {
		t.Error("no language has any testfiles, the table was not generated")
	}
}

func TestIsTestFile(t *testing.T) {
	withTests(t)

	cases := []struct {
		language string
		location string
		want     bool
	}{
		// By the name of the file.
		{"Go", "processor/workers_test.go", true},
		{"Go", "processor/workers.go", false},
		{"Go", "latest.go", false},
		{"Go", "contest.go", false},
		{"Python", "pkg/test_models.py", true},
		{"Python", "pkg/models_test.py", true},
		{"Python", "pkg/conftest.py", true},
		{"Python", "pkg/contest.py", false},
		{"Python", "pkg/attestation.py", false},
		{"JavaScript", "src/app.test.js", true},
		{"JavaScript", "src/app.spec.mjs", true},
		{"JavaScript", "src/app.js", false},
		{"TypeScript", "src/app.spec.ts", true},
		{"TypeScript", "src/app.test.tsx", true},
		{"TypeScript", "src/login.cy.ts", true},
		{"TypeScript", "src/inspect.ts", false},
		{"Java", "src/main/java/FooTest.java", true},
		{"Java", "src/main/java/FooTests.java", true},
		{"Java", "src/main/java/Contest.java", false},
		{"Java", "src/main/java/Foo.java", false},
		{"C#", "App/FooTests.cs", true},
		{"PHP", "app/UserTest.php", true},
		{"PHP", "app/User.php", false},
		{"Ruby", "lib/user_spec.rb", true},
		{"Ruby", "lib/test_user.rb", true},
		{"Ruby", "lib/user.rb", false},
		{"Rust", "src/parser_tests.rs", true},
		{"Rust", "src/parser/tests.rs", true},
		{"Rust", "src/chain_spec.rs", false},
		{"C++", "src/parser_unittest.cc", true},
		{"Swift", "Sources/FooTests.swift", true},
		{"Elixir", "lib/foo_test.exs", true},
		{"Gherkin Specification", "features/login.feature", true},

		// A pattern belongs to its language and says nothing about another.
		{"Go", "pkg/pod_spec.go", false},
		{"Python", "pkg/FooTest.py", false},
		{"Markdown", "notes_test.md", false},

		// By a directory, whatever the language.
		{"Java", "src/test/java/com/acme/Helper.java", true},
		{"PHP", "tests/Feature/Fixtures/data.php", true},
		{"JSON", "tests/fixtures/data.json", true},
		{"Go", "pkg/testdata/input.go", true},
		{"JavaScript", "src/__tests__/app.js", true},
		{"JavaScript", "src/__mocks__/fs.js", true},
		{"C#", "MyApp.Tests/Helper.cs", true},
		{"Swift", "MyAppUITests/Launch.swift", true},
		{"Kotlin", "src/androidTest/kotlin/Helper.kt", true},
		{"Python", "integration-tests/helper.py", true},
		{"TypeScript", "e2e/support.ts", true},
		{"Go", "contests/main.go", false},
		{"Go", "latest/main.go", false},
		{"Go", "attest/main.go", false},
		{"Go", "testing/main.go", false},

		// spec/ is a test directory only to the languages that say so.
		{"Ruby", "spec/support/helpers.rb", true},
		{"JavaScript", "spec/support/helpers.js", true},
		{"Markdown", "spec/protocol.md", false},
		{"Go", "spec/types.go", false},

		{"Perl", "t/lib/Helper.pm", true},
		{"Perl", "lib/Helper.pm", false},
	}

	for _, c := range cases {
		job := &FileJob{Language: c.language, Location: filepath.FromSlash(c.location), Filename: filepath.Base(c.location)}
		if got := isTestFile(job); got != c.want {
			t.Errorf("isTestFile(%s, %q) = %t, want %t", c.language, c.location, got, c.want)
		}
	}
}

func TestIsTestFileUserPatterns(t *testing.T) {
	withTests(t, "*.cy.custom", "integration/", "src/it/", "bad[")

	cases := []struct {
		language string
		location string
		want     bool
	}{
		{"Go", "integration/helper.go", true},
		{"Java", "src/it/java/Foo.java", true},
		{"Java", "src/main/java/Foo.java", false},
		{"Plain Text", "notes.cy.custom", true},
		// The built-in conventions still apply alongside.
		{"Go", "main_test.go", true},
		{"Go", "main.go", false},
	}

	for _, c := range cases {
		job := &FileJob{Language: c.language, Location: filepath.FromSlash(c.location), Filename: filepath.Base(c.location)}
		if got := isTestFile(job); got != c.want {
			t.Errorf("isTestFile(%s, %q) = %t, want %t", c.language, c.location, got, c.want)
		}
	}
}

// The directories that lead to a root given as an absolute path, or one that
// climbs out of the working directory, are not part of the project and must
// not make a test of everything in it.
func TestTestPathIgnoresTheWayToTheRoot(t *testing.T) {
	withTests(t)

	abs := func(p string) string {
		full, err := filepath.Abs(filepath.FromSlash(p))
		if err != nil {
			t.Fatal(err)
		}
		return full
	}

	root := abs("/home/me/tests/project")
	outside := filepath.FromSlash("../tests/other")
	testsRoot := abs("/work/tests")
	setTestRoots([]string{root, outside, testsRoot, "relative/tests"}, nil)

	cases := []struct {
		location string
		want     bool
	}{
		{filepath.Join(root, "src", "main.go"), false},
		{filepath.Join(root, "src", "main_test.go"), true},
		{filepath.Join(root, "tests", "helper.go"), true},
		{filepath.Join(outside, "main.go"), false},
		{filepath.Join(outside, "test", "main.go"), true},
		// The root's own name does count: scc /work/tests is a count of tests.
		{filepath.Join(testsRoot, "helper.go"), true},
		// A relative root is matched whole.
		{filepath.FromSlash("relative/tests/helper.go"), true},
		// Not under any root, so nothing is known about it and all of it counts.
		{abs("/elsewhere/tests/helper.go"), true},
		// A sibling that only starts with the same letters is not under the root.
		{root + "-old" + string(filepath.Separator) + "main.go", true},
	}

	for _, c := range cases {
		job := &FileJob{Language: "Go", Location: c.location, Filename: filepath.Base(c.location)}
		if got := isTestFile(job); got != c.want {
			t.Errorf("isTestFile(%q) = %t, want %t (matched against %q)", c.location, got, c.want, testPath(c.location))
		}
	}

	// A file named outright is known by its name alone.
	file := filepath.Join(abs("/home/me/tests"), "main.go")
	setTestRoots(nil, []string{file})
	if isTestFile(&FileJob{Language: "Go", Location: file, Filename: "main.go"}) {
		t.Errorf("isTestFile(%q) = true for a file given by an absolute path", file)
	}

	setTestRoots(nil, nil)
	if len(testRoots) != 0 {
		t.Errorf("setTestRoots with nothing left %d roots behind", len(testRoots))
	}
}

func countedJob(language, location, content string) *FileJob {
	job := &FileJob{
		Language: language,
		Location: location,
		Filename: filepath.Base(location),
		Content:  []byte(content),
		Bytes:    int64(len(content)),
	}
	CountStats(job)
	return job
}

func TestCountStatsTests(t *testing.T) {
	withTests(t)

	source := "package main\n\n// a comment\nfunc main() {\n\tprintln(1)\n}\n"

	test := countedJob("Go", "main_test.go", source)
	if test.Code != 4 || test.Tests != 4 {
		t.Errorf("test file: Code = %d, Tests = %d, want 4 and 4", test.Code, test.Tests)
	}
	if test.Lines != 6 || test.Comment != 1 || test.Blank != 1 {
		t.Errorf("test file: Lines/Comment/Blank = %d/%d/%d, want 6/1/1", test.Lines, test.Comment, test.Blank)
	}

	plain := countedJob("Go", "main.go", source)
	if plain.Code != 4 || plain.Tests != 0 {
		t.Errorf("plain file: Code = %d, Tests = %d, want 4 and 0", plain.Code, plain.Tests)
	}

	// Comments and blanks in a test are not lines of tests.
	comments := countedJob("Go", "doc_test.go", "// only\n// comments\n\n")
	if comments.Tests != 0 {
		t.Errorf("a test file with no code has Tests = %d, want 0", comments.Tests)
	}

	empty := countedJob("Go", "empty_test.go", "")
	if empty.Tests != 0 {
		t.Errorf("an empty test file has Tests = %d, want 0", empty.Tests)
	}
}

func TestCountStatsTestsOffByDefault(t *testing.T) {
	if Tests {
		t.Fatal("Tests should default to false")
	}
	ProcessConstants()

	job := countedJob("Go", "main_test.go", "package main\n\nfunc main() {}\n")
	if job.Tests != 0 {
		t.Errorf("Tests = %d without the flag, want 0", job.Tests)
	}
}

// A file the generated check renames is still looked up under the language it
// was counted as.
func TestCountStatsTestsBeforeGeneratedRename(t *testing.T) {
	withTests(t)

	prevGenerated, prevMarkers := Generated, GeneratedMarkers
	t.Cleanup(func() { Generated, GeneratedMarkers = prevGenerated, prevMarkers })
	Generated = true
	GeneratedMarkers = []string{"do not edit"}

	job := countedJob("Go", "zz_generated_test.go", "// Code generated. DO NOT EDIT.\npackage main\n\nfunc main() {}\n")
	if !job.Generated || !strings.HasSuffix(job.Language, "(gen)") {
		t.Fatalf("fixture was not marked generated: %q", job.Language)
	}
	if job.Tests != job.Code || job.Code == 0 {
		t.Errorf("generated test file: Code = %d, Tests = %d, want them equal", job.Code, job.Tests)
	}
}

// A category minted by --count-as-pattern is a copy of its base language, and
// keeps what that language calls a test.
func TestCountRuleInheritsTestFiles(t *testing.T) {
	prevRules, prevCompiled := CountRules, compiledCountRules
	t.Cleanup(func() {
		CountRules, compiledCountRules = prevRules, prevCompiled
		delete(languageDatabase, "Ruby Service")
	})
	CountRules = []CountRule{{Engine: MatchGlob, Pattern: "*/services/*", Name: "Ruby Service", BaseLanguage: "Ruby"}}
	compiledCountRules = nil

	withTests(t)

	if !isTestFile(&FileJob{Language: "Ruby Service", Location: "app/services/billing_spec.rb", Filename: "billing_spec.rb"}) {
		t.Error("a category cloned from Ruby should treat *_spec.rb as a test")
	}
	if isTestFile(&FileJob{Language: "Ruby Service", Location: "app/services/billing.rb", Filename: "billing.rb"}) {
		t.Error("a category cloned from Ruby should not treat billing.rb as a test")
	}
}

func TestProcessFlagsTestPatternImpliesTests(t *testing.T) {
	prevTests, prevPatterns := Tests, TestPatterns
	t.Cleanup(func() { Tests, TestPatterns = prevTests, prevPatterns })

	Tests = false
	TestPatterns = nil
	processFlags()
	if Tests {
		t.Error("Tests should remain false when TestPatterns is empty")
	}

	TestPatterns = []string{"integration/"}
	processFlags()
	if !Tests {
		t.Error("Tests should be implied by a non-empty TestPatterns")
	}
}
