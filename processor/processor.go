// SPDX-License-Identifier: MIT

package processor

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/boyter/gocodewalker"
)

// Version indicates the version of the application
var Version = "4.2.0 (beta)"

// Flags set via the CLI which control how the output is displayed

// Files indicates if there should be file output or not when formatting
var Files = false

// Languages indicates if the command line should print out the supported languages
var Languages = false

// ListCounters indicates if the command line should print out the languages that
// have a scanner written for them rather than being counted by the generic loop.
// Sixteen names is unreadable in a flag help string, so the flag names the count
// and this prints the list.
var ListCounters = false

// Verbose enables verbose logging output
var Verbose = false

// Debug enables debug logging output
var Debug = false

// Trace enables trace logging output which is extremely verbose
var Trace = false

// Duplicates enables duplicate file detection
var Duplicates = false

// MinifiedGenerated enables minified/generated file detection
var MinifiedGenerated = false

// IgnoreMinifiedGenerate printing counts for minified/generated files
var IgnoreMinifiedGenerate = false

// MinifiedGeneratedLineByteLength number of bytes per average line to determine file is minified/generated
var MinifiedGeneratedLineByteLength = 255

// Minified enables minified file detection
var Minified = false

// IgnoreMinified ignore printing counts for minified files
var IgnoreMinified = false

// Generated enables generated file detection
var Generated = false

// GeneratedMarkers defines head markers for generated file detection
var GeneratedMarkers []string

// GeneratedDirs defines directory names for generated file detection
var GeneratedDirs []string

// IgnoreGenerated ignore printing counts for generated files
var IgnoreGenerated = false

// Complexity toggles complexity calculation
var Complexity = false

// Cognitive toggles cognitive (nesting-weighted) complexity calculation
var Cognitive = false

// Tests toggles counting how many of the lines of code belong to tests. A file
// is a test by where it lives and what it is called, see testRules, and a
// language that keeps its tests beside the code they test has them read out of
// the file, see inlineTestCounters.
var Tests = false

// TestPatterns are the --test-pattern values, each one more path that marks a
// file as a test on top of the ones scc knows about. A glob is matched against
// the name of the file and one with a trailing slash against the name of a
// directory above it. Setting any implies Tests.
var TestPatterns []string

// More enables wider output with more information in formatter
var More = false

// Cocomo toggles the COCOMO calculation
var Cocomo = false

// SLOCCountFormat prints a more SLOCCount like COCOMO calculation
var SLOCCountFormat = false

// CocomoProjectType allows the flipping between project types which impacts the calculation
var CocomoProjectType = "organic"

// Size toggles the Size calculation
var Size = false

// Draw horizontal borders between sections.
var HBorder = false

// SizeUnit determines what size calculation is used for megabytes
var SizeUnit = "si"

// Ci indicates if running inside a CI so to disable box drawing characters
var Ci = false

// GitIgnore disables .gitignore checks
var GitIgnore = false

// GitModuleIgnore disables .gitmodules checks
var GitModuleIgnore = false

// Ignore disables ignore file checks
var Ignore = false

// SccIgnore disables sccignore file checks
var SccIgnore = false

// CountIgnore should we count ignore files?
var CountIgnore = false

// CountUnsupported when set counts files scc does not recognise under an
// "Unknown" category, treating them as plain text. See issue #464.
var CountUnsupported = false

// IgnoreFiles are paths to additional ignore files supplied via --ignore-file.
// They are applied as a low priority base layer in the order supplied so a later
// file can override an earlier one, and any in-tree .gitignore/.ignore/.sccignore
// discovered while walking overrides all of them.
var IgnoreFiles = []string{}

// DisableCheckBinary toggles checking for binary files using NUL bytes
var DisableCheckBinary = false

// UlocMode toggles checking for binary files using NUL bytes
var UlocMode = false

// Percent toggles checking for binary files using NUL bytes
var Percent = false

// MaxMean sets the calculation of the max and mean line length
var MaxMean = false

// Dryness toggles checking for binary files using NUL bytes
var Dryness = false

// SortBy sets which column output in formatter should be sorted by
var SortBy = ""

// Exclude is a regular expression which is used to exclude files from being processed
var Exclude = []string{}

// CountAs is a rule for mapping known or new extensions to other rules
var CountAs = ""

// Format sets the output format of the formatter
var Format = ""

// FormatMulti is a rule for defining multiple output formats
var FormatMulti = ""

// SQLProject is used to store the name for the SQL insert formats but is optional
var SQLProject = ""

// RemapUnknown allows remapping of unknown files with a string to search the content for
var RemapUnknown = ""

// RemapAll allows remapping of all files with a string to search the content for
var RemapAll = ""

type remapRule struct {
	pattern  []byte
	language string
}

type remapConfig struct {
	all     []remapRule
	unknown []remapRule
}

type processorContext struct {
	remap remapConfig
	// summary, when set, tells the counting workers to fold their own results
	// into it instead of sending every file down the summary channel. Only the
	// default and wide summaries can use it; see summariseInWorkers.
	summary *sharedSummaryTotals
}

func parseRemapRules(value string) []remapRule {
	rules := []remapRule{}

	for s := range strings.SplitSeq(value, ",") {
		t := strings.Split(s, ":")
		if len(t) == 2 {
			rules = append(rules, remapRule{
				pattern:  []byte(t[0]),
				language: t[1],
			})
		}
	}

	return rules
}

func newRemapConfig(remapAll string, remapUnknown string) remapConfig {
	c := remapConfig{
		all:     parseRemapRules(remapAll),
		unknown: parseRemapRules(remapUnknown),
	}

	// Load the features for every language a rule can remap to. Remapping only
	// sets job.Language, and in lazy mode (which is every CLI run) nothing else
	// guarantees that language was ever loaded — CountStats would then find no
	// features and count the file as plain text, with no comments and no
	// complexity. Done once here at setup rather than in the remap functions
	// themselves, which run per file on the hot path.
	for _, rule := range c.all {
		LoadLanguageFeature(rule.language)
	}
	for _, rule := range c.unknown {
		LoadLanguageFeature(rule.language)
	}

	return c
}

