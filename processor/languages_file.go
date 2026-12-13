// SPDX-License-Identifier: MIT

package processor

// Custom language definitions, issue #462. A user can supply their own
// languages JSON file (the same schema as the built-in languages.json) so new
// or adjusted languages can be counted without rebuilding scc. The flag is an
// ordinary CLI flag, so it works from .sccconfig, SCC_CONFIG_PATH and --config
// like every other option.

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
)

// LanguagesFile holds the raw repeatable --languages-file flag values. Each
// file is decoded into map[string]Language and merged over languageDatabase
// by LoadCustomLanguages, which Process calls before ProcessConstants.
var LanguagesFile []string

// customLanguageWarn is where collision and override warnings go. It is a
// variable so tests can capture it; the default is ungated stderr, matching
// the config warnings in the main package.
var customLanguageWarn io.Writer = os.Stderr

// customLanguagesLoaded stops the merge running twice. ProcessConstants can
// be invoked more than once (the MCP server calls it per tool call) and the
// user's file should be read, and warned about, exactly once per process.
var customLanguagesLoaded bool

// A custom language's extensions, filenames and shebangs are claims: a token
// a custom language declares belongs to it alone, taking the token over from
// any built-in language that also declared it. Detection then sees a single
// candidate and the answer does not depend on file content or map order.
// Without this a custom language on a shared extension would enter the
// keyword-counting contest with the built-in, and an outcome that turns on
// keywords the user never supplied is impossible to predict.
var (
	// customExtensionClaims maps an extension to the custom language that
	// claims it. ProcessConstants filters the extension table through it.
	customExtensionClaims = map[string]string{}
	// customFilenameClaims is the same for whole filenames.
	customFilenameClaims = map[string]string{}
	// customShebangClaims is the same per shebang token: the token is removed
	// from every other language's shebang list.
	customShebangClaims = map[string]string{}

	// customOverriddenNames records the languages a custom file replaced.
	// The handful of name-keyed special cases in the counting loop (COBOL,
	// RPG and the IBM i languages) must stand down for them, or the file
	// would count under rules the user never wrote.
	customOverriddenNames = map[string]bool{}
	// customLanguageNames records every language a custom file defined, so
	// that later features can warn when something else replaces one.
	customLanguageNames = map[string]bool{}
)

// LoadCustomLanguages reads and validates each file in paths, then merges the
// result into languageDatabase. A language name in a user file replaces the
// built-in entry of the same name; a new name is added. Later files override
// earlier ones.
//
// The merge is atomic: every file is parsed and validated before the table is
// touched, so a bad second file leaves the table exactly as it was rather
// than half-loaded. No paths is a no-op, which keeps the flag-absent case free
// of I/O and warnings.
func LoadCustomLanguages(paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	merged := map[string]Language{}
	for _, path := range paths {
		data, err := readCustomLanguagesFile(path)
		if err != nil {
			return err
		}
		maps.Copy(merged, data)
	}

	normaliseCustomTokens(merged)
	warnCustomLanguageOverrides(merged)
	claimCustomLanguageTokens(merged)

	// A language with a hand-written counter counts with the rules baked
	// into that scanner, not the table. If a custom file replaces such a
	// language, the specialised counter must stand down so the generic loop
	// counts with the user's rules instead.
	for name := range merged {
		delete(counterDispatch, name)
		customLanguageNames[name] = true
		if _, builtin := languageDatabase[name]; builtin {
			customOverriddenNames[name] = true
		}
	}

	maps.Copy(languageDatabase, merged)
	return nil
}

