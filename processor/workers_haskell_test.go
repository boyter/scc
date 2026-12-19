// SPDX-License-Identifier: MIT

package processor

import "testing"

// Haskell had no quotes, so a comment opener inside a string literal opened
// a real comment. "{-" in a string swallowed every line after it up to the
// next -}, or the rest of the file, as comments.
func TestCountStatsHaskellStrings(t *testing.T) {
	ProcessConstants()

	for _, test := range []struct {
		name    string
		content string
		code    int64
		comment int64
	}{
		{
			name:    "block comment opener in a string",
			content: "main = do\n  putStrLn \"{- not a comment\"\n  putStrLn \"hello\"\n  print 1\n-- a comment\n",
			code:    4,
			comment: 1,
		},
		{
			// '"' and '\"' are the double quote character, not the start of
			// a string. A lone ' stays code: it also ends names such as x'.
			name:    "double quote character literals",
			content: "q = '\"'\n-- a comment\ne = '\\\"'\n{- another -}\nf x' = x'\n",
			code:    3,
			comment: 2,
		},
	} {
		fileJob := FileJob{Language: "Haskell"}
		fileJob.SetContent(test.content)

		CountStats(&fileJob)

		if fileJob.Code != test.code {
			t.Errorf("%s: expected %d code got %d", test.name, test.code, fileJob.Code)
		}
		if fileJob.Comment != test.comment {
			t.Errorf("%s: expected %d comments got %d", test.name, test.comment, fileJob.Comment)
		}
	}
}

func TestLiterateHaskell(t *testing.T) {
	ProcessConstants()
	for _, tc := range []struct {
		name                  string
		input                 string
		code, comments, blank int64
	}{
		{"Bird.lhs", "Notes\n\n> module Bird where\n> bird = 2\n", 2, 1, 1},
		{"Across.lhs", "Intro\n\n> {-\n\nMore text\n\n> comment -}\n> main=1\n", 1, 6, 1},
		{"Block.lhs", "Notes\r\n\\begin{code}\r\nmodule Block where\r\nblock = 3\r\n\\end{code}", 2, 3, 0},
		{"Mixed.LHS", "  > prose\n\n> -- note\n>\n> x = \"{-\"\n> {- nested {- x -} -}\n> y = 2", 2, 3, 2},
		{"Plain.hs", "module Plain where\nplain = 1\n", 2, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			langs, ext := DetectLanguage(tc.name)
			if len(langs) != 1 || langs[0] != "Haskell" {
				t.Fatalf("detected %v, want Haskell", langs)
			}
			for _, classify := range []bool{false, true} {
				job := FileJob{Language: langs[0], Extension: ext, ClassifyContent: classify}
				job.SetContent(tc.input)
				CountStats(&job)
				if job.Code != tc.code || job.Comment != tc.comments || job.Blank != tc.blank || job.Lines != tc.code+tc.comments+tc.blank {
					t.Errorf("classify=%t: got %d code, %d comments, %d blanks, %d total", classify, job.Code, job.Comment, job.Blank, job.Lines)
				}
				if string(job.Content) != tc.input {
					t.Error("source bytes changed")
				}
			}
		})
	}
}

func TestOverriddenHaskellSkipsLiterateRules(t *testing.T) {
	ProcessConstants()
	clearOverrideFlag(t, "Haskell")
	customOverriddenNames["Haskell"] = true
	job := FileJob{Language: "Haskell", Extension: "lhs"}
	job.SetContent("plain = 1\n")
	CountStats(&job)
	if job.Code != 1 || job.Comment != 0 {
		t.Fatalf("got %d code, %d comments", job.Code, job.Comment)
	}
}