// MatchEngine selects how a CountRule pattern is interpreted. Glob is the
// default; regex is opt-in via the re: prefix.
type MatchEngine int

const (
	// MatchGlob is the default. The pattern is a glob ('*' and '?') translated
	// to an anchored regex and matched as a full match against the path.
	MatchGlob MatchEngine = iota
	// MatchRegex treats the pattern as a raw (unanchored) RE2 regex. Opt in
	// with the re: prefix.
	MatchRegex
)

// CountRule is the typed, library-facing form of a --count-as-pattern rule.
// It matches files by their path and relabels them to a new named category
// whose counting rules are cloned from an existing base language.
type CountRule struct {
	Engine       MatchEngine // MatchGlob (the default) or MatchRegex
	Pattern      string      // glob or regex source
	Name         string      // new category display name
	BaseLanguage string      // existing language whose counting rules are cloned
}

// CountRules is the typed input set either directly by library users or by the
// CLI after parsing CountAsPattern. Setup happens in setupCountRules.
var CountRules []CountRule

// CountAsPattern holds the raw repeatable --count-as-pattern flag values. Each
// is parsed into a CountRule at setup. Library users may set CountRules directly.
var CountAsPattern []string

// compiledCountRule is the runtime form scanned by newFileJob
type compiledCountRule struct {
	re   *regexp.Regexp
	name string
}

var compiledCountRules []compiledCountRule

// CurrencySymbol allows setting the currency symbol for cocomo project cost estimation
var CurrencySymbol = ""

// FileOutput sets the file that output should be written to
var FileOutput = ""

// PathDenyList sets the paths that should be skipped
var PathDenyList = []string{}

// FileListQueueSize sets the capacity in batches of both the walker and reader queues.
var FileListQueueSize = runtime.NumCPU()

// FileProcessJobWorkers is the number of workers that process the file collecting stats
var FileProcessJobWorkers = runtime.NumCPU() * 4

// FileListJobWorkers is the number of workers that turn a path the walker found
// into a FileJob, which is a stat and a language lookup each
var FileListJobWorkers = runtime.NumCPU()

// FileSummaryJobQueueSize is the queue used to hold processed file statistics before formatting
var FileSummaryJobQueueSize = runtime.NumCPU()

// DirectoryWalkerJobWorkers is the number of workers which will walk the directory tree
var DirectoryWalkerJobWorkers = 8

// AllowListExtensions is a list of extensions which are allowed to be processed
var AllowListExtensions = []string{}

// ExcludeListExtensions is a list of extensions which should be ignored
var ExcludeListExtensions = []string{}

// ExcludeFilename is a list of filenames which should be ignored
var ExcludeFilename = []string{}

// AverageWage is the average wage in dollars used for the COCOMO cost estimate
var AverageWage int64 = 56286

// Overhead is the overhead multiplier for corporate overhead (facilities, equipment, accounting, etc.)
var Overhead float64 = 2.4

// EAF is the effort adjustment factor derived from the cost drivers, i.e. 1.0 if rated nominal
var EAF float64 = 1.0

// Locomo toggles the LOCOMO (LLM Output COst MOdel) calculation
var Locomo = false

// CostComparison enables both COCOMO and LOCOMO output for side-by-side comparison
var CostComparison = false

// LocomoPresetName is the LLM model preset for pricing and throughput defaults
var LocomoPresetName = "medium"

// LocomoInputPrice is the cost per 1M input tokens (overrides preset)
var LocomoInputPrice float64
var LocomoInputPriceSet = false

// LocomoOutputPrice is the cost per 1M output tokens (overrides preset)
var LocomoOutputPrice float64
var LocomoOutputPriceSet = false

// LocomoTPS is the output tokens per second (overrides preset)
var LocomoTPS float64
var LocomoTPSSet = false

// LocomoReviewMinutesPerLine is the human review time per line of code in minutes
var LocomoReviewMinutesPerLine float64 = 0.01

// LocomoConfig is the power-user config string "tokensPerLine,baseInputPerLine,complexityWeight,iterations,iterationWeight"
var LocomoConfig = ""

// LocomoTokensPerLine is the average number of output tokens per line of code
var LocomoTokensPerLine float64 = 10

// LocomoBaseInputPerLine is the base number of input tokens per output line
var LocomoBaseInputPerLine float64 = 20

// LocomoComplexityWeight is the scaling weight applied to sqrt(complexity density) for input tokens
var LocomoComplexityWeight float64 = 5

// LocomoIterations is the base number of iteration/retry attempts
var LocomoIterations float64 = 1.5

// LocomoIterationWeight is the scaling weight for complexity-driven retries
var LocomoIterationWeight float64 = 2

// LocomoCyclesOverride is the user-supplied iteration factor override (--locomo-cycles)
var LocomoCyclesOverride float64

// LocomoCyclesSet indicates whether --locomo-cycles was explicitly set
var LocomoCyclesSet = false

// GcFileCount is the number of files to process before turning the GC back on
var GcFileCount = 10000
var gcPercent = -1
var isLazy = false

// IgnoreHeaderComments omits comment-only lines before the first code line from line and comment totals.
var IgnoreHeaderComments bool

// NoLarge if set true will ignore files over a certain number of lines or bytes
var NoLarge = false

// IncludeSymLinks if set true will count symlink files
var IncludeSymLinks = false

// LargeLineCount number of lines before being counted as a large file based on https://github.com/pinpt/ripsrc/blob/master/ripsrc/fileinfo/fileinfo.go#L44
var LargeLineCount int64 = 40000

// LargeByteCount number of bytes before being counted as a large file based on https://github.com/pinpt/ripsrc/blob/master/ripsrc/fileinfo/fileinfo.go#L44
var LargeByteCount int64 = 1000000

