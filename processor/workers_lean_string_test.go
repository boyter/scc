// SPDX-License-Identifier: MIT

package processor

import (
	"testing"
)

func countLean(content string) FileJob {
	ProcessConstants()
	fileJob := FileJob{
		Language: "Lean",
	}
	fileJob.SetContent(content)
	CountStats(&fileJob)
	return fileJob
}

func checkLean(t *testing.T, fileJob FileJob, lines, code, comment, blank int64) {
	t.Helper()
	if fileJob.Lines != lines {
		t.Errorf("Expected %d lines got %d", lines, fileJob.Lines)
	}
	if fileJob.Code != code {
		t.Errorf("Expected %d code got %d", code, fileJob.Code)
	}
	if fileJob.Comment != comment {
		t.Errorf("Expected %d comments got %d", comment, fileJob.Comment)
	}
	if fileJob.Blank != blank {
		t.Errorf("Expected %d blanks got %d", blank, fileJob.Blank)
	}
}

func TestCountStatsLeanStringNotNestedComment(t *testing.T) {
	checkLean(t, countLean(`def path := "a/-b"
def x := 1
def y := 2
-- real comment`), 4, 3, 1, 0)
}

func TestCountStatsLeanInterpolatedStringNotNestedComment(t *testing.T) {
	checkLean(t, countLean(`def msg := s!"a/-b {x}"
def x := 1
def y := 2`), 3, 3, 0, 0)
}

func TestCountStatsLeanEscapedQuoteInString(t *testing.T) {
	checkLean(t, countLean(`def a := "q\"/-"
def b := 1
def c := 2`), 3, 3, 0, 0)
}

func TestCountStatsLeanCharLiteralQuote(t *testing.T) {
	checkLean(t, countLean(`def q := '"'
def b := "/-"
def c := 2`), 3, 3, 0, 0)
}

func TestCountStatsLeanRawStringEndingInBackslash(t *testing.T) {
	checkLean(t, countLean("def a := r\"C:\\\" /- start\n"+
		"def b := 1\n"+
		"-/\n"+
		"def c := 2"), 4, 2, 2, 0)
}

func TestCountStatsLeanHashRawStringEndingInBackslash(t *testing.T) {
	checkLean(t, countLean("def a := r#\"C:\\\"# /- start\n"+
		"def b := 1\n"+
		"-/\n"+
		"def c := 2"), 4, 2, 2, 0)
}

func TestCountStatsLeanHashRawStringHoldsQuote(t *testing.T) {
	checkLean(t, countLean("def a := r#\"x\"/-y\"#\n"+
		"def b := 1"), 2, 2, 0, 0)
}

func TestCountStatsLeanNestedCommentStillWorks(t *testing.T) {
	checkLean(t, countLean(`/- outer
/- inner -/
still comment -/
def x := 1
/- one line -/
def y := "ok"`), 6, 2, 4, 0)
}

func TestCountStatsLeanCommentContainingQuote(t *testing.T) {
	checkLean(t, countLean(`/- a " quote -/
-- another " quote
def x := 1`), 3, 1, 2, 0)
}
