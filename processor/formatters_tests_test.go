// SPDX-License-Identifier: MIT

package processor

import (
	"strings"
	"testing"

	jsoniter "github.com/json-iterator/go"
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

func TestToJSONTests(t *testing.T) {
	testsOutput(t, true)
	Files = true
	Percent = true

	res := toJSON(testsFixtureChan())

	var languages []map[string]any
	if err := jsoniter.Unmarshal([]byte(res), &languages); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, res)
	}

	for _, language := range languages {
		want := map[string]float64{"Go": 800, "Rust": 150}[language["Name"].(string)]
		if got, ok := language["Tests"].(float64); !ok || got != want {
			t.Errorf("%s: Tests = %v, want %v", language["Name"], language["Tests"], want)
		}
		if _, ok := language["TestPercent"].(float64); !ok {
			t.Errorf("%s: TestPercent missing under --percent", language["Name"])
		}
		for _, file := range language["Files"].([]any) {
			if _, ok := file.(map[string]any)["Tests"]; !ok {
				t.Errorf("%s: a file has no Tests key under --tests", language["Name"])
			}
		}
	}

	// A file with no tests in it still says so, rather than dropping the key.
	if !strings.Contains(res, `"Tests":0`) {
		t.Errorf("a zero Tests was dropped from the JSON:\n%s", res)
	}
}

// Without the flag the JSON has no Tests key, whatever the other gated field is
// doing, and with it the other gated field is still gated. TestPercent is not
// gated: like the other percentages it is there whenever --percent is.
func TestToJSONTestsGating(t *testing.T) {
	cases := []struct {
		tests, cognitive bool
	}{
		{false, false},
		{false, true},
		{true, false},
		{true, true},
	}

	for _, c := range cases {
		testsOutput(t, c.tests)
		Cognitive = c.cognitive
		Files = true
		Percent = true

		for name, res := range map[string]string{"json": toJSON(testsFixtureChan()), "json2": toJSON2(testsFixtureChan())} {
			if got := strings.Contains(res, `"Tests"`); got != c.tests {
				t.Errorf("%s tests=%t cognitive=%t: Tests key present = %t", name, c.tests, c.cognitive, got)
			}
			if !strings.Contains(res, `"TestPercent"`) {
				t.Errorf("%s tests=%t cognitive=%t: TestPercent missing under --percent", name, c.tests, c.cognitive)
			}
			if got := strings.Contains(res, `"Cognitive"`); got != c.cognitive {
				t.Errorf("%s tests=%t cognitive=%t: Cognitive key present = %t", name, c.tests, c.cognitive, got)
			}
		}
	}
}

func TestToCSVTests(t *testing.T) {
	testsOutput(t, true)

	want := "Language,Lines,Code,Comments,Blanks,Complexity,Bytes,Files,ULOC,Tests\n" +
		"Go,2500,2000,300,200,100,50000,2,0,800\n" +
		"Rust,600,500,60,40,20,10000,1,0,150\n"
	if got := toCSV(testsFixtureChan()); got != want {
		t.Errorf("csv summary with tests:\ngot:\n%s\nwant:\n%s", got, want)
	}

	// After Cognitive where both are on, so neither moves a column that was
	// already there.
	Cognitive = true
	if got := toCSV(testsFixtureChan()); !strings.HasPrefix(got, "Language,Lines,Code,Comments,Blanks,Complexity,Bytes,Files,ULOC,Cognitive,Tests\nGo,2500,2000,300,200,100,50000,2,0,0,800\n") {
		t.Errorf("csv summary with cognitive and tests:\n%s", got)
	}
	Cognitive = false

	Files = true
	SortBy = "tests"
	want = "Language,Provider,Filename,Lines,Code,Comments,Blanks,Complexity,Bytes,ULOC,Tests\n" +
		"Go,main_test.go,main_test.go,1000,800,100,100,10,20000,0,800\n" +
		"Rust,src/lib.rs,lib.rs,600,500,60,40,20,10000,0,150\n" +
		"Go,main.go,main.go,1500,1200,200,100,90,30000,0,0\n"
	if got := toCSV(testsFixtureChan()); got != want {
		t.Errorf("csv files with tests, sorted by tests:\ngot:\n%s\nwant:\n%s", got, want)
	}

	Cognitive = true
	if got := toCSV(testsFixtureChan()); !strings.HasPrefix(got, "Language,Provider,Filename,Lines,Code,Comments,Blanks,Complexity,Bytes,ULOC,Cognitive,Tests\nGo,main_test.go,main_test.go,1000,800,100,100,10,20000,0,0,800\n") {
		t.Errorf("csv files with cognitive and tests, sorted by tests:\n%s", got)
	}
}

