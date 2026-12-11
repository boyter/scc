// SPDX-License-Identifier: MIT

package processor

// Tests for custom languages.json support (issue #462). Written first against
// the planned API LoadCustomLanguages; see PLAN-462-custom-languages.md.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// myLangJSON is the canonical custom language used across these tests: a tiny
// C-like language with // comments and a .my extension.
const myLangJSON = `{
  "MyLang": {
    "line_comment": ["//"],
    "complexitychecks": ["if"],
    "extensions": ["my"],
    "quotes": [{"start": "\"", "end": "\""}, {"start": "'", "end": "'"}],
    "keywords": ["func", "var"],
    "escape": "\\"
  }
}`

// myLangSource is counted by TestLoadCustomLanguagesCountsIt. The generic
// loop should see one comment line and four code lines.
const myLangSource = "// a comment\nfunc main() {\n    if x { y = 1 }\n}\ns = \"text\"\n"

// writeTempLanguagesFile writes content to a uniquely named file under a new
// temp directory and returns its path.
func writeTempLanguagesFile(t *testing.T, name string, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// captureWarnings swaps the warning writer for the duration of the test and
// returns a function that yields everything written so far.
func captureWarnings(t *testing.T) func() string {
	t.Helper()
	var sb strings.Builder
	previous := customLanguageWarn
	customLanguageWarn = &sb
	t.Cleanup(func() { customLanguageWarn = previous })
	return sb.String
}

// restoreEntry removes a language from the database and feature cache after
// the test, so tests never leak entries into each other or the suite.
func restoreEntry(t *testing.T, name string, had bool, previous Language) {
	t.Helper()
	t.Cleanup(func() {
		delete(LanguageFeatures, name)
		if had {
			languageDatabase[name] = previous
		} else {
			delete(languageDatabase, name)
		}
	})
}

// restoreClaims snapshots the claim tables so a test's claims never leak
// into another test or into the ProcessConstants-driven tests.
func restoreClaims(t *testing.T) {
	t.Helper()
	savedExt, savedFile, savedShebang := customExtensionClaims, customFilenameClaims, customShebangClaims
	t.Cleanup(func() {
		customExtensionClaims, customFilenameClaims, customShebangClaims = savedExt, savedFile, savedShebang
	})
}

func TestLoadCustomLanguagesAdds(t *testing.T) {
	path := writeTempLanguagesFile(t, "mylang.json", myLangJSON)

	if err := LoadCustomLanguages([]string{path}); err != nil {
		t.Fatalf("LoadCustomLanguages: %v", err)
	}

	had := false
	previous := Language{}
	restoreEntry(t, "MyLang", had, previous)

	lang, ok := languageDatabase["MyLang"]
	if !ok {
		t.Fatal("MyLang not present in languageDatabase after load")
	}
	if len(lang.LineComment) != 1 || lang.LineComment[0] != "//" {
		t.Errorf("LineComment = %v, want [//]", lang.LineComment)
	}
	if len(lang.Extensions) != 1 || lang.Extensions[0] != "my" {
		t.Errorf("Extensions = %v, want [my]", lang.Extensions)
	}
	if lang.Escape != "\\" {
		t.Errorf("Escape = %q, want backslash", lang.Escape)
	}
}

func TestLoadCustomLanguagesCountsIt(t *testing.T) {
	path := writeTempLanguagesFile(t, "mylang.json", myLangJSON)

	if err := LoadCustomLanguages([]string{path}); err != nil {
		t.Fatalf("LoadCustomLanguages: %v", err)
	}
	restoreEntry(t, "MyLang", false, Language{})

	// The feature cache must be built for the new language through the normal
	// lazy path, exactly as it is for a built-in.
	isLazy = true
	t.Cleanup(func() { isLazy = false })
	delete(LanguageFeatures, "MyLang")
	LoadLanguageFeature("MyLang")

	job := FileJob{Language: "MyLang"}
	job.SetContent(myLangSource)
	CountStats(&job)

	if job.Comment != 1 {
		t.Errorf("Comment = %d, want 1", job.Comment)
	}
	if job.Code != 4 {
		t.Errorf("Code = %d, want 4", job.Code)
	}
	if job.Blank != 0 {
		t.Errorf("Blank = %d, want 0", job.Blank)
	}
}

func TestLoadCustomLanguagesOverrides(t *testing.T) {
	captureWarnings(t)

	previous, had := languageDatabase["MyLang"]
	restoreEntry(t, "MyLang", had, previous)

	// First definition: no line comment at all.
	first := `{"MyLang": {"extensions": ["my"], "keywords": ["aaa"]}}`
	// Second definition wins: it has the // comment back.
	second := `{"MyLang": {"extensions": ["my"], "line_comment": ["//"]}}`

	p1 := writeTempLanguagesFile(t, "a.json", first)
	p2 := writeTempLanguagesFile(t, "b.json", second)

	if err := LoadCustomLanguages([]string{p1, p2}); err != nil {
		t.Fatalf("LoadCustomLanguages: %v", err)
	}

	lang, ok := languageDatabase["MyLang"]
	if !ok {
		t.Fatal("MyLang not present")
	}
	if len(lang.LineComment) != 1 || lang.LineComment[0] != "//" {
		t.Errorf("later file did not override earlier: LineComment = %v", lang.LineComment)
	}
}

func TestLoadCustomLanguagesUnknownField(t *testing.T) {
	// "linecomment" is a typo of "line_comment". It must be an error naming
	// the field, not a silently ignored key that yields a miscounting language.
	bad := `{"MyLang": {"linecomment": ["//"], "extensions": ["my"]}}`
	path := writeTempLanguagesFile(t, "bad.json", bad)

	err := LoadCustomLanguages([]string{path})
	if err == nil {
		t.Fatal("expected error for unknown field, got nil")
	}
	if !strings.Contains(err.Error(), "bad.json") || !strings.Contains(err.Error(), "linecomment") {
		t.Errorf("error %q does not name the file and field", err)
	}
	if _, ok := languageDatabase["MyLang"]; ok {
		t.Error("MyLang must not be merged when validation fails")
	}
}

func TestLoadCustomLanguagesBadRegex(t *testing.T) {
	bad := `{"MyLang": {"extensions": ["my"], "heuristics": [{"pattern": "[", "literals": ["x"]}]}}`
	path := writeTempLanguagesFile(t, "bad.json", bad)

	err := LoadCustomLanguages([]string{path})
	if err == nil {
		t.Fatal("expected error for invalid regex, got nil")
	}
	if !strings.Contains(err.Error(), "MyLang") {
		t.Errorf("error %q does not name the language", err)
	}
	if _, ok := languageDatabase["MyLang"]; ok {
		t.Error("MyLang must not be merged when validation fails")
	}
}

func TestLoadCustomLanguagesMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.json")

	err := LoadCustomLanguages([]string{missing})
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
	if !strings.Contains(err.Error(), "nope.json") {
		t.Errorf("error %q does not name the path", err)
	}
}

