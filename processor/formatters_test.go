// SPDX-License-Identifier: MIT

package processor

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"
)

func TestCalculateCocomo(t *testing.T) {
	pinLocale(t)

	var str strings.Builder
	calculateCocomo(1, &str)

	if !strings.Contains(str.String(), "Estimated Schedule Effort (organic) 0.22 months") {
		t.Error("expected to match got", str.String())
	}
}

func TestCalculateSizeSingleByte(t *testing.T) {
	t.Setenv("LANG", "en_US.UTF-8")
	var str strings.Builder
	calculateSize(1, &str)

	if !strings.Contains(str.String(), "Processed 1 bytes, 0.000 megabytes (SI)") {
		t.Error("expected to match got", str.String())
	}
}

func TestCalculateSize(t *testing.T) {
	t.Setenv("LANG", "en_US.UTF-8")
	var str strings.Builder
	calculateSize(1000000, &str)

	// The byte count is locale-grouped like every other number in the output.
	if !strings.Contains(str.String(), "Processed 1,000,000 bytes, 1.000 megabytes (SI)") {
		t.Error("expected to match got", str.String())
	}
}

func TestCalculateSizeXkcdKb(t *testing.T) {
	t.Setenv("LANG", "en_US.UTF-8")

	prevSizeUnit := SizeUnit
	SizeUnit = "xkcd-kb"
	t.Cleanup(func() { SizeUnit = prevSizeUnit })

	// The divisor mirrors the case's help text "1000 bytes during leap
	// years, 1024 otherwise": 1_000_000 (1000-based) in leap years and
	// 1_048_576 (1024-based) otherwise. Asserting it directly keeps the
	// expectation year-independent.
	if got := xkcdKbDivisor(2026); got != float64(1024*1024) {
		t.Errorf("xkcdKbDivisor(2026) = %v, want %d (non-leap, 1024-based)", got, 1024*1024)
	}
	if got := xkcdKbDivisor(2024); got != 1_000_000.0 {
		t.Errorf("xkcdKbDivisor(2024) = %v, want 1000000 (leap, 1000-based)", got)
	}

	var str strings.Builder
	calculateSize(10_000_000, &str)

	// Regression guard: before the fix `size` was left at 0.0 in non-leap
	// years, so the line read "0.000 megabytes" for any byte count.
	if strings.Contains(str.String(), "0.000 megabytes") {
		t.Errorf("expected a non-zero megabyte size for xkcd-kb, got:\n%s", str.String())
	}

	// The rendered value must equal bytes/divisor for the current year
	// ("9.537 megabytes" in a non-leap year such as 2026).
	want := fmt.Sprintf("%.3f megabytes", 10_000_000.0/xkcdKbDivisor(time.Now().Year()))
	if !strings.Contains(str.String(), want) {
		t.Errorf("expected output to contain %q, got:\n%s", want, str.String())
	}
}

func TestSortSummaryFilesEmpty(t *testing.T) {
	summary := LanguageSummary{}
	sortSummaryFiles(&summary)
}

func TestSortSummaryFiles(t *testing.T) {
	files := []*FileJob{}
	files = append(files, &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./bbbb.go",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	})
	files = append(files, &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./aaaa.go",
		Bytes:              2000,
		Lines:              2000,
		Code:               2000,
		Comment:            2000,
		Blank:              2000,
		Complexity:         2000,
		WeightedComplexity: 2000,
		Binary:             false,
	})

	summary := LanguageSummary{
		Name:               "Go",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		Count:              1000,
		WeightedComplexity: 1000,
		Files:              files,
	}

	lineSort := []string{"name", "names", "language", "languages", "line", "lines", "RANDOMTHING"}
	for _, val := range lineSort {
		SortBy = val
		sortSummaryFiles(&summary)

		if summary.Files[0].Filename != "aaaa.go" {
			t.Error("Sorting on lines failed", val)
		}
	}

	blankSort := []string{"blank", "blanks"}
	for _, val := range blankSort {
		SortBy = val
		sortSummaryFiles(&summary)

		if summary.Files[0].Filename != "aaaa.go" {
			t.Error("Sorting on blank failed", val)
		}
	}

	codeSort := []string{"code", "codes"}
	for _, val := range codeSort {
		SortBy = val
		sortSummaryFiles(&summary)

		if summary.Files[0].Filename != "aaaa.go" {
			t.Error("Sorting on code failed", val)
		}
	}

	commentSort := []string{"comment", "comments"}
	for _, val := range commentSort {
		SortBy = val
		sortSummaryFiles(&summary)

		if summary.Files[0].Filename != "aaaa.go" {
			t.Error("Sorting on comment failed", val)
		}
	}

	complexitySort := []string{"complexity", "complexitys"}
	for _, val := range complexitySort {
		SortBy = val
		sortSummaryFiles(&summary)

		if summary.Files[0].Filename != "aaaa.go" {
			t.Error("Sorting on complexity failed", val)
		}
	}
}

func TestSortSummaryFilesBytes(t *testing.T) {
	summary := LanguageSummary{
		Name: "Go",
		Files: []*FileJob{
			{Location: "lines.go", Lines: 100, Bytes: 10},
			{Location: "bytes.go", Lines: 1, Bytes: 1000},
		},
	}

	for _, val := range []string{"byte", "bytes"} {
		SortBy = val
		sortSummaryFiles(&summary)

		if summary.Files[0].Location != "bytes.go" {
			t.Error("Sorting on bytes failed", val)
		}
	}
	SortBy = ""
}

