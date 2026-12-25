// SPDX-License-Identifier: MIT

package processor

import (
	"testing"
)

func TestCountStatsBatchAtRemComment(t *testing.T) {
	ProcessConstants()

	// The opening of the gradlew.bat that Gradle generates.
	fileJob := FileJob{Language: "Batch"}
	fileJob.SetContent(`@rem
@rem Copyright 2015 the original author or authors.
@rem

@if "%DEBUG%"=="" @echo off
@rem Set local scope for the variables with windows NT shell
if "%OS%"=="Windows_NT" setlocal
  @REM indented and upper case
set DIRNAME=%~dp0`)

	CountStats(&fileJob)

	if fileJob.Lines != 9 {
		t.Errorf("Expected 9 lines got %d", fileJob.Lines)
	}
	if fileJob.Code != 3 {
		t.Errorf("Expected 3 code got %d", fileJob.Code)
	}
	if fileJob.Comment != 5 {
		t.Errorf("Expected 5 comments got %d", fileJob.Comment)
	}
	if fileJob.Blank != 1 {
		t.Errorf("Expected 1 blank got %d", fileJob.Blank)
	}
}

func TestCountStatsBatchAtRemIsAWord(t *testing.T) {
	ProcessConstants()

	for _, content := range []string{
		"@remove.cmd /Q file.txt",
		"@REMOTE.exe",
		"@echo off",
	} {
		fileJob := FileJob{Language: "Batch"}
		fileJob.SetContent(content)

		CountStats(&fileJob)

		if fileJob.Code != 1 || fileJob.Comment != 0 {
			t.Errorf("%q: expected 1 code and 0 comments got %d code and %d comments", content, fileJob.Code, fileJob.Comment)
		}
	}
}