// Hotspots toggles the hotspots git-history report
var Hotspots = false

// Coupling toggles the change-coupling git-history report (file pairs that
// change together)
var Coupling = false

// CouplingFor, when non-empty, switches the coupling report to the
// file-oriented "blast radius" view for the given path: what tends to change
// when that file changes.
var CouplingFor = ""

// CouplingWeighted ranks coupling by degree × the pair's (smaller) file
// complexity instead of raw co-change, so pairs of genuinely complex files
// outrank generated/data-file churn. Implies Coupling. Honours the Cognitive
// global for its complexity source, matching --hotspots.
var CouplingWeighted = false

// ByAuthor toggles the author-rollup git-history report
var ByAuthor = false

// Timeline selects an over-time view. With ByAuthor, runs the author
// timeline report (plan 04); alone, runs the languages-over-time report
// (plan 05). With Hotspots set, the combination errors out.
var Timeline = false

// HistoryBuckets is the time-bucket resolution for the timeline reports.
// Wired to --buckets in main.go; default 60.
var HistoryBuckets = 60

// FoldAuthors enables the name+domain identity folding fallback applied
// after the mailmap. Toggled off via --no-fold-authors.
var FoldAuthors = true

// ExpandGlobs enables glob expansion on the values of [DirFilePaths].
var ExpandGlobs = false

// DirFilePaths is not set via flags but by arguments following the flags for file or directory to process
var DirFilePaths = []string{}

// ExtensionToLanguage is loaded from the JSON that is in constants.go
var ExtensionToLanguage = map[string][]string{}

// ShebangLookup loaded from the JSON in constants.go contains shebang lookups
var ShebangLookup = map[string][]string{}

// FilenameToLanguage similar to ExtensionToLanguage loaded from the JSON in constants.go
var FilenameToLanguage = map[string]string{}

// LanguageFeatures contains the processed languages from processLanguageFeature
var LanguageFeatures = map[string]LanguageFeature{}

// LanguageFeaturesMutex is the shared mutex used to control getting and setting of language features
// used rather than sync.Map because it turned out to be marginally faster
var LanguageFeaturesMutex = sync.Mutex{}

// Start time in milli seconds in case we want the total time
var startTimeMilli = makeTimestampMilli()

// ConfigureGc needs to be set outside of ProcessConstants because it should only be enabled in command line
// mode https://github.com/boyter/scc/issues/32
func ConfigureGc() {
	gcPercent = debug.SetGCPercent(gcPercent)
}

// EnableGc restores the garbage collector to the percentage captured by ConfigureGc.
func EnableGc() {
	if gcPercent != -1 {
		debug.SetGCPercent(gcPercent)
	}
}

// ConfigureLazy is a simple setter used to turn on lazy loading used only by command line
func ConfigureLazy(lazy bool) {
	isLazy = lazy
}

