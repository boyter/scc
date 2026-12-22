// SPDX-License-Identifier: MIT

package processor

import (
	"strings"
	"testing"
)

// testsFixtureChan returns a closed channel with a Go file, its test and a Rust
// file that keeps its tests inline, with every figure known. Go has 800 of its
// 2000 lines of code in tests and Rust 150 of 500, 950 of 2500 in all.
func testsFixtureChan() chan *FileJob {
	inputChan := make(chan *FileJob, 8)
	inputChan <- &FileJob{
		Language:   "Go",
		Filename:   "main.go",
		Location:   "main.go",
		Bytes:      30000,
		Lines:      1500,
		Code:       1200,
		Comment:    200,
		Blank:      100,
		Complexity: 90,
	}
	inputChan <- &FileJob{
		Language:   "Go",
		Filename:   "main_test.go",
		Location:   "main_test.go",
		Bytes:      20000,
		Lines:      1000,
		Code:       800,
		Tests:      800,
		Comment:    100,
		Blank:      100,
		Complexity: 10,
	}
	inputChan <- &FileJob{
		Language:   "Rust",
		Filename:   "lib.rs",
		Location:   "src/lib.rs",
		Bytes:      10000,
		Lines:      600,
		Code:       500,
		Tests:      150,
		Comment:    60,
		Blank:      40,
		Complexity: 20,
	}
	close(inputChan)
	return inputChan
}

// testsOutput sets the flags a formatter test needs and puts them back.
func testsOutput(t *testing.T, tests bool) {
	t.Helper()

	prevTests, prevCocomo, prevSize, prevFiles, prevSort := Tests, Cocomo, Size, Files, SortBy
	prevComplexity, prevCognitive, prevPercent, prevCi := Complexity, Cognitive, Percent, Ci
	t.Cleanup(func() {
		Tests, Cocomo, Size, Files, SortBy = prevTests, prevCocomo, prevSize, prevFiles, prevSort
		Complexity, Cognitive, Percent, Ci = prevComplexity, prevCognitive, prevPercent, prevCi
	})

	Tests = tests
	Cocomo = true // a disable switch, so this leaves the estimate out
	Size = true
	Files = false
	SortBy = "files"
	Complexity, Cognitive, Percent, Ci = false, false, false, false
}

// assertWidth checks that every line of a table is exactly as wide as it
// should be, which is what catches a column that was added to one row format
// and not another.
func assertWidth(t *testing.T, table string, want int) {
	t.Helper()

	for _, line := range strings.Split(strings.TrimRight(table, "\n"), "\n") {
		if got := len([]rune(line)); got != want {
			t.Errorf("line is %d wide, want %d: %q", got, want, line)
		}
	}
}

