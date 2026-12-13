// SPDX-License-Identifier: MIT

package main

// End-to-end tests for custom languages.json support (issue #462): the flag
// from the CLI, from a project .sccconfig dotfile, and the combination of
// both. See PLAN-462-custom-languages.md.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const customLangJSON = `{
  "MyLang": {
    "line_comment": ["//"],
    "complexitychecks": ["if"],
    "extensions": ["my"],
    "quotes": [{"start": "\"", "end": "\""}, {"start": "'", "end": "'"}],
    "keywords": ["func", "var"],
    "escape": "\\"
  }
}`

const customLangSource = "// a comment\nfunc main() {\n    if x { y = 1 }\n}\ns = \"text\"\n"

// writeCustomLangDir creates a temp dir holding a .my source file and an
// optional languages file, returning the dir.
func writeCustomLangDir(t *testing.T, langsFileName string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.my"), []byte(customLangSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if langsFileName != "" {
		if err := os.WriteFile(filepath.Join(dir, langsFileName), []byte(customLangJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLanguagesFileCLIFlag(t *testing.T) {
	dir := writeCustomLangDir(t, "mylang.json")

	out, err := runSCCDir(t, dir, noGlobalConfig,
		"--no-cocomo", "--format", "csv", "--languages-file", "mylang.json")
	if err != nil {
		t.Fatalf("scc --languages-file failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "MyLang") {
		t.Errorf("custom language not counted via CLI flag, output:\n%s", out)
	}
}

func TestLanguagesFileFromProjectConfig(t *testing.T) {
	dir := writeCustomLangDir(t, "mylang.json")
	if err := os.WriteFile(filepath.Join(dir, ".sccconfig"),
		[]byte("--no-cocomo\n--format csv\n--languages-file mylang.json\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSCCDir(t, dir, noGlobalConfig)
	if err != nil {
		t.Fatalf("scc with .sccconfig --languages-file failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "MyLang") {
		t.Errorf("custom language not counted via project .sccconfig, output:\n%s", out)
	}
}

func TestLanguagesFileFromGlobalConfig(t *testing.T) {
	dir := writeCustomLangDir(t, "mylang.json")
	global := filepath.Join(t.TempDir(), "global.sccconfig")
	if err := os.WriteFile(global,
		[]byte("--no-cocomo\n--format csv\n--languages-file mylang.json\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// The global config's relative path resolves against the working
	// directory of the run, same as CLI paths.
	out, err := runSCCDir(t, dir, append(noGlobalConfig, "SCC_CONFIG_PATH="+global))
	if err != nil {
		t.Fatalf("scc with SCC_CONFIG_PATH --languages-file failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "MyLang") {
		t.Errorf("custom language not counted via global config, output:\n%s", out)
	}
}

func TestLanguagesFileBothConfigAndCLI(t *testing.T) {
	dir := writeCustomLangDir(t, "mylang.json")

	// A second file from the CLI, on top of one from the config. Both must load.
	extra := `{"OtherLang": {"extensions": ["ol"], "line_comment": ["#"]}}`
	if err := os.WriteFile(filepath.Join(dir, "extra.json"), []byte(extra), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sample.ol"), []byte("# hi\nx = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".sccconfig"),
		[]byte("--no-cocomo\n--format csv\n--languages-file mylang.json\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSCCDir(t, dir, noGlobalConfig, "--languages-file", "extra.json")
	if err != nil {
		t.Fatalf("scc with config and CLI languages files failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "MyLang") {
		t.Errorf("config languages file lost when CLI flag also given, output:\n%s", out)
	}
	if !strings.Contains(out, "OtherLang") {
		t.Errorf("CLI languages file not loaded alongside config's, output:\n%s", out)
	}
}

func TestLanguagesFileMissingFails(t *testing.T) {
	dir := writeCustomLangDir(t, "")

	out, err := runSCCDir(t, dir, noGlobalConfig,
		"--no-cocomo", "--languages-file", "nope.json")
	if err == nil {
		t.Errorf("expected failure for missing languages file, output:\n%s", out)
	}
	if !strings.Contains(out, "nope.json") {
		t.Errorf("error does not name the missing file, output:\n%s", out)
	}
}

func TestLanguagesFileConfigBadFileAttributed(t *testing.T) {
	dir := writeCustomLangDir(t, "")
	if err := os.WriteFile(filepath.Join(dir, ".sccconfig"),
		[]byte("--no-cocomo\n--languages-file missing.json\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSCCDir(t, dir, noGlobalConfig)
	if err == nil {
		t.Errorf("expected failure for config referencing missing file, output:\n%s", out)
	}
	if !strings.Contains(out, "missing.json") {
		t.Errorf("error does not name the missing file, output:\n%s", out)
	}
}

// TestLanguagesFileClaimBeatsBuiltin is the user-facing promise behind the
// claim semantics: a custom language that declares an extension owned by a
// built-in counts those files as the custom language, with no --count-as and
// no dependence on the file's keywords.
func TestLanguagesFileClaimBeatsBuiltin(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Foo.java"), []byte("public class Foo { int x = 1; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kava := `{"Kava Language": {"line_comment": ["#!"], "extensions": ["java"], "escape": "\\"}}`
	if err := os.WriteFile(filepath.Join(dir, "kava.json"), []byte(kava), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSCCDir(t, dir, noGlobalConfig,
		"--no-cocomo", "--by-file", "--format", "csv", "--languages-file", "kava.json")
	if err != nil {
		t.Fatalf("scc failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Kava Language,Foo.java") {
		t.Errorf("claimed .java not counted as Kava Language, output:\n%s", out)
	}
}

// TestCountAsStillBeatsClaim locks the precedence: an explicit --count-as on
// the command line outranks a claim from a languages file.
func TestCountAsStillBeatsClaim(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Foo.java"), []byte("public class Foo { int x = 1; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kava := `{"Kava Language": {"line_comment": ["#!"], "extensions": ["java"], "escape": "\\"}}`
	if err := os.WriteFile(filepath.Join(dir, "kava.json"), []byte(kava), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSCCDir(t, dir, noGlobalConfig,
		"--no-cocomo", "--by-file", "--format", "csv",
		"--languages-file", "kava.json", "--count-as", "java:Java")
	if err != nil {
		t.Fatalf("scc failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Java,Foo.java") {
		t.Errorf("--count-as did not outrank the claim, output:\n%s", out)
	}
}

// TestCountAsBeatsFilenameClaim mirrors the review repro: a custom language
// claiming a whole filename must not outrank an explicit --count-as, because
// the filename table is consulted before the extension table.
func TestCountAsBeatsFilenameClaim(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "special.zig"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fname := `{"X": {"filenames": ["special.zig"], "line_comment": ["//"]}}`
	if err := os.WriteFile(filepath.Join(dir, "x.json"), []byte(fname), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSCCDir(t, dir, noGlobalConfig,
		"--no-cocomo", "--by-file", "--format", "csv",
		"--languages-file", "x.json", "--count-as", "special.zig:Zig")
	if err != nil {
		t.Fatalf("scc failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Zig,special.zig") {
		t.Errorf("--count-as did not outrank the filename claim, output:\n%s", out)
	}
}

// TestCountAsBeatsDotlessFilenameClaim is the end-to-end form: a dotless
// file goes down the shebang path unless the filename table answers, so a
// claimed dotless token plus --count-as must still count as the target.
func TestCountAsBeatsDotlessFilenameClaim(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "buildfile"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bl := `{"BL": {"filenames": ["buildfile"], "line_comment": ["//"]}}`
	if err := os.WriteFile(filepath.Join(dir, "bl.json"), []byte(bl), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSCCDir(t, dir, noGlobalConfig,
		"--no-cocomo", "--by-file", "--format", "csv",
		"--languages-file", "bl.json", "--count-as", "buildfile:Makefile")
	if err != nil {
		t.Fatalf("scc failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Makefile,buildfile") {
		t.Errorf("dotless claimed token not counted as Makefile, output:\n%s", out)
	}
}

// TestCountAsPatternWarnsOnCustomLanguageEndToEnd: a pattern rule that mints
// a category over a custom language's name must say so.
func TestCountAsPatternWarnsOnCustomLanguageEndToEnd(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.my"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := `{"M": {"extensions": ["my"], "line_comment": ["//"]}}`
	if err := os.WriteFile(filepath.Join(dir, "m.json"), []byte(m), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSCCDir(t, dir, noGlobalConfig,
		"--no-cocomo", "--format", "csv",
		"--languages-file", "m.json", "--count-as-pattern", "*.my:M:Python")
	if err != nil {
		t.Fatalf("scc failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "replaces the custom language") {
		t.Errorf("no warning about the pattern rule replacing M, output:\n%s", out)
	}
}

func TestNoLanguagesFileFlagNoBehaviourChange(t *testing.T) {
	// Without the flag, a .my file is unknown and must be counted exactly as
	// before: this test locks the default path against accidental change.
	dir := writeCustomLangDir(t, "mylang.json")

	out, err := runSCCDir(t, dir, noGlobalConfig, "--no-cocomo", "--format", "csv")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "MyLang") {
		t.Errorf("MyLang must not appear without --languages-file, output:\n%s", out)
	}
}
