// SPDX-License-Identifier: MIT

package processor

import (
	"testing"
)

func TestCountStatsDotGlobStringNotComment(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "DOT",
	}

	fileJob.SetContent(`digraph G {
  a [label="src/*"];
  b [label="still real code"];
  a -> b;
}`)

	CountStats(&fileJob)

	if fileJob.Lines != 5 {
		t.Errorf("Expected 5 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 5 {
		t.Errorf("Expected 5 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 0 {
		t.Errorf("Expected 0 comments got %d", fileJob.Comment)
	}
	if fileJob.Blank != 0 {
		t.Errorf("Expected 0 blanks got %d", fileJob.Blank)
	}
}

func TestCountStatsDotEscapedQuoteInString(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "DOT",
	}

	fileJob.SetContent(`digraph G {
  a [label="say \"hi\" /*"];
  b [label="x"];
}`)

	CountStats(&fileJob)

	if fileJob.Code != 4 {
		t.Errorf("Expected 4 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 0 {
		t.Errorf("Expected 0 comments got %d", fileJob.Comment)
	}
}

func TestCountStatsDotRealCommentsStillCounted(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "DOT",
	}

	fileJob.SetContent(`digraph G {
  a [label="x"];
  // line comment
  /* block
     comment */
  b [label="y"];
}`)

	CountStats(&fileJob)

	if fileJob.Code != 4 {
		t.Errorf("Expected 4 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 3 {
		t.Errorf("Expected 3 comments got %d", fileJob.Comment)
	}
}
