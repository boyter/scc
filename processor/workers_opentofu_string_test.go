// SPDX-License-Identifier: MIT

package processor

import (
	"testing"
)

// OpenTofu uses the same HCL syntax as Terraform but shipped with an empty
// quotes list, so the /* in a string such as "arn:aws:s3:::bucket/*" opened a
// block comment that ran to the next */ (or to EOF), counting every following
// line as a comment.

func TestCountStatsOpenTofuGlobStringNotComment(t *testing.T) {
	ProcessConstants()
	fileJob := FileJob{
		Language: "OpenTofu",
	}

	fileJob.SetContent(`resource "aws_iam_policy" "read" {
  resources = ["arn:aws:s3:::bucket/*"]
}
output "result" {
  value = "still real code"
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