// normaliseCustomTokens lowercases the extensions and filenames of the custom
// entries. Detection lowercases its lookups (ExtensionToLanguage and
// FilenameToLanguage are matched against strings.ToLower of the name), and
// every built-in definition is already lowercase, so a custom "ZIG" would
// otherwise never match. Shebang tokens are matched case-sensitively and are
// left alone.
func normaliseCustomTokens(merged map[string]Language) {
	for name, lang := range merged {
		// Extensions are lowercased and stripped of any leading dot, which
		// getExtension never returns, and deduped: ["MY", "my"] is one
		// token, not a conflict with itself.
		seen := map[string]bool{}
		exts := lang.Extensions[:0]
		for _, ext := range lang.Extensions {
			ext = strings.TrimPrefix(strings.ToLower(ext), ".")
			if ext == "" || seen[ext] {
				continue
			}
			seen[ext] = true
			exts = append(exts, ext)
		}
		lang.Extensions = exts

		// Filenames are lowercased and deduped but keep their leading dot:
		// .bashrc and friends are real filenames.
		seenFiles := map[string]bool{}
		files := lang.FileNames[:0]
		for _, fname := range lang.FileNames {
			fname = strings.ToLower(fname)
			if fname == "" || seenFiles[fname] {
				continue
			}
			seenFiles[fname] = true
			files = append(files, fname)
		}
		lang.FileNames = files

		// The range variable is a copy; the normalised slices have to go back
		// into the map or nothing downstream sees them.
		merged[name] = lang
	}
}

// readCustomLanguagesFile decodes one file into its language map and validates
// it the way the build-time generator validates languages.json: strict field
// names, and every heuristic regex compiled up front.
func readCustomLanguagesFile(path string) (map[string]Language, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open custom languages file %q: %w", path, err)
	}
	defer func() {
		_ = file.Close()
	}()

	// Unknown fields are an error, not ignored: a misspelt key such as
	// "linecomment" would otherwise produce a language that silently counts
	// wrong, which is worse than refusing to load.
	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()

	data := map[string]Language{}
	if err := dec.Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to parse custom languages file %q: %w", path, err)
	}
	// Anything after the object is garbage, including a stray closing brace
	// that dec.More alone would not flag.
	var trailing json.RawMessage
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("custom languages file %q holds more than one JSON object", path)
	}

	for name, lang := range data {
		if err := validateCustomLanguage(name, path, lang); err != nil {
			return nil, err
		}
	}

	return data, nil
}

// validateCustomLanguage rejects definitions the counting loop would choke on
// or count silently wrong. Built-in definitions are curated; a user file is
// not, and a panic mid-scan is worse than a refusal at load time.
func validateCustomLanguage(name string, path string, lang Language) error {
	tokenFields := []struct {
		field string
		toks  []string
	}{
		{"line_comment", lang.LineComment},
		{"complexitychecks", lang.ComplexityChecks},
		{"complexitychecks_postfix", lang.ComplexityChecksPostfix},
		{"complexitychecks_postfix_excludes", lang.ComplexityChecksPostfixExcludes},
		{"keywords", lang.Keywords},
		{"extensions", lang.Extensions},
		{"filenames", lang.FileNames},
		{"shebangs", lang.SheBangs},
		{"codetokens", lang.CodeTokens},
	}
	for _, tf := range tokenFields {
		for _, tok := range tf.toks {
			if tok == "" {
				return fmt.Errorf("language %q in file %q has an empty %s token", name, path, tf.field)
			}
			// A newline inside a token steps over line boundaries in the
			// counting loop and silently loses lines. Quote ends are the one
			// exception: the built-in Zig ends a string on \n.
			if strings.ContainsAny(tok, "\n\r") {
				return fmt.Errorf("language %q in file %q has a %s token containing a newline", name, path, tf.field)
			}
		}
	}

	for i, pair := range lang.MultiLine {
		if len(pair) != 2 || pair[0] == "" || pair[1] == "" {
			return fmt.Errorf("language %q in file %q has an invalid multi_line entry %d: want a pair of non-empty strings", name, path, i)
		}
		if strings.ContainsAny(pair[0]+pair[1], "\n\r") {
			return fmt.Errorf("language %q in file %q has a multi_line entry %d containing a newline", name, path, i)
		}
	}

	for i, q := range lang.Quotes {
		if q.Start == "" || q.End == "" {
			return fmt.Errorf("language %q in file %q has an invalid quotes entry %d: start and end must both be non-empty", name, path, i)
		}
	}

	for _, h := range lang.Heuristics {
		if _, err := regexp.Compile(h.Pattern); err != nil {
			return fmt.Errorf("invalid heuristic regex %q for language %q in file %q: %w", h.Pattern, name, path, err)
		}
	}

	return nil
}