func TestToCSVTestsDisabledParity(t *testing.T) {
	testsOutput(t, false)

	if got := toCSV(testsFixtureChan()); strings.Contains(got, "Tests") || !strings.HasPrefix(got, "Language,Lines,Code,Comments,Blanks,Complexity,Bytes,Files,ULOC\nGo,2500,2000,300,200,100,50000,2,0\n") {
		t.Errorf("csv summary changed while tests is off:\n%s", got)
	}

	// Sorting by a column that is not there falls back to the name.
	Files = true
	SortBy = "tests"
	if got := toCSV(testsFixtureChan()); !strings.Contains(got, "\nRust,src/lib.rs,lib.rs,600,500,60,40,20,10000,0\nGo,main.go,main.go,") {
		t.Errorf("csv files sorted by tests while tests is off:\n%s", got)
	}
}

func TestToSQLTests(t *testing.T) {
	testsOutput(t, true)

	res := toSql(testsFixtureChan())
	if !strings.Contains(res, "nTests        integer") {
		t.Errorf("sql schema has no nTests column:\n%s", res)
	}
	if !strings.Contains(res, "'main_test.go', 20000, 100, 100, 800, 10, 0, 800);") {
		t.Errorf("sql insert has no tests value:\n%s", res)
	}

	// The columns are declared and filled in the same order.
	Cognitive = true
	res = toSql(testsFixtureChan())
	if strings.Index(res, "nCognitive") > strings.Index(res, "nTests") {
		t.Errorf("nTests is declared before nCognitive:\n%s", res)
	}
	if !strings.Contains(res, "'main_test.go', 20000, 100, 100, 800, 10, 0, 0, 800);") {
		t.Errorf("sql insert with cognitive and tests:\n%s", res)
	}
}

func TestToSQLTestsDisabledParity(t *testing.T) {
	testsOutput(t, false)

	res := toSql(testsFixtureChan())
	if strings.Contains(res, "nTests") {
		t.Errorf("sql schema leaked nTests while disabled:\n%s", res)
	}
	if !strings.Contains(res, "'main_test.go', 20000, 100, 100, 800, 10, 0);") {
		t.Errorf("sql insert changed while tests is off:\n%s", res)
	}
}

func TestToOpenMetricsTests(t *testing.T) {
	testsOutput(t, true)

	res := toOpenMetrics(testsFixtureChan())
	for _, want := range []string{
		"# TYPE scc_tests gauge\n",
		"scc_tests{language=\"Go\"} 800\n",
		"scc_tests{language=\"Rust\"} 150\n",
	} {
		if !strings.Contains(res, want) {
			t.Errorf("openmetrics is missing %q:\n%s", want, res)
		}
	}

	Files = true
	res = toOpenMetrics(testsFixtureChan())
	if !strings.Contains(res, "scc_tests{language=\"Rust\",file=\"src/lib.rs\"} 150\n") {
		t.Errorf("openmetrics by file is missing the tests of a file:\n%s", res)
	}

	Tests = false
	Files = false
	if res := toOpenMetrics(testsFixtureChan()); strings.Contains(res, "scc_tests") {
		t.Errorf("openmetrics leaked scc_tests while disabled:\n%s", res)
	}
	Files = true
	if res := toOpenMetrics(testsFixtureChan()); strings.Contains(res, "scc_tests") {
		t.Errorf("openmetrics by file leaked scc_tests while disabled:\n%s", res)
	}
}

func TestToHTMLTableTests(t *testing.T) {
	testsOutput(t, true)
	Files = true
	Cocomo = false

	res := toHtmlTable(testsFixtureChan())
	for _, want := range []string{
		"<th>Code</th>\n\t\t<th>Tests</th>\n\t\t<th>Complexity</th>",
		"<th>2000</th>\n\t\t<th>800</th>\n\t\t<th>100</th>",
		"<td>800</td>\n\t\t<td>800</td>\n\t\t<td>10</td>",
		"<th>2500</th>\n\t\t<th>950</th>\n\t\t<th>120</th>",
		`<th colspan="10">`,
	} {
		if !strings.Contains(res, want) {
			t.Errorf("html table is missing %q:\n%s", want, res)
		}
	}

	Tests = false
	res = toHtmlTable(testsFixtureChan())
	if strings.Contains(res, "Tests") || !strings.Contains(res, `<th colspan="9">`) || !strings.Contains(res, "<th>Code</th>\n\t\t<th>Complexity</th>") {
		t.Errorf("html table changed while tests is off:\n%s", res)
	}
}