// loadCustomLanguagesOnce merges any --languages-file definitions into the
// table exactly once per process, whether the run arrives through Process or
// through ProcessConstants alone. The MCP server does not reach this with
// flag values (it starts before argument parsing, so LanguagesFile stays
// nil), but library callers that set processor.LanguagesFile directly do.
// With the flag absent this is a single length check.
func loadCustomLanguagesOnce() {
	if len(LanguagesFile) == 0 || customLanguagesLoaded {
		return
	}
	customLanguagesLoaded = true
	if err := LoadCustomLanguages(LanguagesFile); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// ProcessConstants is responsible for setting up the language features based on the JSON file that is stored in constants
// Needs to be called at least once in order for anything to actually happen
func ProcessConstants() {
	loadCustomLanguagesOnce()

	startTime := makeTimestampNano()

	// Reset the reverse-lookup maps so ProcessConstants is idempotent. The
	// ExtensionToLanguage entries are built with append, so without clearing
	// first a repeated call (the long-lived MCP server invokes ProcessConstants
	// once per tool call) would accumulate duplicate languages for every
	// extension. scc was historically a one-shot CLI where this ran exactly
	// once, so it never surfaced until server mode.
	clear(ExtensionToLanguage)
	clear(FilenameToLanguage)
	clear(ShebangLookup)

	for name, value := range languageDatabase {
		for _, ext := range value.Extensions {
			// A custom language's claim owns the token alone; built-ins that
			// also declared it drop out so detection has a single candidate.
			if winner, claimed := customExtensionClaims[ext]; claimed && winner != name {
				continue
			}
			ExtensionToLanguage[ext] = append(ExtensionToLanguage[ext], name)
		}

		for _, fname := range value.FileNames {
			if winner, claimed := customFilenameClaims[fname]; claimed && winner != name {
				continue
			}
			FilenameToLanguage[fname] = name
		}

		if len(value.SheBangs) != 0 {
			shebangs := value.SheBangs
			if len(customShebangClaims) != 0 {
				shebangs = make([]string, 0, len(value.SheBangs))
				for _, s := range value.SheBangs {
					if winner, claimed := customShebangClaims[s]; claimed && winner != name {
						continue
					}
					shebangs = append(shebangs, s)
				}
			}
			if len(shebangs) != 0 {
				ShebangLookup[name] = shebangs
			}
		}
	}

	// If we have anything in CountAs set it up now
	if len(CountAs) != 0 {
		setupCountAs()
	}

	printTraceF("nanoseconds build extension to language: %d", makeTimestampNano()-startTime)

	// Set up any path pattern count rules, minting new categories backed by a
	// base language. The function clones the base language and builds its
	// features so counting works in both lazy and non-lazy modes.
	if len(CountAsPattern) != 0 || len(CountRules) != 0 {
		setupCountRules()
	}

	// After the count rules, because a category one of them mints is a copy
	// of its base language and so inherits what that language calls a test.
	// Not behind the flag: a caller of CountStats may turn Tests on after
	// this has run, and one pass over the table costs nothing to speak of.
	setupTestRules()

	// Configure COCOMO setting. projectType is keyed by the canonical
	// lowercase name, so when the selection matches a built-in type we must
	// normalize CocomoProjectType to that lowercase key — otherwise the
	// membership check below passes for "Organic" while the real lookups in
	// EstimateEffort/EstimateScheduleMonths index projectType["Organic"], hit
	// a nil slice and panic. See `scc --cocomo-project-type Organic`.
	if _, ok := projectType[strings.ToLower(CocomoProjectType)]; ok {
		CocomoProjectType = strings.ToLower(CocomoProjectType)
	} else {
		// let's see if we can turn it into a custom one
		spl := strings.Split(CocomoProjectType, ",")
		val := []float64{}
		if len(spl) == 5 {
			// let's try to convert to float if we can
			for i := 1; i < 5; i++ {
				f, err := strconv.ParseFloat(spl[i], 64)
				if err == nil {
					val = append(val, f)
				}
			}
		}

		if len(val) == 4 {
			projectType[CocomoProjectType] = val
		} else {
			// if nothing matches fall back to organic
			CocomoProjectType = "organic"
		}
	}

	// If lazy is set then we want to load in the features as we find them not in one go
	// however otherwise being used as a library so just load them all in
	if !isLazy {
		startTime = makeTimestampMilli()
		for name, value := range languageDatabase {
			processLanguageFeature(name, value)
		}

		printTraceF("milliseconds build language features: %d", makeTimestampMilli()-startTime)
	} else {
		printTrace("configured to lazy load language features")
	}

	// Fix for https://github.com/boyter/scc/issues/250
	// Normalise the paths so that "./vendor" or "level1//level2" match the
	// directory the same way "vendor" and "level1/level2" do. Git history
	// reports compare these entries against slash separated paths, so keep
	// the result slash separated on Windows too.
	fixedPath := make([]string, 0, len(PathDenyList))
	for _, entry := range PathDenyList {
		if entry != "" {
			entry = path.Clean(filepath.ToSlash(entry))
		}
		fixedPath = append(fixedPath, entry)
	}
	PathDenyList = fixedPath

	if len(GeneratedDirs) != 0 {
		GeneratedDirs = normalizeGeneratedDirs(GeneratedDirs)
	}
}

// Configure and setup any count-as params the use has supplied
func setupCountAs() {
	for s := range strings.SplitSeq(CountAs, ",") {
		t := strings.Split(s, ":")
		if len(t) != 2 {
			printError(fmt.Sprintf("ignoring malformed count-as rule %q: expected format <from>:<to>", s))
			continue
		}

		// There are two cases here.
		// first is they provide the name e.g. "Cargo Lock"
		// second is that the user supplies the extension EG wsdl
		// we should support BOTH cases
		// always remember we only need to validate t[1] as that's the one
		// that tells us where we are trying to map
		target, ok := resolveBaseLanguage(t[1])
		if ok {
			ExtensionToLanguage[strings.ToLower(t[0])] = []string{target}
			// A languages-file claim on this exact token would otherwise win:
			// the filename table is consulted before the extension table, and
			// a dotless file goes down the shebang path unless the filename
			// table answers first. So an explicit --count-as writes the target
			// into the filename table over the claim, not merely clears it.
			if winner, claimed := customFilenameClaims[strings.ToLower(t[0])]; claimed && FilenameToLanguage[strings.ToLower(t[0])] == winner {
				FilenameToLanguage[strings.ToLower(t[0])] = target
			}
			printDebugF("set to count extension: %s as language %s", t[0], target)
			continue
		}

		// The target t[1] matched neither a known language name nor a known
		// extension, so no mapping was registered. Warn rather than silently
		// ignoring the rule, since count-as cannot mint new categories yet.
		printError(fmt.Sprintf("ignoring count-as rule %q: target %q is not a known language or extension", s, t[1]))
	}
}

// resolveBaseLanguage resolves a user supplied target to a canonical language
// name. It first tries to match a language name (most reliable as names are
// unique) and falls back to matching a known extension. Returns the canonical
// language name and whether it was resolved.
func resolveBaseLanguage(target string) (string, bool) {
	// An exact name match wins outright; only then is the comparison folded.
	if _, ok := languageDatabase[target]; ok {
		return target, true
	}

	// Folded matches are settled alphabetically so the answer never depends
	// on map order: a custom file defining "java" alongside the built-in
	// "Java" would otherwise make resolveBaseLanguage("JAVA") flip between
	// runs. Matching by language name is the most reliable as the name is
	// unique.
	var folded string
	for name := range languageDatabase {
		if strings.EqualFold(name, target) && (folded == "" || name < folded) {
			folded = name
		}
	}
	if folded != "" {
		return folded, true
	}

	// Fall back to extension match, note this is less reliable as some
	// languages share extensions. The candidate slice is built in map order,
	// so taking the first entry made --count-as on a shared extension flip
	// between runs; the alphabetically first is order-independent.
	langs, ok := ExtensionToLanguage[strings.ToLower(target)]
	if ok && len(langs) != 0 {
		return pickFirstLanguage(langs), true
	}

	return "", false
}

// pickFirstLanguage returns the alphabetically first of the candidates, so a
// choice made from a map-ordered slice is the same however the map happened
// to be laid out.
func pickFirstLanguage(langs []string) string {
	best := ""
	for _, lang := range langs {
		if best == "" || lang < best {
			best = lang
		}
	}
	return best
}

// parseCountAsPattern parses a single --count-as-pattern rule of the form
// [engine:]pattern:name:baselang into a CountRule.
//
// The engine prefix is optional and the pattern is treated as a GLOB BY
// DEFAULT; prefix with re: to opt into a regex (or glob: to be explicit). We
// keep glob and regex as distinct modes rather than inferring, because the same
// string is valid in both engines with different meaning (e.g. "foo.rb" matches
// only foo.rb as a glob but also fooXrb as a regex), so guessing would silently
// match the wrong files.
//
// Because regex patterns and paths legitimately contain ':', name and baselang
// are peeled from the right and the pattern is whatever remains in between.
func parseCountAsPattern(s string) (CountRule, error) {
	engine := MatchGlob
	rest := s

	switch {
	case strings.HasPrefix(rest, "re:"):
		engine = MatchRegex
		rest = rest[len("re:"):]
	case strings.HasPrefix(rest, "glob:"):
		engine = MatchGlob
		rest = rest[len("glob:"):]
	}

	// baselang = after the last ':', name = between the 2nd-last and last ':'
	lastColon := strings.LastIndex(rest, ":")
	if lastColon == -1 {
		return CountRule{}, fmt.Errorf("expected format [engine:]pattern:name:baselang")
	}
	baseLanguage := rest[lastColon+1:]

	nameColon := strings.LastIndex(rest[:lastColon], ":")
	if nameColon == -1 {
		return CountRule{}, fmt.Errorf("expected format [engine:]pattern:name:baselang")
	}
	name := rest[nameColon+1 : lastColon]
	pattern := rest[:nameColon]

	if pattern == "" || name == "" || baseLanguage == "" {
		return CountRule{}, fmt.Errorf("pattern, name and baselang must all be non-empty")
	}

	return CountRule{Engine: engine, Pattern: pattern, Name: name, BaseLanguage: baseLanguage}, nil
}

// globToRegex converts a simple glob into an anchored regex. Glob is the
// default --count-as-pattern engine. Only '*' (any run of characters) and '?'
// (single character) are special, everything else is matched literally. The
// result is anchored as a full match.
func globToRegex(glob string) string {
	var b strings.Builder
	b.WriteByte('^')
	for _, r := range glob {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteByte('.')
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteByte('$')
	return b.String()
}

// setupCountRules parses CountAsPattern into CountRules, compiles each rule and
// registers a cloned language under its new name so counting works. Invalid
// rules are reported to stderr and skipped, consistent with --count-as.
func setupCountRules() {
	for _, s := range CountAsPattern {
		rule, err := parseCountAsPattern(s)
		if err != nil {
			printError(fmt.Sprintf("ignoring malformed count-as-pattern rule %q: %s", s, err))
			continue
		}
		CountRules = append(CountRules, rule)
	}

	for _, rule := range CountRules {
		base, ok := resolveBaseLanguage(rule.BaseLanguage)
		if !ok {
			printError(fmt.Sprintf("ignoring count-as-pattern rule for %q: base language %q is not a known language or extension", rule.Name, rule.BaseLanguage))
			continue
		}

		source := rule.Pattern
		if rule.Engine == MatchGlob {
			source = globToRegex(rule.Pattern)
		}

		re, err := regexp.Compile(source)
		if err != nil {
			printError(fmt.Sprintf("ignoring count-as-pattern rule for %q: invalid pattern %q: %s", rule.Name, rule.Pattern, err))
			continue
		}

		// Clone the base language under the new name so it has counting rules,
		// clearing the matchers so the minted category never participates in
		// normal extension/filename/shebang detection.
		cloned := languageDatabase[base]
		cloned.Extensions = nil
		cloned.FileNames = nil
		cloned.SheBangs = nil
		if customLanguageNames[rule.Name] {
			fmt.Fprintf(customLanguageWarn, "warning: --count-as-pattern rule %q replaces the custom language %q\n", rule.Pattern, rule.Name)
		}
		languageDatabase[rule.Name] = cloned

		// Populate features now in non-lazy mode, otherwise LoadLanguageFeature
		// will build them on first use since the name is in languageDatabase.
		if !isLazy {
			processLanguageFeature(rule.Name, cloned)
		}

		compiledCountRules = append(compiledCountRules, compiledCountRule{re: re, name: rule.Name})
		printDebugF("set to count path matching %q as new language %s based on %s", rule.Pattern, rule.Name, base)
	}
}

// LoadLanguageFeature will load a single feature as requested given the name
func LoadLanguageFeature(loadName string) {
	if !isLazy {
		return
	}

	// Check if already loaded and if so return because we don't need to do it again
	LanguageFeaturesMutex.Lock()
	_, ok := LanguageFeatures[loadName]
	LanguageFeaturesMutex.Unlock()
	if ok {
		return
	}

	// A plain map lookup, not a range-with-break: ranging leaves value set to
	// whatever the iteration happened to land on last when loadName is absent,
	// which would register some arbitrary language's comment and complexity
	// rules under this name. An unknown name has no features to build, so a
	// miss must be a no-op — CountStats then treats the file as plain text.
	value, ok := languageDatabase[loadName]
	if !ok {
		return
	}

	startTime := makeTimestampNano()
	processLanguageFeature(loadName, value)
	printTraceF("nanoseconds to build language %s features: %d", loadName, makeTimestampNano()-startTime)
}

// caseSpellings returns the tokens as written, and for a language that reads
// its keywords in any case, every other spelling of them too. Batch and ASP
// open a comment with REM, and mean it however it is typed.
//
// Expanding here rather than folding case at match time keeps the counting loop
// exactly as it is: it walks a trie of bytes and knows nothing about letters. A
// token of n letters becomes 2^n entries, so the expansion is refused past a
// length that would be silly, which no comment token comes near.
func caseSpellings(tokens []string, caseInsensitive bool) []string {
	if !caseInsensitive {
		return tokens
	}

	const maxLetters = 8

	spellings := make([]string, 0, len(tokens))
	for _, token := range tokens {
		letters := 0
		for i := 0; i < len(token); i++ {
			if token[i] != asciiLower(token[i]) || token[i] != asciiUpper(token[i]) {
				letters++
			}
		}

		if letters == 0 || letters > maxLetters {
			spellings = append(spellings, token)
			continue
		}

		variants := []string{""}
		for i := 0; i < len(token); i++ {
			lower, upper := asciiLower(token[i]), asciiUpper(token[i])
			next := make([]string, 0, len(variants)*2)
			for _, prefix := range variants {
				next = append(next, prefix+string(lower))
				if upper != lower {
					next = append(next, prefix+string(upper))
				}
			}
			variants = next
		}
		spellings = append(spellings, variants...)
	}

	return spellings
}

func asciiLower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 'a' - 'A'
	}

	return b
}

