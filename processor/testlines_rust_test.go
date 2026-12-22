// SPDX-License-Identifier: MIT

package processor

import (
	"strings"
	"testing"
)

func TestRustCfgIsTest(t *testing.T) {
	cases := []struct {
		arguments string
		want      bool
	}{
		{`(test)`, true},
		{`( test )`, true},
		{`(all(test, unix))`, true},
		{`(all(unix, test))`, true},
		{`(all(test, feature = "std"))`, true},
		{`(all(unix, any(test)))`, true},
		{`(all(any(test, test), unix))`, true},
		{`(all(not(feature = "x"), test))`, true},

		// Code that ships and is also built for the tests is not a test.
		{`(any(test, feature = "std"))`, false},
		{`(any(test, target_os = "android"))`, false},
		{`(any(unix, all(test, windows)))`, false},
		{`(not(test))`, false},
		{`(all(not(test), unix))`, false},
		{`(not(not(test)))`, false},

		// The word in a value, or as part of another word, is not the predicate.
		{`(feature = "test")`, false},
		{`(feature = "a)b, test")`, false},
		{`(msrv_test)`, false},
		{`(testing)`, false},
		{`(test = "x")`, false},
		{`(unix)`, false},
		{`(any())`, false},
		{`(all())`, false},
		{`()`, false},
		{``, false},
		{`(`, false},
		{`(all(test`, false},
	}

	for _, c := range cases {
		if got := rustCfgIsTest([]byte(c.arguments)); got != c.want {
			t.Errorf("rustCfgIsTest(%q) = %t, want %t", c.arguments, got, c.want)
		}
	}
}

func TestRustAttributeIsTest(t *testing.T) {
	cases := []struct {
		body string
		want bool
	}{
		{`cfg(test)`, true},
		{` cfg ( test ) `, true},
		{`test`, true},
		{`tokio::test`, true},
		{`tokio::test(flavor = "multi_thread")`, true},
		{`rstest`, true},
		{`test_case(1, 2)`, true},
		{`wasm_bindgen_test`, true},

		{`cfg(not(test))`, false},
		{`cfg_attr(test, derive(Debug))`, false},
		{`derive(Debug)`, false},
		{`doc = "run the test"`, false},
		{`inline`, false},
		{`bench`, false},
		{`attest`, false},
		{`contest`, false},
		{``, false},
	}

	for _, c := range cases {
		if got := rustAttributeIsTest([]byte(c.body)); got != c.want {
			t.Errorf("rustAttributeIsTest(%q) = %t, want %t", c.body, got, c.want)
		}
	}
}