func TestLoadCustomLanguagesInvalidJSON(t *testing.T) {
	path := writeTempLanguagesFile(t, "broken.json", `{"MyLang": `)

	err := LoadCustomLanguages([]string{path})
	if err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}
	if !strings.Contains(err.Error(), "broken.json") {
		t.Errorf("error %q does not name the file", err)
	}
}

func TestLoadCustomLanguagesCollisionWarns(t *testing.T) {
	warnings := captureWarnings(t)
	restoreClaims(t)

	// .go belongs to the built-in Go language; a custom language claiming it
	// takes the extension over rather than entering the detection contest.
	conflicting := `{"MyLang": {"extensions": ["go"], "line_comment": ["//"]}}`
	path := writeTempLanguagesFile(t, "conflict.json", conflicting)
	restoreEntry(t, "MyLang", false, Language{})

	if err := LoadCustomLanguages([]string{path}); err != nil {
		t.Fatalf("LoadCustomLanguages: %v", err)
	}
	if _, ok := languageDatabase["MyLang"]; !ok {
		t.Fatal("MyLang not merged despite warning")
	}
	if !strings.Contains(warnings(), "takes over") || !strings.Contains(warnings(), "Go") {
		t.Errorf("expected takeover warning naming Go, got %q", warnings())
	}
}

