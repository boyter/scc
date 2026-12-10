// SPDX-License-Identifier: MIT

package processor

import (
	"testing"
)

func TestCountStatsVarnishGlobStringNotComment(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`sub vcl_recv {
  if (req.url ~ "^/static/*") {
    return (pass);
  }
  set req.http.X-Done = "yes";
}`)

	CountStats(&fileJob)

	if fileJob.Lines != 6 {
		t.Errorf("Expected 6 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 6 {
		t.Errorf("Expected 6 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 0 {
		t.Errorf("Expected 0 comments got %d", fileJob.Comment)
	}
	if fileJob.Blank != 0 {
		t.Errorf("Expected 0 blanks got %d", fileJob.Blank)
	}
}

func TestCountStatsVarnishQuotedBlockOpenerNotComment(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`set req.http.X-Glob = "x/*y";
set req.http.X-A = "a";
set req.http.X-B = "b";`)

	CountStats(&fileJob)

	if fileJob.Lines != 3 {
		t.Errorf("Expected 3 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 3 {
		t.Errorf("Expected 3 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 0 {
		t.Errorf("Expected 0 comments got %d", fileJob.Comment)
	}
}

func TestCountStatsVarnishLongStringNotComment(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`synthetic({"a " b /* c"});
# real comment
set req.http.X-Done = "yes";`)

	CountStats(&fileJob)

	if fileJob.Lines != 3 {
		t.Errorf("Expected 3 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 2 {
		t.Errorf("Expected 2 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 1 {
		t.Errorf("Expected 1 comments got %d", fileJob.Comment)
	}
}

func TestCountStatsVarnishBackslashEndsString(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`set req.http.X-Path = "C:\";
# real comment
set req.http.X-Done = "yes";`)

	CountStats(&fileJob)

	if fileJob.Lines != 3 {
		t.Errorf("Expected 3 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 2 {
		t.Errorf("Expected 2 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 1 {
		t.Errorf("Expected 1 comments got %d", fileJob.Comment)
	}
}

func TestCountStatsVarnishLongStringBackslashEnds(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`synthetic({"C:\"});
# real comment
set req.http.X-Done = "yes";`)

	CountStats(&fileJob)

	if fileJob.Lines != 3 {
		t.Errorf("Expected 3 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 2 {
		t.Errorf("Expected 2 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 1 {
		t.Errorf("Expected 1 comments got %d", fileJob.Comment)
	}
}

func TestCountStatsVarnishTripleQuoteString(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`synthetic("""a " b /* c""");
# real comment
set req.http.X-Done = "yes";`)

	CountStats(&fileJob)

	if fileJob.Lines != 3 {
		t.Errorf("Expected 3 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 2 {
		t.Errorf("Expected 2 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 1 {
		t.Errorf("Expected 1 comments got %d", fileJob.Comment)
	}
}

func TestCountStatsVarnishTripleQuoteBackslashEnds(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`synthetic("""C:\""");
# real comment
set req.http.X-Done = "yes";`)

	CountStats(&fileJob)

	if fileJob.Lines != 3 {
		t.Errorf("Expected 3 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 2 {
		t.Errorf("Expected 2 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 1 {
		t.Errorf("Expected 1 comments got %d", fileJob.Comment)
	}
}

func TestCountStatsVarnishTripleQuoteMultiLineStartsWithQuote(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`synthetic(""""a
# not a comment""");
set req.http.X-Done = "yes";`)

	CountStats(&fileJob)

	if fileJob.Lines != 3 {
		t.Errorf("Expected 3 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 3 {
		t.Errorf("Expected 3 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 0 {
		t.Errorf("Expected 0 comments got %d", fileJob.Comment)
	}
}

func TestCountStatsVarnishLongStringContainsBrace(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Varnish Configuration",
	}

	fileJob.SetContent(`synthetic({"a } b /* c"});
# real comment
set req.http.X-Done = "yes";`)

	CountStats(&fileJob)

	if fileJob.Lines != 3 {
		t.Errorf("Expected 3 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 2 {
		t.Errorf("Expected 2 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 1 {
		t.Errorf("Expected 1 comments got %d", fileJob.Comment)
	}
}