// warnCustomLanguageOverrides reports, to ungated stderr, when a custom entry
// replaces a built-in language of the same name. It is not fatal: redefining
// a built-in may be exactly what the user wants.
func warnCustomLanguageOverrides(merged map[string]Language) {
	for name := range merged {
		if _, builtin := languageDatabase[name]; builtin {
			fmt.Fprintf(customLanguageWarn, "warning: custom language %q overrides the built-in language of the same name\n", name)
		}
	}
}

// claimCustomLanguageTokens records which custom language owns each extension,
// filename and shebang token it declares, warning when a token is taken over
// from a built-in language or claimed by more than one custom language. The
// claims are consulted by ProcessConstants when the detection tables are
// built.
func claimCustomLanguageTokens(merged map[string]Language) {
	extClaimants := claimantsPerToken(merged, func(l Language) []string { return l.Extensions })
	fileClaimants := claimantsPerToken(merged, func(l Language) []string { return l.FileNames })
	shebangClaimants := claimantsPerToken(merged, func(l Language) []string { return l.SheBangs })

	claimTokens(customExtensionClaims, extClaimants, "extension", func(ext string) []string {
		return languagesUsingField(ext, "extensions")
	})
	claimTokens(customFilenameClaims, fileClaimants, "filename", func(fname string) []string {
		return languagesUsingField(fname, "filenames")
	})
	claimTokens(customShebangClaims, shebangClaimants, "shebang", func(token string) []string {
		return languagesUsingField(token, "shebangs")
	})
}

// claimantsPerToken groups the custom languages that declare each token.
func claimantsPerToken(merged map[string]Language, tokens func(Language) []string) map[string][]string {
	out := map[string][]string{}
	for name, lang := range merged {
		for _, token := range tokens(lang) {
			out[token] = append(out[token], name)
		}
	}
	return out
}

// claimTokens resolves each token's claimants to one winner and records it.
// The alphabetically first claimant wins so the outcome never depends on map
// or file order; built-ins that declared the same token lose it, and every
// takeover and every custom-vs-custom conflict is warned about.
func claimTokens(claims map[string]string, claimants map[string][]string, kind string, builtinOwners func(string) []string) {
	for token, names := range claimants {
		slices.Sort(names)
		winner := names[0]
		if len(names) > 1 {
			fmt.Fprintf(customLanguageWarn, "warning: %s %q is claimed by both %s; %q wins\n", kind, token, strings.Join(names, ", "), winner)
		}
		// The winner may itself be a built-in being redefined under its own
		// name; that is an override, not a takeover, so it is not its own
		// owner here.
		var owners []string
		for _, owner := range builtinOwners(token) {
			if owner != winner {
				owners = append(owners, owner)
			}
		}
		if len(owners) != 0 {
			fmt.Fprintf(customLanguageWarn, "warning: custom language %q takes over %s %q from %s\n", winner, kind, token, strings.Join(owners, ", "))
		}
		claims[token] = winner
	}
}

// languagesUsingField names the built-in languages that declare token in the
// given Language field, excluding the custom claimants already handled by the
// caller. It is a scan of the table rather than the detection index because
// ProcessConstants has not run yet when this fires. The field is selected by
// name so one helper covers extensions, filenames and shebangs.
func languagesUsingField(token string, field string) []string {
	var found []string
	for name, lang := range languageDatabase {
		var tokens []string
		switch field {
		case "extensions":
			tokens = lang.Extensions
		case "filenames":
			tokens = lang.FileNames
		case "shebangs":
			tokens = lang.SheBangs
		}
		if slices.Contains(tokens, token) {
			found = append(found, name)
		}
	}
	slices.Sort(found)
	return found
}