// TestCustomExtensionClaimTakesOver is the behaviour change behind the
// warning: a claimed extension belongs to the custom language alone, with no
// keyword contest and no dependence on file content.
func TestCustomExtensionClaimTakesOver(t *testing.T) {
	captureWarnings(t)
	restoreClaims(t)

	conflicting := `{"MyLang": {"extensions": ["go"], "line_comment": ["//"]}}`
	path := writeTempLanguagesFile(t, "conflict.json", conflicting)
	restoreEntry(t, "MyLang", false, Language{})

	if err := LoadCustomLanguages([]string{path}); err != nil {
		t.Fatal(err)
	}

	ProcessConstants()
	t.Cleanup(func() {
		// Rebuild the tables without the custom entry so later tests see
		// the built-in state.
		delete(languageDatabase, "MyLang")
		ProcessConstants()
	})

	got := ExtensionToLanguage["go"]
	if len(got) != 1 || got[0] != "MyLang" {
		t.Errorf("ExtensionToLanguage[go] = %v, want [MyLang] alone", got)
	}
}

func TestCustomFilenameClaimTakesOver(t *testing.T) {
	captureWarnings(t)
	restoreClaims(t)

	// "gemfile" belongs to the built-in Gemfile language.
	conflicting := `{"MyLang": {"filenames": ["gemfile"], "line_comment": ["//"]}}`
	path := writeTempLanguagesFile(t, "conflict.json", conflicting)
	restoreEntry(t, "MyLang", false, Language{})

	if err := LoadCustomLanguages([]string{path}); err != nil {
		t.Fatal(err)
	}

	ProcessConstants()
	t.Cleanup(func() {
		delete(languageDatabase, "MyLang")
		ProcessConstants()
	})

	if got := FilenameToLanguage["gemfile"]; got != "MyLang" {
		t.Errorf("FilenameToLanguage[gemfile] = %q, want MyLang", got)
	}
}

func TestCustomShebangClaimTakesOver(t *testing.T) {
	captureWarnings(t)
	restoreClaims(t)

	// "ruby" is a built-in Ruby shebang token.
	conflicting := `{"MyLang": {"shebangs": ["ruby"], "line_comment": ["//"]}}`
	path := writeTempLanguagesFile(t, "conflict.json", conflicting)
	restoreEntry(t, "MyLang", false, Language{})

	if err := LoadCustomLanguages([]string{path}); err != nil {
		t.Fatal(err)
	}

	ProcessConstants()
	t.Cleanup(func() {
		delete(languageDatabase, "MyLang")
		ProcessConstants()
	})

	if ruby := ShebangLookup["Ruby"]; slices.Contains(ruby, "ruby") {
		t.Errorf("built-in Ruby kept shebang token claimed by MyLang: %v", ruby)
	}
	if mine := ShebangLookup["MyLang"]; !slices.Contains(mine, "ruby") {
		t.Errorf("MyLang did not take the shebang token: %v", mine)
	}
}

func TestCustomCustomClaimDeterministic(t *testing.T) {
	warnings := captureWarnings(t)
	restoreClaims(t)

	// Two custom languages claiming one extension: the alphabetically first
	// wins and the loss is warned about, so the outcome never depends on map
	// order.
	first := `{"ZedLang": {"extensions": ["go"], "line_comment": ["//"]}}`
	second := `{"AbeLang": {"extensions": ["go"], "line_comment": ["#"]}}`
	p1 := writeTempLanguagesFile(t, "a.json", first)
	p2 := writeTempLanguagesFile(t, "b.json", second)
	restoreEntry(t, "ZedLang", false, Language{})
	restoreEntry(t, "AbeLang", false, Language{})

	if err := LoadCustomLanguages([]string{p1, p2}); err != nil {
		t.Fatal(err)
	}

	ProcessConstants()
	t.Cleanup(func() {
		delete(languageDatabase, "ZedLang")
		delete(languageDatabase, "AbeLang")
		ProcessConstants()
	})

	got := ExtensionToLanguage["go"]
	if len(got) != 1 || got[0] != "AbeLang" {
		t.Errorf("ExtensionToLanguage[go] = %v, want [AbeLang] alone", got)
	}
	if !strings.Contains(warnings(), "AbeLang") || !strings.Contains(warnings(), "ZedLang") {
		t.Errorf("expected warning naming both claimants, got %q", warnings())
	}
}

