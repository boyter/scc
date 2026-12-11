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

	warnCustomLanguageConflicts(merged)
	maps.Copy(languageDatabase, merged)
	return nil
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
	if dec.More() {
		return nil, fmt.Errorf("custom languages file %q holds more than one JSON object", path)
	}

	for name, lang := range data {
		for _, h := range lang.Heuristics {
			if _, err := regexp.Compile(h.Pattern); err != nil {
				return nil, fmt.Errorf("invalid heuristic regex %q for language %q in file %q: %w", h.Pattern, name, path, err)
			}
		}
	}

	return data, nil
}

// warnCustomLanguageConflicts reports, to ungated stderr, when a custom entry
// overrides a built-in language or claims an extension or filename another
// language already uses. Neither is fatal: overriding may be exactly what the
// user wants, and a shared extension only makes detection order decide the
// winner.
func warnCustomLanguageConflicts(merged map[string]Language) {
	for name, lang := range merged {
		if _, builtin := languageDatabase[name]; builtin {
			fmt.Fprintf(customLanguageWarn, "warning: custom language %q overrides the built-in language of the same name\n", name)
		}
		for _, ext := range lang.Extensions {
			if others := languagesUsingExtension(ext, name); len(others) != 0 {
				fmt.Fprintf(customLanguageWarn, "warning: custom language %q uses extension %q also used by %s\n", name, ext, strings.Join(others, ", "))
			}
		}
		for _, fname := range lang.FileNames {
			if others := languagesUsingFilename(fname, name); len(others) != 0 {
				fmt.Fprintf(customLanguageWarn, "warning: custom language %q uses filename %q also used by %s\n", name, fname, strings.Join(others, ", "))
			}
		}
	}
}

// languagesUsingExtension names the languages already in the table that list
// ext, excluding excludeName. It is a scan of the table rather than the
// ExtensionToLanguage reverse index because ProcessConstants has not run yet
// when this fires.
func languagesUsingExtension(ext string, excludeName string) []string {
	var found []string
	for name, lang := range languageDatabase {
		if name == excludeName {
			continue
		}
		if slices.Contains(lang.Extensions, ext) {
			found = append(found, name)
		}
	}
	slices.Sort(found)
	return found
}

// languagesUsingFilename is languagesUsingExtension for the FileNames field.
func languagesUsingFilename(fname string, excludeName string) []string {
	var found []string
	for name, lang := range languageDatabase {
		if name == excludeName {
			continue
		}
		if slices.Contains(lang.FileNames, fname) {
			found = append(found, name)
		}
	}
	slices.Sort(found)
	return found
}