func asciiUpper(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - 'a' + 'A'
	}

	return b
}

func processLanguageFeature(name string, value Language) {
	complexityTrie := &Trie{}
	slCommentTrie := &Trie{}
	mlCommentTrie := &Trie{}
	stringTrie := &Trie{}
	tokenTrie := &Trie{}
	keywordBytes := make([][]byte, 0, len(value.Keywords))
	postfixExcludes := make([][]byte, 0, len(value.ComplexityChecksPostfixExcludes))

	complexityMask := byte(0)
	singleLineCommentMask := byte(0)
	multiLineCommentMask := byte(0)
	stringMask := byte(0)
	processMask := byte(0)

	for _, v := range caseSpellings(value.ComplexityChecks, value.CaseInsensitive) {
		complexityMask |= v[0]
		complexityTrie.Insert(TComplexity, []byte(v))
		if !Complexity {
			tokenTrie.Insert(TComplexity, []byte(v))
		}
	}
	if !Complexity {
		processMask |= complexityMask
	}

	for _, v := range value.ComplexityChecksPostfix {
		if !Complexity {
			tokenTrie.Insert(TComplexityPostfix, []byte(v))
			processMask |= v[0]
		}
	}

	for _, v := range value.ComplexityChecksPostfixExcludes {
		postfixExcludes = append(postfixExcludes, []byte(v))
	}

	for _, v := range caseSpellings(value.LineComment, value.CaseInsensitive) {
		singleLineCommentMask |= v[0]
		slCommentTrie.Insert(TSlcomment, []byte(v))
		tokenTrie.Insert(TSlcomment, []byte(v))
	}
	processMask |= singleLineCommentMask

	for _, v := range value.MultiLine {
		multiLineCommentMask |= v[0][0]
		mlCommentTrie.InsertClose(TMlcomment, []byte(v[0]), []byte(v[1]))
		tokenTrie.InsertClose(TMlcomment, []byte(v[0]), []byte(v[1]))
	}
	processMask |= multiLineCommentMask

	for _, v := range value.Quotes {
		stringMask |= v.Start[0]
		stringTrie.InsertClose(TString, []byte(v.Start), []byte(v.End))
		tokenTrie.InsertClose(TString, []byte(v.Start), []byte(v.End))
	}
	processMask |= stringMask

	for _, v := range value.CodeTokens {
		tokenTrie.Insert(TCode, []byte(v))
		processMask |= v[0]
	}

	if value.Heredoc {
		tokenTrie.Insert(THeredoc, []byte(heredocOpener))
		processMask |= heredocOpener[0]
	}

	for _, v := range value.Keywords {
		keywordBytes = append(keywordBytes, []byte(v))
	}

	// Compile any regex heuristics used to disambiguate shared extensions such
	// as .h between C / C++ / Objective-C. The patterns are validated at
	// generation time (scripts/include.go) so MustCompile is safe here, but we
	// guard with Compile anyway to honour the no-panics policy. Each pattern's
	// necessary literals are pre-converted to bytes so guessByHeuristics can
	// cheaply skip running the regex when none of them appear in the content.
	heuristics := make([]CompiledHeuristic, 0, len(value.Heuristics))
	for _, v := range value.Heuristics {
		re, err := regexp.Compile(v.Pattern)
		if err != nil {
			printWarnF("failed to compile heuristic %q for language %s: %v", v.Pattern, name, err)
			continue
		}
		literals := make([][]byte, 0, len(v.Literals))
		for _, l := range v.Literals {
			literals = append(literals, []byte(l))
		}
		heuristics = append(heuristics, CompiledHeuristic{Re: re, Literals: literals, Anchored: v.Anchored})
	}

	// A line comment spelled as a word ends where the word does, which costs a
	// check on every token that matches. Almost no language has one, so work out
	// here whether this one does and let the hot loop skip the check entirely.
	escape := byte('\\')
	if len(value.Escape) != 0 {
		escape = value.Escape[0]
	}

	// The exact set of bytes the counting loop has to stop on, which is every
	// byte that opens a token plus the newline and the nul. Built here once so
	// the loop pays a single load and branch per byte instead of a mask test
	// that nearly always passes followed by a failed trie walk.
	tokenFirst := newTokenFirst()
	for i := range tokenTrie.Table {
		if tokenTrie.Table[i] != nil {
			tokenFirst[i] = true
		}
	}

	wordComments := false
	for _, token := range value.LineComment {
		if len(token) > 1 && isIdentifierContinue(token[len(token)-1]) {
			wordComments = true
			break
		}
	}

	LanguageFeaturesMutex.Lock()
	LanguageFeatures[name] = LanguageFeature{
		Complexity:            complexityTrie,
		MultiLineComments:     mlCommentTrie,
		MultiLine:             value.MultiLine,
		SingleLineComments:    slCommentTrie,
		LineComment:           value.LineComment,
		Strings:               stringTrie,
		Tokens:                tokenTrie,
		Nested:                value.NestedMultiLine,
		LineSplice:            value.LineSplice,
		WordComments:          wordComments,
		CommentIsWord:         value.CommentIsWord,
		Escape:                escape,
		DoubledQuote:          value.DoubledQuote,
		CloserEscapes:         []byte(value.CloserEscapes),
		PostfixExcludes:       postfixExcludes,
		ComplexityCheckMask:   complexityMask,
		MultiLineCommentMask:  multiLineCommentMask,
		SingleLineCommentMask: singleLineCommentMask,
		StringCheckMask:       stringMask,
		ProcessMask:           processMask,
		TokenFirst:            tokenFirst,
		Keywords:              value.Keywords,
		KeywordBytes:          keywordBytes,
		Heuristics:            heuristics,
		Quotes:                value.Quotes,
	}
	LanguageFeaturesMutex.Unlock()
}