func TestFileSummarizeShortTests(t *testing.T) {
	testsOutput(t, true)

	want := `──────────────────────────────────────────────────────────────────────────────────────────
Language            Files       Lines    Blanks  Comments       Code      Tests Complexity
──────────────────────────────────────────────────────────────────────────────────────────
Go                      2       2,500       200       300      2,000        800        100
Rust                    1         600        40        60        500        150         20
──────────────────────────────────────────────────────────────────────────────────────────
Total                   3       3,100       240       360      2,500        950        120
──────────────────────────────────────────────────────────────────────────────────────────
`
	if got := fileSummarizeShort(testsFixtureChan()); got != want {
		t.Errorf("short table with tests:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestFileSummarizeShortTestsNoComplexity(t *testing.T) {
	testsOutput(t, true)
	Complexity = true

	want := `──────────────────────────────────────────────────────────────────────────────────────────
Language                    Files       Lines     Blanks    Comments       Code      Tests
──────────────────────────────────────────────────────────────────────────────────────────
Go                              2       2,500        200         300      2,000        800
Rust                            1         600         40          60        500        150
──────────────────────────────────────────────────────────────────────────────────────────
Total                           3       3,100        240         360      2,500        950
──────────────────────────────────────────────────────────────────────────────────────────
`
	if got := fileSummarizeShort(testsFixtureChan()); got != want {
		t.Errorf("short table with tests and no complexity:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestFileSummarizeShortTestsByFile(t *testing.T) {
	testsOutput(t, true)
	Files = true
	Percent = true
	Ci = true

	want := `------------------------------------------------------------------------------------------
Language            Files       Lines    Blanks  Comments       Code      Tests Complexity
------------------------------------------------------------------------------------------
Go                      2       2,500       200       300      2,000        800        100
Percentage          66.7%       80.6%     83.3%     83.3%      80.0%      84.2%      83.3%
------------------------------------------------------------------------------------------
main.go                         1,500       100       200      1,200          0         90
main_test.go                    1,000       100       100        800        800         10
------------------------------------------------------------------------------------------
Rust                    1         600        40        60        500        150         20
Percentage          33.3%       19.4%     16.7%     16.7%      20.0%      15.8%      16.7%
------------------------------------------------------------------------------------------
src/lib.rs                        600        40        60        500        150         20
------------------------------------------------------------------------------------------
Total                   3       3,100       240       360      2,500        950        120
------------------------------------------------------------------------------------------
`
	got := fileSummarizeShort(testsFixtureChan())
	if got != want {
		t.Errorf("short table with tests by file:\ngot:\n%s\nwant:\n%s", got, want)
	}
	assertWidth(t, got, 79+tabularShortTestsWidth)
}

func TestFileSummarizeLongTests(t *testing.T) {
	testsOutput(t, true)

	want := `──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
Language                    Files        Lines     Blanks   Comments         Code        Tests Complexity Complexity/Lines
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
Go                              2        2,500        200        300        2,000          800        100             5.00
Rust                            1          600         40         60          500          150         20             4.00
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
Total                           3        3,100        240        360        2,500          950        120             4.80
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
`
	got := fileSummarizeLong(testsFixtureChan())
	if got != want {
		t.Errorf("wide table with tests:\ngot:\n%s\nwant:\n%s", got, want)
	}
	assertWidth(t, got, 109+tabularWideTestsWidth)
}

func TestFileSummarizeLongTestsCognitiveByFile(t *testing.T) {
	testsOutput(t, true)
	Cognitive = true
	Files = true

	got := fileSummarizeLong(testsFixtureChan())
	assertWidth(t, got, 120+tabularWideTestsWidth)

	for _, want := range []string{
		"Code        Tests Complexity  Cognitive Complexity/Lines",
		"main_test.go                             1,000        100        100          800          800         10          0",
		"src/lib.rs                                 600         40         60          500          150         20          0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("wide cognitive table with tests is missing %q:\n%s", want, got)
		}
	}
}

// Every table has to be drawn to one width whatever is asked of it alongside
// the tests column, the lighter breaks between languages included.
func TestTabularTestsWidths(t *testing.T) {
	for _, percent := range []bool{false, true} {
		for _, files := range []bool{false, true} {
			for _, ci := range []bool{false, true} {
				for _, variant := range []bool{false, true} {
					testsOutput(t, true)
					Percent, Files, Ci = percent, files, ci

					Complexity = variant
					assertWidth(t, fileSummarizeShort(testsFixtureChan()), 79+tabularShortTestsWidth)
					Complexity = false

					Cognitive = variant
					wide := 109
					if variant {
						wide = 120
					}
					// The percentage row of the wide table stops short of the
					// last column with or without tests, so it is left out.
					var rows []string
					for _, line := range strings.Split(fileSummarizeLong(testsFixtureChan()), "\n") {
						if !strings.HasPrefix(line, "Percentage") {
							rows = append(rows, line)
						}
					}
					assertWidth(t, strings.Join(rows, "\n"), wide+tabularWideTestsWidth)
				}
			}
		}
	}
}

// Without the flag both tables are what they always were: no column, and
// breaks of the widths the rest of the suite pins.
func TestTabularTestsDisabledParity(t *testing.T) {
	testsOutput(t, false)

	short := fileSummarizeShort(testsFixtureChan())
	if strings.Contains(short, "Tests") {
		t.Errorf("short table leaked a Tests column while disabled:\n%s", short)
	}
	assertWidth(t, short, 79)

	long := fileSummarizeLong(testsFixtureChan())
	if strings.Contains(long, "Tests") {
		t.Errorf("wide table leaked a Tests column while disabled:\n%s", long)
	}
	assertWidth(t, long, 109)
}

// Every row format a table prints has a tests variant, or a row would be
// printed with an empty format under --tests.
func TestTabularTestsFormatsCoverEveryRow(t *testing.T) {
	formats := []string{
		tabularShortFormatHead, tabularShortFormatBody, tabularShortFormatFile, tabularShortPercentLanguageFormatBody,
		tabularShortFormatHeadNoComplexity, tabularShortFormatBodyNoComplexity, tabularShortFormatFileNoComplexity, tabularShortPercentLanguageFormatBodyNoComplexity,
		tabularWideFormatHead, tabularWideFormatBody, tabularWideFormatFile, tabularWideFormatBodyPercent,
		tabularWideFormatHeadCognitive, tabularWideFormatBodyCognitive, tabularWideFormatFileCognitive,
	}

	if len(tabularTestsFormats) != len(formats) {
		t.Errorf("tabularTestsFormats holds %d formats, want %d", len(tabularTestsFormats), len(formats))
	}

	for _, format := range formats {
		column, ok := tabularTestsFormats[format]
		if !ok {
			t.Errorf("no tests variant of %q", format)
			continue
		}
		if strings.Count(column.format, "%")-2*strings.Count(column.format, "%%") != strings.Count(format, "%")-2*strings.Count(format, "%%")+1 {
			t.Errorf("tests variant of %q does not take exactly one more argument: %q", format, column.format)
		}
	}
}

func TestSortByTests(t *testing.T) {
	testsOutput(t, true)
	SortBy = "tests"

	// Rust has fewer files than Go and fewer tests, so give it more tests to
	// tell the two orders apart.
	input := make(chan *FileJob, 4)
	input <- &FileJob{Language: "Go", Location: "a.go", Lines: 10, Code: 10, Tests: 1}
	input <- &FileJob{Language: "Go", Location: "b_test.go", Lines: 5, Code: 5, Tests: 5}
	input <- &FileJob{Language: "Rust", Location: "lib.rs", Lines: 20, Code: 20, Tests: 9}
	close(input)

	languages := sortLanguageSummary(aggregateLanguageSummary(input))
	if languages[0].Name != "Rust" || languages[0].Tests != 9 || languages[1].Tests != 6 {
		t.Errorf("languages not sorted by tests: %s (%d), %s (%d)", languages[0].Name, languages[0].Tests, languages[1].Name, languages[1].Tests)
	}

	summary := LanguageSummary{Files: []*FileJob{
		{Location: "a.go", Lines: 10, Tests: 1},
		{Location: "b_test.go", Lines: 5, Tests: 5},
	}}
	sortSummaryFiles(&summary)
	if summary.Files[0].Location != "b_test.go" {
		t.Errorf("files not sorted by tests: %s first", summary.Files[0].Location)
	}
}