// rustTestsCases are Rust sources with the lines of code their inline tests
// take up. Each one is small enough to count by hand, and the comment on it
// says which lines the figure is made of.
var rustTestsCases = []struct {
	name   string
	source string
	want   int64
}{
	{
		name: "no tests at all",
		source: `pub fn add(a: i32, b: i32) -> i32 {
    a + b
}
`,
		want: 0,
	},
	{
		// The attribute, the module line, the use, the test of four lines
		// and the closing brace. The comment and the blanks are not code.
		name: "a test module",
		source: `pub fn add(a: i32, b: i32) -> i32 {
    a + b
}

#[cfg(test)]
mod tests {
    use super::*;

    // checks the sum
    #[test]
    fn adds() {
        assert_eq!(add(1, 2), 3);
    }
}
`,
		want: 8,
	},
	{
		name: "code after the test module is not a test",
		source: `#[cfg(test)]
mod tests {
    #[test]
    fn works() {}
}

pub fn after() -> i32 {
    42
}
`,
		want: 5,
	},
	{
		// Braces in strings, raw strings, characters and comments do not
		// open or close anything, and a lifetime is not a character. All
		// thirteen lines of the module but its two comments, and not the
		// function after it.
		name: "braces that are not brackets",
		source: `#[cfg(test)]
mod tests {
    fn tricky<'a>(s: &'a str) -> &'a str {
        let a = "}}}";
        let b = r#"}"}"#;
        let c = '}';
        let d = '\'';
        let e = b'}';
        // }
        /* } /* } */ } */
        s
    }
}

pub fn after() {}
`,
		want: 11,
	},
	{
		// What looks like an attribute inside a string or a comment is text.
		name: "attributes that are not attributes",
		source: `pub fn fake() -> &'static str {
    // #[cfg(test)]
    /* #[test] */
    let a = "#[cfg(test)] mod x { }";
    r#"#[test] fn nope() { "#
}
`,
		want: 0,
	},
	{
		// The attribute and the one line it is on, three times over.
		name: "a module in another file, an import and a constant",
		source: `#[cfg(test)]
mod tests;

#[cfg(test)]
use std::fmt::Debug;

#[cfg(test)]
const LIMIT: [u8; 2] = [1, 2];

pub fn real() {}
`,
		want: 6,
	},
	{
		// A where clause puts commas outside every bracket and ends nothing.
		name: "a generic function with a where clause",
		source: `#[cfg(test)]
pub(crate) fn helper<A, B>(a: A, b: B) -> (A, B)
where
    A: Clone,
    B: Clone,
{
    (a, b)
}

pub fn real() {}
`,
		want: 8,
	},
	{
		// Two lines for the field, and the fields after it are not tests.
		name: "a field of a struct",
		source: `pub struct Thing {
    name: String,
    #[cfg(test)]
    probe: HashMap<String, u32>,
    count: usize,
}
`,
		want: 2,
	},
	{
		name: "the last variant of an enum",
		source: `pub enum Kind {
    One,
    #[cfg(test)]
    Fake
}

pub fn real() {}
`,
		want: 2,
	},
	{
		// Four lines for the test block, and the not(test) one is the program.
		name: "a block inside a function",
		source: `pub fn pick() -> bool {
    #[cfg(test)]
    {
        true
    }
    #[cfg(not(test))]
    {
        false
    }
}
`,
		want: 4,
	},
	{
		name: "a test function outside a test module",
		source: `pub fn plain() -> i32 {
    1
}

#[tokio::test(flavor = "multi_thread")]
async fn runs() {
    assert!(true);
}

#[cfg_attr(test, derive(Debug))]
pub struct NotATest {
    x: u8,
}
`,
		want: 4,
	},
	{
		name: "more attributes between the test attribute and the item",
		source: `#[cfg(test)]
#[derive(Debug, PartialEq)]
#[allow(dead_code)]
pub struct Fixture {
    x: u8,
}

pub fn real() {}
`,
		want: 6,
	},
	{
		// An inner attribute at the top of a file covers the whole file.
		name: "a whole file of tests",
		source: `//! test only
#![cfg(test)]

use super::*;

fn helper() -> u8 {
    3
}
`,
		want: 5,
	},
	{
		// An inner attribute covers the module it is in, to its closing brace.
		name: "an inner attribute in a module",
		source: `mod checks {
    #![cfg(test)]

    fn helper() -> u8 {
        3
    }
}

pub fn real() {}
`,
		want: 4,
	},
	{
		name: "code built for tests and for something else",
		source: `#[cfg(any(test, feature = "std"))]
pub fn shared() -> u8 {
    1
}
`,
		want: 0,
	},
	{
		// A second item starting on the line the first one ended on is not
		// counted twice.
		name: "two items on one line",
		source: `#[cfg(test)] fn a() {} #[cfg(test)] fn b() {
    let x = 1;
}
`,
		want: 3,
	},
	{
		name:   "windows line endings",
		source: "pub fn real() {}\r\n\r\n#[cfg(test)]\r\nmod tests {\r\n    #[test]\r\n    fn works() {}\r\n}\r\n",
		want:   5,
	},
	{
		name:   "no newline at the end of the file",
		source: "pub fn real() {}\n#[cfg(test)]\nmod tests {\n    fn works() {}\n}",
		want:   4,
	},
}

func TestRustInlineTests(t *testing.T) {
	withTests(t)

	prev := SpecialisedCounters
	t.Cleanup(func() { SpecialisedCounters = prev })

	// The regions are counted by whichever loop counts the file, so the
	// figure has to hold for the Rust counter and for the generic loop.
	for _, specialised := range []bool{true, false} {
		SpecialisedCounters = specialised

		for _, c := range rustTestsCases {
			job := countedJob("Rust", "src/lib.rs", c.source)
			if job.Tests != c.want {
				t.Errorf("%s (specialised counter %t): Tests = %d, want %d", c.name, specialised, job.Tests, c.want)
			}
			if job.Tests > job.Code {
				t.Errorf("%s (specialised counter %t): Tests = %d is more than Code = %d", c.name, specialised, job.Tests, job.Code)
			}
		}
	}
}