func processFlags() {
	// If wide/more mode is enabled we want the complexity calculation
	// to happen regardless as that is the only purpose of the flag
	if More && Complexity {
		Complexity = false
	}

	// If ignore minified/generated is on ensure we turn on the code to calculate that
	if IgnoreMinifiedGenerate {
		MinifiedGenerated = true
		IgnoreMinified = true
		IgnoreGenerated = true
	}

	if MinifiedGenerated {
		Minified = true
		Generated = true
	}

	if IgnoreMinified {
		Minified = true
	}

	if IgnoreGenerated {
		Generated = true
	}

	if len(GeneratedDirs) > 0 {
		Generated = true
	}

	if Dryness {
		UlocMode = true
	}

	if len(TestPatterns) > 0 {
		Tests = true
	}

	// The counters answer for their language by default. --no-per-language-counters
	// puts every file back through the generic loop, which is the oracle they are
	// written against and tested against.
	if GenericCounterOnly {
		SpecialisedCounters = false
	}

	printDebugF("Path Deny List: %v", PathDenyList)
	printDebugF("Sort By: %s", SortBy)
	printDebugF("White List: %v", AllowListExtensions)
	printDebugF("Files Output: %t", Files)
	printDebugF("Verbose: %t", Verbose)
	printDebugF("Duplicates Detection: %t", Duplicates)
	printDebugF("Complexity Calculation: %t", !Complexity)
	printDebugF("Wide: %t", More)
	// If cost-comparison is enabled, turn on both COCOMO and LOCOMO
	if CostComparison {
		Cocomo = false
		Locomo = true
	}

	// LOCOMO needs complexity data to produce accurate estimates.
	// If complexity was disabled via --no-complexity, force it back on.
	if Locomo && Complexity {
		Complexity = false
	}

	// Cognitive complexity is derived from the complexity tokens, so it needs
	// complexity counting enabled. Complexity is a disable switch, so force it
	// off (i.e. enable counting) even when --no-complexity was passed; cognitive
	// wins. Warn only when the user explicitly asked for both.
	if Cognitive && Complexity {
		Complexity = false
		printWarn("--no-complexity ignored because --cognitive requires complexity counting")
	}

	printDebugF("Average Wage: %d", AverageWage)
	printDebugF("Cocomo: %t", !Cocomo)
	printDebugF("Locomo: %t", Locomo)
	printDebugF("Minified/Generated Detection: %t/%t", Minified, Generated)
	printDebugF("Generated Dirs: %v", GeneratedDirs)
	printDebugF("Ignore Minified/Generated: %t/%t", IgnoreMinified, IgnoreGenerated)
	printDebugF("IncludeSymLinks: %t", IncludeSymLinks)
	printDebugF("Tests: %t", Tests)
	printDebugF("Test Patterns: %v", TestPatterns)
	printDebugF("Uloc: %t", UlocMode)
	printDebugF("Dryness: %t", Dryness)
}