func TestRedefineBuiltinIsNotATakeover(t *testing.T) {
	warnings := captureWarnings(t)
	restoreClaims(t)

	// Redefining a built-in under its own name replaces the entry; that is an
	// override, not a takeover, and must not warn as one.
	redefining := `{"Go": {"extensions": ["go"], "line_comment": ["#!custom"]}}`
	path := writeTempLanguagesFile(t, "redefine.json", redefining)

	previous, had := languageDatabase["Go"]
	restoreEntry(t, "Go", had, previous)

	if err := LoadCustomLanguages([]string{path}); err != nil {
		t.Fatal(err)
	}

	ProcessConstants()
	t.Cleanup(ProcessConstants)

	if w := warnings(); strings.Contains(w, "takes over") {
		t.Errorf("redefining a built-in must not warn as a takeover, got %q", w)
	}
	if !strings.Contains(warnings(), "overrides") {
		t.Errorf("expected the override warning, got %q", warnings())
	}
	got := ExtensionToLanguage["go"]
	if len(got) != 1 || got[0] != "Go" {
		t.Errorf("ExtensionToLanguage[go] = %v, want [Go] alone", got)
	}
}

func TestLoadCustomLanguagesOverrideBuiltinWarns(t *testing.T) {
	warnings := captureWarnings(t)

	previous, had := languageDatabase["Go"]
	restoreEntry(t, "Go", had, previous)

	overriding := `{"Go": {"extensions": ["go"], "line_comment": ["#!custom"]}}`
	path := writeTempLanguagesFile(t, "override.json", overriding)

	if err := LoadCustomLanguages([]string{path}); err != nil {
		t.Fatalf("LoadCustomLanguages: %v", err)
	}
	lang := languageDatabase["Go"]
	if len(lang.LineComment) != 1 || lang.LineComment[0] != "#!custom" {
		t.Errorf("built-in not overridden: LineComment = %v", lang.LineComment)
	}
	if !strings.Contains(warnings(), "Go") {
		t.Errorf("expected warning about overriding built-in 'Go', got %q", warnings())
	}
}

func TestLoadCustomLanguagesAtomic(t *testing.T) {
	// The second file is invalid, so the first file's entries must NOT be
	// merged: a partial load leaves the table in a state the user cannot see.
	good := writeTempLanguagesFile(t, "good.json", myLangJSON)
	bad := writeTempLanguagesFile(t, "bad.json", `{"OtherLang": {"linecomment": ["//"]}}`)
	restoreEntry(t, "MyLang", false, Language{})

	err := LoadCustomLanguages([]string{good, bad})
	if err == nil {
		t.Fatal("expected error from second file, got nil")
	}
	if _, ok := languageDatabase["MyLang"]; ok {
		t.Error("MyLang from the valid first file must not be merged when a later file fails")
	}
}

func TestLoadCustomLanguagesNoPaths(t *testing.T) {
	// The flag absent must be a no-op with no I/O and no warnings.
	if err := LoadCustomLanguages(nil); err != nil {
		t.Errorf("LoadCustomLanguages(nil): %v", err)
	}
	if err := LoadCustomLanguages([]string{}); err != nil {
		t.Errorf("LoadCustomLanguages(empty): %v", err)
	}
}

// roundTripGuard keeps the fixture honest: whatever we hand users must decode
// into the same Language struct the built-in table uses.
func TestMyLangFixtureDecodes(t *testing.T) {
	var data map[string]Language
	dec := json.NewDecoder(strings.NewReader(myLangJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&data); err != nil {
		t.Fatalf("fixture does not decode: %v", err)
	}
}
// --- Perf tripwires (PLAN-462 Phase 1) ---

// bigLanguagesJSON builds a file of n languages shaped like the real
// languages.json entries, to keep the load cost measurable.
func bigLanguagesJSON(n int) string {
	var sb strings.Builder
	sb.WriteString("{")
	for i := range n {
		if i != 0 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `"BigLang%d": {"line_comment": ["//"], "complexitychecks": ["if", "for", "while"], "extensions": ["bl%d"], "keywords": ["func", "var", "return"], "escape": "\\"}`, i, i)
	}
	sb.WriteString("}")
	return sb.String()
}

func BenchmarkLoadCustomLanguages100(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "big.json")
	if err := os.WriteFile(path, []byte(bigLanguagesJSON(100)), 0o644); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		// Undo each merge so the table does not grow across iterations.
		for j := range 100 {
			delete(languageDatabase, fmt.Sprintf("BigLang%d", j))
		}
		if err := LoadCustomLanguages([]string{path}); err != nil {
			b.Fatal(err)
		}
		_ = i
	}
}

func BenchmarkLoadCustomLanguagesNone(b *testing.B) {
	// The flag-absent path must cost nothing.
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := LoadCustomLanguages(nil); err != nil {
			b.Fatal(err)
		}
	}
}