// The scanner only runs for Rust, and stands down for a file its path already
// made a test of.
func TestRustInlineTestsOnlyForRust(t *testing.T) {
	withTests(t)

	source := rustTestsCases[1].source

	if job := countedJob("Go", "src/lib.go", source); job.Tests != 0 {
		t.Errorf("a Go file was read for Rust attributes: Tests = %d", job.Tests)
	}

	if job := countedJob("Rust", "tests/integration.rs", source); job.Tests != job.Code {
		t.Errorf("a Rust file under tests/: Tests = %d, want all of Code = %d", job.Tests, job.Code)
	}
}

// A file cut off anywhere, in the middle of a string, a comment or an
// attribute, has to be read without a panic and without counting more tests
// than there is code.
func TestRustInlineTestsSurvivesTruncation(t *testing.T) {
	withTests(t)

	var sources []string
	for _, c := range rustTestsCases {
		sources = append(sources, c.source)
	}
	sources = append(sources,
		"#",
		"#!",
		"#[",
		"#![",
		"#[cfg(test)]",
		"#[cfg(test)]\n'",
		"#[cfg(test)]\n'\\",
		"#[cfg(test)]\nr#\"",
		"#[cfg(test)]\n/*/*",
		"#[cfg(test)] > , < ; }",
		"}}}} #[cfg(test)] ]]]] ))))",
		"#[cfg(test)]\nfn f() -> u8 { 1 } // test\n",
	)

	for _, source := range sources {
		for cut := 0; cut <= len(source); cut++ {
			prefix := source[:cut]
			job := countedJob("Rust", "src/lib.rs", prefix)
			if job.Tests > job.Code || job.Tests < 0 {
				t.Fatalf("Tests = %d with Code = %d for %q", job.Tests, job.Code, prefix)
			}
		}
	}
}

func TestRustInlineTestsNeedsTheWord(t *testing.T) {
	job := &FileJob{Language: "Rust", Content: []byte("#[cfg(unix)]\nfn f() {}\n")}
	if got := rustInlineTests(job); got != 0 {
		t.Errorf("rustInlineTests = %d for a file that never says test", got)
	}
}

func TestRustSkipLiteral(t *testing.T) {
	cases := []struct {
		source string
		want   string
	}{
		{`// a comment` + "\nrest", "\nrest"},
		{`/* a /* nested */ comment */rest`, "rest"},
		{`"a \" string"rest`, "rest"},
		{`'a'rest`, "rest"},
		{`'\''rest`, "rest"},
		{`'\u{1F600}'rest`, "rest"},
		{`'é'rest`, "rest"},
		// A lifetime opens nothing, so only its tick is stepped over.
		{`'a, 'b>`, "a, 'b>"},
		{`'static str`, "static str"},
		{`/ 2`, " 2"},
	}

	for _, c := range cases {
		end := rustSkipLiteral([]byte(c.source), 0)
		if got := c.source[end:]; got != c.want {
			t.Errorf("rustSkipLiteral(%q) left %q, want %q", c.source, got, c.want)
		}
	}

	// The raw string is found from its quote, with the r and hashes behind it.
	raw := `r##"a "# b"##rest`
	quote := strings.IndexByte(raw, '"')
	if got := raw[rustSkipLiteral([]byte(raw), quote):]; got != "rest" {
		t.Errorf("raw string left %q, want %q", got, "rest")
	}

	// A name that happens to end in r does not make the quote raw.
	if _, isRaw := rustRawPrefix([]byte(`for"x"`), 3); isRaw {
		t.Error(`the quote in for"x" was read as a raw string`)
	}
	if _, isRaw := rustRawPrefix([]byte(`br"x"`), 2); !isRaw {
		t.Error(`the quote in br"x" was not read as a raw string`)
	}
}