// LanguageDatabase provides access to the internal language database
// useful for consuming applications wanting to consume and use
func LanguageDatabase() map[string]Language {
	return languageDatabase
}

func PrintLanguages(dst io.Writer) {
	names := make([]string, 0, len(languageDatabase))
	for key := range languageDatabase {
		names = append(names, key)
	}

	slices.SortFunc(names, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})

	for _, name := range names {
		// A token a custom language has claimed no longer belongs to this
		// language, and the listing must not offer it twice.
		var tokens []string
		for _, ext := range languageDatabase[name].Extensions {
			if winner, claimed := customExtensionClaims[ext]; claimed && winner != name {
				continue
			}
			tokens = append(tokens, ext)
		}
		for _, fname := range languageDatabase[name].FileNames {
			if winner, claimed := customFilenameClaims[fname]; claimed && winner != name {
				continue
			}
			tokens = append(tokens, fname)
		}
		_, _ = fmt.Fprintf(dst, "%s (%s)\n", name, strings.Join(tokens, ","))
	}
}

// global variables to deal with ULOC calculations
var ulocMutex = sync.Mutex{}
var ulocGlobalCount = map[string]struct{}{}
var ulocLanguageCount = map[string]map[string]struct{}{}

// Process is the main entry point of the command line it sets everything up and starts running
func Process() {
	// Custom language definitions (--languages-file, issue #462) merge over
	// the built-in table before anything reads it, so they show up in the
	// --languages listing and in detection alike. One len check when the flag
	// is absent keeps the default path untouched. ProcessConstants carries the
	// same hook for callers that never reach Process, such as the MCP server.
	loadCustomLanguagesOnce()

	if Languages {
		PrintLanguages(os.Stdout)
		return
	}

	if ListCounters {
		PrintCounters(os.Stdout)
		return
	}

	ProcessConstants()
	processFlags()
	cleanVisitedPaths()
	cleanDuplicates()

	// Clean up any invalid arguments before setting everything up
	if len(DirFilePaths) == 0 {
		DirFilePaths = append(DirFilePaths, ".")
	}

	// --report mode short-circuits the normal format dispatch and writes a
	// self-contained HTML report. Mutually exclusive with --format / -f: if
	// the user passed both, warn on stderr and let --report win.
	if ReportOut != "" {
		if Format != "" && Format != "tabular" {
			fmt.Fprintf(os.Stderr, "warning: --report overrides --format=%s\n", Format)
		}
		parseReportSkip(ReportSkip)
		if ExpandGlobs {
			fmt.Fprintf(os.Stderr, "--report takes one positional argument; globs are not expanded")
		}
		if len(DirFilePaths) > 1 {
			fmt.Fprintf(os.Stderr, "warning: --report only analyses the first positional path (%s); other paths ignored\n", DirFilePaths[0])
		}
		if err := runReport(DirFilePaths); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if Hotspots && (ByAuthor || Timeline) {
		fmt.Fprintln(os.Stderr, "--hotspots is mutually exclusive with --by-author / --timeline; pick one report")
		os.Exit(1)
	}

	// --coupling-for implies the coupling report for a specific file, and
	// --coupling-weighted is a modifier that implies the report too.
	if CouplingFor != "" || CouplingWeighted {
		Coupling = true
	}

	// Coupling is a standalone report — it doesn't combine with any other.
	if Coupling && (Hotspots || ByAuthor || Timeline) {
		fmt.Fprintln(os.Stderr, "--coupling/--coupling-for is mutually exclusive with --hotspots / --by-author / --timeline; pick one report")
		os.Exit(1)
	}

	if Hotspots || Coupling || ByAuthor || Timeline {
		if err := validateHistoryFlags(os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		// The history reports have no tests column, and with the flag left on
		// their breaks would be drawn for a table that has one.
		Tests = false
	}

	if Hotspots {
		if err := runHotspotsReport(DirFilePaths[0]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if Coupling {
		if err := runCouplingReport(DirFilePaths[0]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if ByAuthor && Timeline {
		if err := runAuthorTimelineReport(DirFilePaths[0]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if ByAuthor {
		if err := runAuthorsReport(DirFilePaths[0]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if Timeline {
		if err := runLanguagesTimelineReport(DirFilePaths[0]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	filePaths := []string{}
	dirPaths := []string{}

	allPaths := []string{}
	if ExpandGlobs {
		for _, pattern := range DirFilePaths {
			matches, err := filepath.Glob(pattern)
			if err != nil {
				fmt.Fprintf(os.Stderr, "`%s` is an invalid pattern; skipping\n", pattern)
			} else {
				allPaths = append(allPaths, matches...)
			}
		}
	} else {
		allPaths = DirFilePaths
	}

	// Check if the paths or files added exist and exit if not
	for _, f := range allPaths {
		fpath := filepath.Clean(f)

		s, err := os.Stat(fpath)
		if err != nil {
			fmt.Println("file or directory could not be read: " + fpath)
			os.Exit(1)
		}

		if s.IsDir() {
			dirPaths = append(dirPaths, fpath)
		} else {
			filePaths = append(filePaths, fpath)
		}
	}

	setTestRoots(dirPaths, filePaths)

	SortBy = strings.ToLower(SortBy)
	ctx := processorContext{remap: newRemapConfig(RemapAll, RemapUnknown)}

	printDebugF("NumCPU: %d", runtime.NumCPU())
	printDebugF("SortBy: %s", SortBy)
	printDebugF("PathDenyList: %v", PathDenyList)

	potentialFilesQueue := make(chan []*gocodewalker.File, FileListQueueSize) // files that pass the .gitignore checks
	fileListQueue := make(chan fileJobBatch, FileListQueueSize)               // Files ready to be read from disk
	fileSummaryJobQueue := make(chan *FileJob, FileSummaryJobQueueSize)       // Files ready to be summarised

	fileWalker := gocodewalker.NewParallelFileWalker(dirPaths, nil)
	fileWalker.SetFileBatchQueue(potentialFilesQueue)
	fileWalker.SetErrorHandler(func(e error) bool {
		printError(e.Error())
		return true
	})
	fileWalker.IgnoreGitIgnore = GitIgnore
	fileWalker.IgnoreIgnoreFile = Ignore
	fileWalker.IgnoreGitModules = GitModuleIgnore
	fileWalker.IncludeHidden = true
	fileWalker.ExcludeDirectory = PathDenyList
	fileWalker.SetConcurrency(DirectoryWalkerJobWorkers)

	if !SccIgnore {
		fileWalker.CustomIgnore = []string{".sccignore"}
	}
	fileWalker.CustomIgnoreFiles = IgnoreFiles

	var excludePathRegexes []*regexp.Regexp
	for _, exclude := range Exclude {
		regexpResult, err := regexp.Compile(exclude)
		if err == nil {
			fileWalker.ExcludeFilenameRegex = append(fileWalker.ExcludeFilenameRegex, regexpResult)
			fileWalker.ExcludeDirectoryRegex = append(fileWalker.ExcludeDirectoryRegex, regexpResult)
			excludePathRegexes = append(excludePathRegexes, regexpResult)
		} else {
			printError(err.Error())
		}
	}

	go func() {
		err := fileWalker.Start()
		if err != nil {
			printError(err.Error())
		}
	}()

	// A single directory walk emits each path once. Overlapping roots,
	// explicit arguments and symlink targets can all repeat a path.
	uniquePaths := len(dirPaths) == 1 && len(filePaths) == 0 && !IncludeSymLinks
	produceJobs(potentialFilesQueue, filePaths, excludePathRegexes, fileListQueue, uniquePaths)

	// Where the output is one of the summaries that only ever prints per
	// language totals, the workers add up their own results and merge once each
	// at the end. That deletes a channel send and a channel receive per file
	// from a stage where the receiver is a single goroutine, which is the
	// difference between 86,000 handovers and one per worker.
	if summariseInWorkers() {
		ctx.summary = newSharedSummaryTotals()
		workerSummary = ctx.summary
	}

	go ctx.fileProcessorWorker(fileListQueue, fileSummaryJobQueue)

	result := fileSummarize(fileSummaryJobQueue)
	if FileOutput == "" {
		fmt.Print(result)
	} else {
		// A failed write must not report success: follow the --report path
		// above and exit non-zero with the reason on stderr.
		if err := os.WriteFile(FileOutput, []byte(result), 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("results written to " + FileOutput)
	}
}