func TestSortSummaryFilesName(t *testing.T) {
	goFiles := []*FileJob{}
	goFiles = append(goFiles, &FileJob{
		Language: "Go",
		Location: "bbbb.go",
	})

	goFiles = append(goFiles, &FileJob{
		Language: "Go",
		Location: "aaaa.go",
	})

	goFiles = append(goFiles, &FileJob{
		Language: "Go",
		Location: "cccc.go",
	})

	summary := LanguageSummary{
		Name:  "Go",
		Files: goFiles,
	}

	lineSort := []string{"name", "names", "language", "languages"}
	for _, val := range lineSort {
		SortBy = val
		sortSummaryFiles(&summary)

		if summary.Files[0].Location != "aaaa.go" {
			t.Error("Sorting on lines failed", val)
		}
	}
	SortBy = ""
}

func TestSortLanguageSummaryName(t *testing.T) {
	SortBy = "name"
	ls := []LanguageSummary{
		{
			Name:  "b",
			Lines: 1,
		},
		{
			Name:  "a",
			Lines: 1,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "a" {
		t.Error("Expected a to be first")
	}
}

func TestSortLanguageSummaryLine(t *testing.T) {
	SortBy = "line"
	ls := []LanguageSummary{
		{
			Name:  "a",
			Lines: 1,
		},
		{
			Name:  "b",
			Lines: 1,
		},
		{
			Name:  "c",
			Lines: 2,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "c" || ls[1].Name != "a" {
		t.Error("Expected c to be first and a second")
	}
}

func TestSortLanguageSummaryBlank(t *testing.T) {
	SortBy = "blank"
	ls := []LanguageSummary{
		{
			Name:  "a",
			Blank: 1,
		},
		{
			Name:  "b",
			Blank: 1,
		},
		{
			Name:  "c",
			Blank: 2,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "c" || ls[1].Name != "a" {
		t.Error("Expected c to be first and a second")
	}
}

func TestSortLanguageSummaryCode(t *testing.T) {
	SortBy = "code"
	ls := []LanguageSummary{
		{
			Name: "a",
			Code: 1,
		},
		{
			Name: "b",
			Code: 1,
		},
		{
			Name: "c",
			Code: 2,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "c" || ls[1].Name != "a" {
		t.Error("Expected c to be first and a second")
	}
}

func TestSortLanguageSummaryComment(t *testing.T) {
	SortBy = "comment"
	ls := []LanguageSummary{
		{
			Name:    "a",
			Comment: 1,
		},
		{
			Name:    "b",
			Comment: 1,
		},
		{
			Name:    "c",
			Comment: 2,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "c" || ls[1].Name != "a" {
		t.Error("Expected c to be first and a second")
	}
}

func TestSortLanguageSummaryComplexity(t *testing.T) {
	SortBy = "complexity"
	ls := []LanguageSummary{
		{
			Name:       "a",
			Complexity: 1,
		},
		{
			Name:       "b",
			Complexity: 1,
		},
		{
			Name:       "c",
			Complexity: 2,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "c" || ls[1].Name != "a" {
		t.Error("Expected c to be first and a second")
	}
}

func TestSortLanguageSummaryBytes(t *testing.T) {
	SortBy = "bytes"
	ls := []LanguageSummary{
		{
			Name:  "a",
			Bytes: 1,
		},
		{
			Name:  "b",
			Bytes: 1,
		},
		{
			Name:  "c",
			Bytes: 2,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "c" || ls[1].Name != "a" {
		t.Error("Expected c to be first and a second")
	}
}

func TestSortLanguageSummaryFiles(t *testing.T) {
	SortBy = "files"
	ls := []LanguageSummary{
		{
			Name:  "a",
			Count: 1,
		},
		{
			Name:  "b",
			Count: 1,
		},
		{
			Name:  "c",
			Count: 2,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "c" || ls[1].Name != "a" {
		t.Error("Expected c to be first and a second")
	}
}

func TestSortSummaryNames(t *testing.T) {
	SortBy = "name"
	ls := []LanguageSummary{
		{
			Name:       "a",
			Complexity: 1,
		},
		{
			Name:       "b",
			Complexity: 1,
		},
		{
			Name:       "c",
			Complexity: 2,
		},
	}

	ls = sortLanguageSummary(ls)

	if ls[0].Name != "a" || ls[1].Name != "b" || ls[2].Name != "c" {
		t.Error("Expected a to be first and b second and c third")
	}
}

func TestToJSONEmpty(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	close(inputChan)
	res := toJSON(inputChan)

	if res != "[]" {
		t.Error("Expected empty JSON return", res)
	}
}

func TestToJSONSingle(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	Debug = true // Increase coverage slightly
	Files = true
	res := toJSON(inputChan)
	Debug = false

	if !strings.Contains(res, `"Name":"Go"`) || !strings.Contains(res, `"Code":1000`) || !strings.Contains(res, `"Filename":"bbbb.go"`) {
		t.Error("Expected JSON return", res)
	}
	if strings.Contains(res, `"Content":`) {
		t.Error("Expected JSON return", res)
	}
}

func TestToJSONSingleWithoutFiles(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	Debug = true // Increase coverage slightly
	Files = false
	res := toJSON(inputChan)
	Debug = false

	if !strings.Contains(res, `"Name":"Go"`) || !strings.Contains(res, `"Code":1000`) {
		t.Error("Expected JSON return", res)
	}
	if strings.Contains(res, `"Filename":"bbbb.go"`) {
		t.Error("Expected JSON return", res)
	}
}

func TestToJSONMultiple(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	Debug = true // Increase coverage slightly
	Files = true
	res := toJSON(inputChan)
	Debug = false

	if !strings.Contains(res, `aaaa.go`) || !strings.Contains(res, `bbbb.go`) {
		t.Error("Expected JSON return", res)
	}
}

func TestToYAMLEmpty(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	close(inputChan)
	res := toClocYAML(inputChan)

	if !strings.Contains(res, "{}") || !strings.Contains(res, "header:") || !strings.Contains(res, "n_files: 0") {
		t.Error("Expected empty Cloc YAML return", res)
	}
}

func TestToYAMLSingle(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	Debug = true // Increase coverage slightly
	res := toClocYAML(inputChan)
	Debug = false

	if !strings.Contains(res, `n_lines: 1000`) {
		t.Error("Expected Cloc YAML return", res)
	}
}

func TestToYAMLMultiple(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	Debug = true // Increase coverage slightly
	res := toClocYAML(inputChan)
	Debug = false

	if !strings.Contains(res, `code: 2000`) || !strings.Contains(res, `n_lines: 2000`) {
		t.Error("Expected Cloc JSON return", res)
	}
}

func TestToCsvMultiple(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	Debug = true // Increase coverage slightly
	res := toCSV(inputChan)
	Debug = false

	if !strings.Contains(res, `aaaa.go,`) || !strings.Contains(res, `bbbb.go`) {
		t.Error("Expected CSV return", res)
	}
}

func TestToCsvStreamMultiple(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	Debug = true // Increase coverage slightly
	res := toCSVStream(inputChan)
	Debug = false

	if res != "" {
		t.Error("Expected CSV return", res)
	}
}

func TestToCsvFilesSorted(t *testing.T) {
	fj1 := &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              90,
		Lines:              90,
		Code:               90,
		Comment:            90,
		Blank:              90,
		Complexity:         90,
		WeightedComplexity: 90,
		Binary:             false,
	}
	fj2 := &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	Files = true
	SortBy = "lines"

	inputChan1 := make(chan *FileJob, 1000)
	inputChan1 <- fj1
	inputChan1 <- fj2
	close(inputChan1)
	res1 := toCSV(inputChan1)

	inputChan2 := make(chan *FileJob, 1000)
	inputChan2 <- fj2
	inputChan2 <- fj1
	close(inputChan2)
	res2 := toCSV(inputChan2)

	Files = false

	if res1 != res2 {
		t.Error("Should be sorted to be the same")
	}
}

func TestToOpenMetricsMultiple(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	Files = false
	Debug = true // Increase coverage slightly
	res := toOpenMetrics(inputChan)
	Debug = false

	var expectedResult = `# TYPE scc_files gauge
# HELP scc_files Number of sourcecode files.
scc_files{language="Go"} 2
# TYPE scc_lines gauge
# HELP scc_lines Number of lines.
scc_lines{language="Go"} 2000
# TYPE scc_code gauge
# HELP scc_code Number of lines of actual code.
scc_code{language="Go"} 2000
# TYPE scc_comments gauge
# HELP scc_comments Number of comments.
scc_comments{language="Go"} 2000
# TYPE scc_blanks gauge
# HELP scc_blanks Number of blank lines.
scc_blanks{language="Go"} 2000
# TYPE scc_complexity gauge
# HELP scc_complexity Code complexity.
scc_complexity{language="Go"} 2000
# TYPE scc_bytes gauge
# UNIT scc_bytes bytes
# HELP scc_bytes Size in bytes.
scc_bytes{language="Go"} 2000
# EOF
`

	if res != expectedResult {
		t.Error("Expected OpenMetrics return", res)
	}
}

// assertOpenMetricsFamiliesContiguous checks that every sample line of a metric family appears
// in one unbroken run, which OpenMetrics requires, and that the output ends with the # EOF
// terminator.
func assertOpenMetricsFamiliesContiguous(t *testing.T, res string) {
	t.Helper()

	if !strings.HasSuffix(res, "# EOF\n") {
		t.Error("Expected output to be terminated by # EOF", res)
	}

	var order []string
	seen := map[string]bool{}
	previous := ""

	for _, line := range strings.Split(res, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		name, _, found := strings.Cut(line, "{")
		if !found {
			t.Error("Expected a labelled sample line", line)
			continue
		}

		if name != previous {
			if seen[name] {
				t.Error("Samples of family are not contiguous: "+name, res)
			}
			seen[name] = true
			order = append(order, name)
			previous = name
		}
	}

	if len(order) == 0 {
		t.Error("Expected at least one sample", res)
	}
}

func TestToOpenMetricsFamiliesContiguous(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	for _, language := range []string{"Go", "Python", "Rust"} {
		for i := 0; i < 2; i++ {
			inputChan <- &FileJob{
				Language:   language,
				Filename:   fmt.Sprintf("a%d.x", i),
				Location:   fmt.Sprintf("./a%d.x", i),
				Bytes:      1000,
				Lines:      1000,
				Code:       1000,
				Comment:    1000,
				Blank:      1000,
				Complexity: 1000,
			}
		}
	}
	close(inputChan)

	Files = false
	res := toOpenMetrics(inputChan)

	assertOpenMetricsFamiliesContiguous(t, res)
}

func TestToOpenMetricsFilesFamiliesContiguous(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	for _, language := range []string{"Go", "Python", "Rust"} {
		for i := 0; i < 2; i++ {
			inputChan <- &FileJob{
				Language:   language,
				Filename:   fmt.Sprintf("a%d.x", i),
				Location:   fmt.Sprintf("./a%d.x", i),
				Bytes:      1000,
				Lines:      1000,
				Code:       1000,
				Comment:    1000,
				Blank:      1000,
				Complexity: 1000,
			}
		}
	}
	close(inputChan)

	Files = true
	res := toOpenMetrics(inputChan)
	Files = false

	assertOpenMetricsFamiliesContiguous(t, res)
}

func TestToOpenMetricsFilesEscapesLabelValues(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:   `we"ird`,
		Filename:   `we"ird.py`,
		Location:   "./we\"ird\\new\nline.py",
		Bytes:      1000,
		Lines:      1000,
		Code:       1000,
		Comment:    1000,
		Blank:      1000,
		Complexity: 1000,
	}
	close(inputChan)

	Files = true
	res := toOpenMetrics(inputChan)
	Files = false

	if !strings.Contains(res, `scc_lines{language="we\"ird",file="./we\"ird\\new\nline.py"} 1000`) {
		t.Error("Expected quote, backslash and newline to be escaped in label values", res)
	}
}

func TestToSQLSingle(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
		Uloc:               99,
	}
	close(inputChan)
	Files = false
	Debug = true // Increase coverage slightly
	res := toSql(inputChan)
	Debug = false

	if !strings.Contains(res, `create table metadata`) {
		t.Error("Expected create table return", res)
	}

	if !strings.Contains(res, `create table t`) {
		t.Error("Expected create table return", res)
	}

	if !strings.Contains(res, `begin transaction`) {
		t.Error("Expected begin transaction return", res)
	}

	if !strings.Contains(res, `insert into t values('', 'Go', './', './', 'bbbb.go', 1000, 1000, 1000, 1000, 1000, 99);`) {
		t.Error("Expected insert return", res)
	}

	if !strings.Contains(res, `insert into metadata values`) {
		t.Error("Expected insert return", res)
	}
}

func TestToSQLSingleEscapesProjectName(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:   "Go",
		Filename:   "bbbb.go",
		Extension:  "go",
		Location:   "./",
		Bytes:      1000,
		Lines:      1000,
		Code:       1000,
		Comment:    1000,
		Blank:      1000,
		Complexity: 1000,
		Binary:     false,
		Uloc:       99,
	}
	close(inputChan)

	SQLProject = "it's mine"
	defer func() { SQLProject = "" }()

	res := toSql(inputChan)

	if !strings.Contains(res, `insert into metadata values('`) {
		t.Error("Expected metadata insert", res)
	}

	if !strings.Contains(res, `, 'it''s mine', `) {
		t.Error("Expected escaped project name in metadata insert", res)
	}

	if strings.Contains(res, `'it's mine'`) {
		t.Error("Expected no unescaped project name", res)
	}
}

func TestToSQLLocomoCreatesLocomoMetadataTable(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:   "Go",
		Filename:   "bbbb.go",
		Extension:  "go",
		Location:   "./",
		Bytes:      1000,
		Lines:      1000,
		Code:       1000,
		Comment:    1000,
		Blank:      1000,
		Complexity: 1000,
		Uloc:       99,
	}
	close(inputChan)

	Locomo = true
	defer func() { Locomo = false }()

	res := toSql(inputChan)

	if !strings.Contains(res, `insert into locomo_metadata values(`) {
		t.Error("Expected locomo_metadata insert", res)
	}

	if !strings.Contains(res, `create table locomo_metadata`) {
		t.Error("Expected create table locomo_metadata so the script can be replayed", res)
	}

	if strings.Index(res, `create table locomo_metadata`) > strings.Index(res, `insert into locomo_metadata`) {
		t.Error("Expected create table locomo_metadata before its insert", res)
	}
}

func TestFileSummarizeWide(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = "wide"
	More = true
	res := fileSummarize(inputChan)
	More = false

	if !strings.Contains(res, `Language`) {
		t.Error("Expected CSV return", res)
	}
}

func TestFileSummarizeJson(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = "JSON"
	More = false
	Files = true
	res := fileSummarize(inputChan)

	if !strings.Contains(res, `bbbb.go`) || !strings.HasPrefix(res, "[") {
		t.Error("Expected JSON return", res)
	}
}

func TestFileSummarizeCsv(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = "CSV"
	More = false
	res := fileSummarize(inputChan)

	if !strings.Contains(res, `bbbb.go`) {
		t.Error("Expected CSV return", res)
	}
}

func TestFileSummarizeYaml(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = "cloc-yml"
	More = false
	res := fileSummarize(inputChan)

	if !strings.Contains(res, `code: 1000`) {
		t.Error("Expected YAML return", res)
	}
}

func TestFileSummarizeYml(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = "cloc-YAML"
	More = false
	res := fileSummarize(inputChan)

	if !strings.Contains(res, `code: 1000`) {
		t.Error("Expected YML return", res)
	}
}

func TestFileSummarizeOpenMetrics(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Files = false
	Format = "OpenMetrics"
	More = false
	res := fileSummarize(inputChan)

	var expectedResult = `# TYPE scc_files gauge
# HELP scc_files Number of sourcecode files.
scc_files{language="Go"} 1
# TYPE scc_lines gauge
# HELP scc_lines Number of lines.
scc_lines{language="Go"} 1000
# TYPE scc_code gauge
# HELP scc_code Number of lines of actual code.
scc_code{language="Go"} 1000
# TYPE scc_comments gauge
# HELP scc_comments Number of comments.
scc_comments{language="Go"} 1000
# TYPE scc_blanks gauge
# HELP scc_blanks Number of blank lines.
scc_blanks{language="Go"} 1000
# TYPE scc_complexity gauge
# HELP scc_complexity Code complexity.
scc_complexity{language="Go"} 1000
# TYPE scc_bytes gauge
# UNIT scc_bytes bytes
# HELP scc_bytes Size in bytes.
scc_bytes{language="Go"} 1000
# EOF
`

	if res != expectedResult {
		t.Error("Expected OpenMetrics return", res)
	}
}

func TestFileSummarizeOpenMetricsPerFile(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "C:\\bbbb.go", // to test escaping of the backslash
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = "OpenMetrics"
	More = false
	Files = true
	res := fileSummarize(inputChan)

	var expectedResult = `# TYPE scc_files gauge
# HELP scc_files Number of sourcecode files.
# TYPE scc_lines gauge
# HELP scc_lines Number of lines.
scc_lines{language="Go",file="C:\\bbbb.go"} 1000
# TYPE scc_code gauge
# HELP scc_code Number of lines of actual code.
scc_code{language="Go",file="C:\\bbbb.go"} 1000
# TYPE scc_comments gauge
# HELP scc_comments Number of comments.
scc_comments{language="Go",file="C:\\bbbb.go"} 1000
# TYPE scc_blanks gauge
# HELP scc_blanks Number of blank lines.
scc_blanks{language="Go",file="C:\\bbbb.go"} 1000
# TYPE scc_complexity gauge
# HELP scc_complexity Code complexity.
scc_complexity{language="Go",file="C:\\bbbb.go"} 1000
# TYPE scc_bytes gauge
# UNIT scc_bytes bytes
# HELP scc_bytes Size in bytes.
scc_bytes{language="Go",file="C:\\bbbb.go"} 1000
# EOF
`

	if res != expectedResult {
		t.Error("Expected OpenMetrics return", res)
	}
}

func TestFileSummarizeHtml(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = "html"
	More = false
	res := fileSummarize(inputChan)

	if !strings.Contains(res, `<th>1000`) {
		t.Error("Expected HTML return", res)
	}
}

func TestFileSummarizeHtmlTable(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = "html-table"
	More = false
	res := fileSummarize(inputChan)

	if !strings.Contains(res, `<th>1000`) {
		t.Error("Expected HTML-table return", res)
	}
}

func TestFileSummarizeDefault(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}

	close(inputChan)
	Format = ""
	More = false
	res := fileSummarize(inputChan)

	if !strings.Contains(res, `Estimated Cost to Develop`) {
		t.Error("Expected summary return", res)
	}
}

func TestFileSummarizeLong(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	res := fileSummarizeLong(inputChan)

	if !strings.Contains(res, `Language`) {
		t.Error("Expected Summary return", res)
	}
}

// TestFileSummarizeLongWeightedComplexity guards against regression of issue #412 where the
// language and total Complexity/Lines columns summed each file's ratio instead of recomputing
// from the aggregated complexity and code totals.
func TestFileSummarizeLongWeightedComplexity(t *testing.T) {
	pinLocale(t)

	Files = false

	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:   "Go",
		Filename:   "aaaa.go",
		Extension:  "go",
		Location:   "./",
		Lines:      1000,
		Code:       1000,
		Complexity: 1000,
	}
	inputChan <- &FileJob{
		Language:   "Go",
		Filename:   "bbbb.go",
		Extension:  "go",
		Location:   "./",
		Lines:      1000,
		Code:       1000,
		Complexity: 500,
	}
	close(inputChan)
	res := fileSummarizeLong(inputChan)

	// Aggregate is complexity 1500 / code 2000 * 100 = 75.00 for both the language and total rows.
	// The old buggy behaviour summed the per-file ratios (100.00 + 50.00 = 150.00).
	if !strings.Contains(res, "75.00") {
		t.Errorf("Expected aggregated Complexity/Lines of 75.00, got:\n%s", res)
	}
	if strings.Contains(res, "150.00") {
		t.Errorf("Complexity/Lines was summed across files instead of recomputed:\n%s", res)
	}
}

func TestFileSummarizeShort(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	res := fileSummarizeShort(inputChan)

	if !strings.Contains(res, `Language`) {
		t.Error("Expected Summary return", res)
	}
}

func TestFileSummarizeShortSort(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)

	sortBy := []string{"name", "line", "blank", "code", "comment"}

	Files = true
	for _, sort := range sortBy {
		SortBy = sort
		res := fileSummarizeShort(inputChan)

		if !strings.Contains(res, `Language`) {
			t.Error("Expected Summary return", res)
		}
	}
}

func TestFileSummarizeLongSort(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)

	sortBy := []string{"name", "line", "blank", "code", "comment"}

	Files = true
	for _, sort := range sortBy {
		SortBy = sort
		res := fileSummarizeLong(inputChan)

		if !strings.Contains(res, `Language`) {
			t.Error("Expected Summary return", res)
		}
	}
}

func TestGetTabularShortBreak(t *testing.T) {
	Ci = false
	r := getTabularShortBreak()

	if !strings.Contains(r, "─") {
		t.Errorf("Expected to have box line")
	}

	Ci = true
	r = getTabularShortBreak()

	if !strings.Contains(r, "-") {
		t.Errorf("Expected to have hyphen")
	}

	Ci = false
}

func TestGetTabularWideBreak(t *testing.T) {
	{
		Ci, HBorder = false, false
		r := getTabularWideBreak()
		if !strings.Contains(r, "─") {
			t.Errorf("Expected to have box line")
		}
	}
	{
		Ci, HBorder = false, true
		r := getTabularWideBreak()
		if strings.Contains(r, "─") {
			t.Errorf("Didn't expect to have box line")
		}
	}
	{
		Ci, HBorder = true, false
		r := getTabularWideBreak()
		if !strings.Contains(r, "-") {
			t.Errorf("Expected to have hyphen")
		}
	}
	{
		Ci, HBorder = true, true
		r := getTabularWideBreak()
		if strings.Contains(r, "-") {
			t.Errorf("Didn't expect to have hyphen")
		}
	}

	Ci, HBorder = false, false
}

func TestToHTML(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	res := toHtml(inputChan)

	if !strings.Contains(res, `<html lang="en">`) {
		t.Error("Expected to have HTML wrapper")
	}

	if !strings.Contains(res, "<th>Language</th>") {
		t.Error("html Language check failed")
	}
	if !strings.Contains(res, "<th>Files</th>") {
		t.Error("html Files check failed")
	}
	if !strings.Contains(res, "<th>Lines</th>") {
		t.Error("html Lines check failed")
	}
	if !strings.Contains(res, "<th>Blank</th>") {
		t.Error("html Blank check failed")
	}
	if !strings.Contains(res, "<th>Comment</th>") {
		t.Error("html Comment check failed")
	}
	if !strings.Contains(res, "<th>Code</th>") {
		t.Error("html Code check failed")
	}
	if !strings.Contains(res, "<th>Complexity</th>") {
		t.Error("html Complexity check failed")
	}
	if !strings.Contains(res, "<th>Bytes</th>") {
		t.Error("html Bytes check failed")
	}
	if !strings.Contains(res, "<th>Uloc</th>") {
		t.Error("html Uloc check failed")
	}
}

func TestToHTMLTable(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	res := toHtmlTable(inputChan)

	if strings.Contains(res, `<html lang="en">`) {
		t.Error("Expected to not have wrapper")
	}

	if !strings.Contains(res, `<table id="scc-table">`) {
		t.Error("Expected to have table element")
	}
}

// Language names and file paths are attacker/user controlled, so they have to be
// escaped or they break out of the cell and produce invalid HTML.
func TestToHTMLTableEscapesLanguageAndLocation(t *testing.T) {
	t.Cleanup(func() { Files = false })
	Files = true

	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language: `<script>alert("x")</script>`,
		Filename: "b&b.go",
		Location: `./a<b>&"c".go`,
	}
	close(inputChan)
	res := toHtmlTable(inputChan)

	if strings.Contains(res, "<script>") {
		t.Error("expected the language name to be escaped, got", res)
	}
	if !strings.Contains(res, `<th>&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt;</th>`) {
		t.Error("expected escaped language cell, got", res)
	}
	if !strings.Contains(res, `<td>./a&lt;b&gt;&amp;&#34;c&#34;.go</td>`) {
		t.Error("expected escaped location cell, got", res)
	}
}

func TestUnicodeAwareTrimAscii(t *testing.T) {
	tmp := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.md"
	res := unicodeAwareTrim(tmp, shortFormatFileTruncate)
	if res != "~aaaaaaaaaaaaaaaaaaaaaaa.md" {
		t.Error("expected ~aaaaaaaaaaaaaaaaaaaaaaa.md got", res)
	}
}

func TestUnicodeAwareTrimExactSizeAscii(t *testing.T) {
	tmp := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.md"
	res := unicodeAwareTrim(tmp, len(tmp))
	if res != tmp {
		t.Errorf("expected %s got %s", tmp, res)
	}
}

func TestUnicodeAwareTrimUnicode(t *testing.T) {
	tmp := "中文中文中文中文中文中文中文中文中文中文中文中文中文中文中文中文.md"
	res := unicodeAwareTrim(tmp, shortFormatFileTruncate)
	if res != "~文中文中文中文中文中文.md" {
		t.Error("expected ~文中文中文中文中文中文.md got", res)
	}
}

func TestUnicodeAwareRightPad(t *testing.T) {
	tmp := unicodeAwareRightPad("", 10)
	if runewidth.StringWidth(tmp) != 10 {
		t.Errorf("expected length of 10")
	}
}

func TestUnicodeAwareRightPadUnicode(t *testing.T) {
	tmp := unicodeAwareRightPad("中文", 10)
	if runewidth.StringWidth(tmp) != 10 {
		t.Errorf("expected length of 10")
	}
}

func BenchmarkUnicodeAwareTrimExactSizeAscii(b *testing.B) {
	tmp := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.md"
	for b.Loop() {
		res := unicodeAwareTrim(tmp, len(tmp))
		if res != tmp {
			b.Fatalf("expected %s got %s", tmp, res)
		}
	}
}

func BenchmarkUnicodeAwareTrimUnicode(b *testing.B) {
	tmp := "中文中文中文中文中文中文中文中文中文中文中文中文中文中文中文中文.md"
	for b.Loop() {
		res := unicodeAwareTrim(tmp, shortFormatFileTruncate)
		if res != "~文中文中文中文中文中文.md" {
			b.Fatalf("expected ~文中文中文中文中文中文.md got %s", res)
		}
	}
}

func BenchmarkUnicodeAwareRightPad(b *testing.B) {
	for b.Loop() {
		tmp := unicodeAwareRightPad("", 10)
		if runewidth.StringWidth(tmp) != 10 {
			b.Fatal("expected length of 10")
		}
	}
}

func BenchmarkUnicodeAwareRightPadUnicode(b *testing.B) {
	for b.Loop() {
		tmp := unicodeAwareRightPad("中文", 10)
		if runewidth.StringWidth(tmp) != 10 {
			b.Fatal("expected length of 10")
		}
	}
}

// When using columise  ~28726 ns/op
// When using optimised ~14293 ns/op
func BenchmarkFileSummerize(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		fileSummaryJobQueue := make(chan *FileJob, 1000)

		fileSummaryJobQueue <- &FileJob{
			Blank:      1,
			Bytes:      1,
			Code:       1,
			Comment:    1,
			Complexity: 1,
			Language:   "Go",
			Lines:      10,
		}
		fileSummaryJobQueue <- &FileJob{
			Blank:      2,
			Bytes:      2,
			Code:       2,
			Comment:    2,
			Complexity: 2,
			Language:   "Python",
			Lines:      20,
		}
		close(fileSummaryJobQueue)
		b.StartTimer()

		fileSummarize(fileSummaryJobQueue)
	}
}

func TestGetCSVFilesSortFunc(t *testing.T) {
	records := [][]string{
		// Language,Provider,Filename,Lines,Code,Comments,Blanks,Complexity,Bytes,ULOC
		{"Go", "/path/to/file", "go.go", "10", "10", "0", "1", "1", "1024", "0"},
		{"Python", "/path/to/file", "python.py", "20", "20", "1", "2", "2", "2048", "0"},
		{"C#", "/path/to/file", "csharp.cs", "30", "30", "2", "3", "3", "4096", "0"},
		{"C++", "/path/to/file", "cpp.cpp", "40", "40", "3", "4", "4", "8192", "0"},
	}
	testCases := []struct {
		sortBy   string
		expected []string
	}{
		{
			sortBy:   "names",
			expected: []string{"C++", "C#", "Go", "Python"},
		},
		{
			sortBy:   "langs",
			expected: []string{"C#", "C++", "Go", "Python"},
		},
		{
			sortBy:   "lines",
			expected: []string{"C++", "C#", "Python", "Go"},
		},
		{
			sortBy:   "code",
			expected: []string{"C++", "C#", "Python", "Go"},
		},
		{
			sortBy:   "comments",
			expected: []string{"C++", "C#", "Python", "Go"},
		},
		{
			sortBy:   "blanks",
			expected: []string{"C++", "C#", "Python", "Go"},
		},
		{
			sortBy:   "complexity",
			expected: []string{"C++", "C#", "Python", "Go"},
		},
		{
			sortBy:   "bytes",
			expected: []string{"C++", "C#", "Python", "Go"},
		},
		{
			sortBy:   "default",
			expected: []string{"C++", "C#", "Go", "Python"},
		},
	}
	for _, tc := range testCases {
		data := slices.Clone(records) // always use an unordered records
		slices.SortFunc(data, getCSVFilesSortFunc(tc.sortBy))
		sortedRecords := make([]string, 0, len(data))
		for i := range data {
			sortedRecords = append(sortedRecords, data[i][0])
		}
		if !slices.Equal(sortedRecords, tc.expected) {
			t.Errorf("sortBy: %s failed, expected: %v, got: %v", tc.sortBy, tc.expected, sortedRecords)
		}
	}
}

func TestToCSVFilesHeader(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)
	res := toCSVFiles(inputChan)
	header, _, _ := strings.Cut(res, "\n")
	const expected = "Language,Provider,Filename,Lines,Code,Comments,Blanks,Complexity,Bytes,ULOC"
	if header != expected {
		t.Errorf("check toCSVFiles header failed, expected: %v, got: %v", expected, header)
	}
}

func TestToCSVStreamHeader(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)

	originStdout := os.Stdout
	t.Cleanup(func() {
		os.Stdout = originStdout
	})
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	go func() {
		toCSVStream(inputChan)
		_ = w.Close()
	}()
	output, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	header, _, _ := strings.Cut(string(output), "\n")
	const expected = "Language,Provider,Filename,Lines,Code,Comments,Blanks,Complexity,Bytes,Uloc"
	if header != expected {
		t.Errorf("check toCSVStream header failed, expected: %v, got: %v", expected, header)
	}
}

func TestToJSONKeys(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)

	res := toJSON(inputChan)
	if !strings.Contains(res, `"Name":`) {
		t.Error("JSON Name check failed")
	}
	if !strings.Contains(res, `"Files":`) {
		t.Error("JSON Files check failed")
	}
	if !strings.Contains(res, `"Lines":`) {
		t.Error("JSON Lines check failed")
	}
	if !strings.Contains(res, `"Blank":`) {
		t.Error("JSON Blank check failed")
	}
	if !strings.Contains(res, `"Comment":`) {
		t.Error("JSON Comment check failed")
	}
	if !strings.Contains(res, `"Code":`) {
		t.Error("JSON Code check failed")
	}
	if !strings.Contains(res, `"Complexity":`) {
		t.Error("JSON Complexity check failed")
	}
	if !strings.Contains(res, `"Bytes":`) {
		t.Error("JSON Bytes check failed")
	}
	if !strings.Contains(res, `"ULOC":`) {
		t.Error("JSON Uloc check failed")
	}
}

func TestToJSON2Keys(t *testing.T) {
	inputChan := make(chan *FileJob, 1000)
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "bbbb.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	inputChan <- &FileJob{
		Language:           "Go",
		Filename:           "aaaa.go",
		Extension:          "go",
		Location:           "./",
		Bytes:              1000,
		Lines:              1000,
		Code:               1000,
		Comment:            1000,
		Blank:              1000,
		Complexity:         1000,
		WeightedComplexity: 1000,
		Binary:             false,
	}
	close(inputChan)

	res := toJSON2(inputChan)
	if !strings.Contains(res, `"Name":`) {
		t.Error("JSON2 Name check failed")
	}
	if !strings.Contains(res, `"Files":`) {
		t.Error("JSON2 Files check failed")
	}
	if !strings.Contains(res, `"Lines":`) {
		t.Error("JSON2 Lines check failed")
	}
	if !strings.Contains(res, `"Blank":`) {
		t.Error("JSON2 Blank check failed")
	}
	if !strings.Contains(res, `"Comment":`) {
		t.Error("JSON2 Comment check failed")
	}
	if !strings.Contains(res, `"Code":`) {
		t.Error("JSON2 Code check failed")
	}
	if !strings.Contains(res, `"Complexity":`) {
		t.Error("JSON2 Complexity check failed")
	}
	if !strings.Contains(res, `"Bytes":`) {
		t.Error("JSON2 Bytes check failed")
	}
	if !strings.Contains(res, `"ULOC":`) {
		t.Error("JSON2 Uloc check failed")
	}
	if !strings.Contains(res, `"languageSummary":`) {
		t.Error("JSON2 languageSummary check failed")
	}
	if !strings.Contains(res, `"estimatedCost":`) {
		t.Error("JSON2 estimatedCost check failed")
	}
	if !strings.Contains(res, `"estimatedScheduleMonths":`) {
		t.Error("JSON2 estimatedScheduleMonths check failed")
	}
	if !strings.Contains(res, `"estimatedPeople":`) {
		t.Error("JSON2 estimatedPeople check failed")
	}
}

// unicodeAwareTrimOneAtATime is what unicodeAwareTrim used to be, kept as the
// oracle the rewritten one is checked against. It removes a rune at a time from
// the front and asks the width again after each.
func unicodeAwareTrimOneAtATime(tmp string, size int) string {
	r := []rune(tmp)

	if len(r) > size {
		for runewidth.StringWidth(tmp) > size {
			r = r[1:]
			tmp = string(r)
		}

		tmp = "~" + strings.TrimSpace(tmp)
	}

	return tmp
}

func TestUnicodeAwareTrimMatchesOneAtATime(t *testing.T) {
	inputs := []string{
		"",
		"a",
		"abc",
		"a/very/ordinary/looking/path/to/some/file.go",
		"drivers/gpu/drm/amd/display/dc/dml2/dml21/src/dml2_core/dml2_core_dcn4_calcs.c",
		"文中文中文中文中文中文中文中文中",
		"a文b中c文d中e",
		"éééééééééééééééééééé",
		"ｆｕｌｌｗｉｄｔｈｆｉｌｅｎａｍｅ.go",
		"   leading and trailing   ",
		"🙂🙂🙂🙂🙂🙂🙂🙂🙂🙂",
		"mixed🙂文a b/c   ",
		"👨\u200d👩\u200d👧\u200d👦",
		"👨\u200d👩\u200d👧\u200d👦/src/main.go",
		"a/👍🏽/b.go",
		"🏳️\u200d🌈🏳️\u200d🌈/x.go",
		strings.Repeat("x", 200),
		strings.Repeat("文", 60),
	}

	for _, in := range inputs {
		for size := 0; size <= 40; size++ {
			want := unicodeAwareTrimOneAtATime(in, size)
			got := unicodeAwareTrim(in, size)
			if got != want {
				t.Errorf("unicodeAwareTrim(%q, %d) = %q, one at a time gives %q", in, size, got, want)
			}
		}
	}
}
