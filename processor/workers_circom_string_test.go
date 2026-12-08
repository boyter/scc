// SPDX-License-Identifier: MIT

package processor

import (
	"testing"
)

func TestCountStatsCircomStringNotComment(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Circom",
	}

	fileJob.SetContent(`template T() {
  signal input a;
  log("a/*b");
  signal output b;
  b <== a;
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

func TestCountStatsCircomIncludeStringNotComment(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Circom",
	}

	fileJob.SetContent(`include "lib/*x.circom";
signal input a;
// real comment`)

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

func TestCountStatsCircomBackslashEndsString(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Circom",
	}

	fileJob.SetContent(`template T() {
  log("C:\");
  // real comment
  signal input a;
}`)

	CountStats(&fileJob)

	if fileJob.Lines != 5 {
		t.Errorf("Expected 5 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 4 {
		t.Errorf("Expected 4 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 1 {
		t.Errorf("Expected 1 comments got %d", fileJob.Comment)
	}
}
