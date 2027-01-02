// SPDX-License-Identifier: MIT

package processor

import (
	"slices"
	"strings"
	"testing"
)

func TestDetectLanguage(t *testing.T) {
	ProcessConstants()
	AllowListExtensions = []string{"css"}
	_, ext := DetectLanguage("example.black.css")

	if ext != "css" {
		t.Error("Expected css got", ext)
	}
	AllowListExtensions = []string{}
}

func TestDetectLanguageMojoExtensions(t *testing.T) {
	ProcessConstants()

	tests := map[string]string{
		"example.mojo": "mojo",
		"example.🔥":    "🔥",
	}
	for filename, wantExtension := range tests {
		possible, extension := DetectLanguage(filename)
		if extension != wantExtension {
			t.Errorf("DetectLanguage(%q) extension = %q, want %q", filename, extension, wantExtension)
		}
		if !slices.Contains(possible, "Mojo") {
			t.Errorf("DetectLanguage(%q) languages = %v, want Mojo", filename, possible)
		}
	}
}

func TestDetectSheBangEmpty(t *testing.T) {
	ProcessConstants()

	x, y := DetectSheBang([]byte{})

	if x != "" || y == nil {
		t.Error("Expected no match got", x)
	}

	x, y = DetectSheBang(nil)

	if x != "" || y == nil {
		t.Error("Expected no match got", x)
	}
}

func TestDetectSheBangPerl(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/perl",
		"#!  /usr/bin/perl",
		"#!/usr/bin/perl -w",
		"#!/usr/bin/env perl",
		"#!  /usr/bin/env   perl",
		"#!/usr/bin/env perl -w",
		"#!  /usr/bin/env   perl   -w",
		"#!/opt/local/bin/perl",
		"#!/usr/bin/perl5",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "Perl" || y != nil {
			t.Error("Expected Perl match got", x, "for", c)
		}
	}
}

func TestDetectSheBangPhp(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/php5",
		"#!/usr/bin/php",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "PHP" || y != nil {
			t.Error("Expected PHP match got", x)
		}
	}
}

func TestDetectSheBangPython(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/python",
		"#!/usr/bin/python2",
		"#!/usr/bin/python3",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "Python" || y != nil {
			t.Error("Expected Python match got", x)
		}
	}
}

func TestDetectSheBangAWK(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/awk",
		"#!/usr/bin/gawk",
		"#!/usr/bin/mawk",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "AWK" || y != nil {
			t.Error("Expected AWK match got", x)
		}
	}
}

func TestDetectSheBangCsh(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/bin/csh",
		"#!/bin/tcsh",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "C Shell" || y != nil {
			t.Error("Expected C Shell match got", x)
		}
	}
}

func TestDetectSheBangD(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/env rdmd",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "D" || y != nil {
			t.Error("Expected D match got", x)
		}
	}
}

func TestDetectSheBangNode(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/env node",
		"#!/usr/bin/node",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "JavaScript" || y != nil {
			t.Error("Expected JavaScript match got", x)
		}
	}
}

func TestDetectSheBangLisp(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/env sbcl",
		"#!/usr/bin/sbcl",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "Lisp" || y != nil {
			t.Error("Expected Lisp match got", x)
		}
	}
}

func TestDetectSheBangRacket(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/env racket",
		"#!/usr/bin/racket",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "Racket" || y != nil {
			t.Error("Expected Racket match got", x)
		}
	}
}

func TestDetectSheBangFish(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/env fish",
		"#!/usr/bin/fish",
		"#!/bin/fish",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "Fish" || y != nil {
			t.Error("Expected Fish match got", x)
		}
	}
}

func TestDetectSheBangShell(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/env sh",
		"#!/bin/sh",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "Shell" || y != nil {
			t.Error("Expected Shell match got", x)
		}
	}
}

func TestDetectSheBangRuby(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/env ruby",
		"#!/usr/bin/ruby",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "Ruby" || y != nil {
			t.Error("Expected Ruby match got", x)
		}
	}
}

func TestDetectSheBangLua(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/env lua",
		"#!/usr/bin/lua",
	}

	for _, c := range cases {
		x, y := DetectSheBang([]byte(c))

		if x != "Lua" || y != nil {
			t.Error("Expected Lua match got", x)
		}
	}
}

func TestDetectSheBangMultiple(t *testing.T) {
	ProcessConstants()

	x, y := DetectSheBang([]byte(`#!/python/perl/ruby`))

	if x != "Ruby" || y != nil {
		t.Error("Expected Ruby match got", x)
	}
}

func TestDetectSheBangMultipleNewLine(t *testing.T) {
	ProcessConstants()

	data := `#!/python/perl/ruby
python perl fish`
	x, y := DetectSheBang([]byte(data))

	if x != "Ruby" || y != nil {
		t.Error("Expected Ruby match got", x)
	}
}

func TestScanSheBang(t *testing.T) {
	cases := []string{
		"#!/usr/bin/perl",
		"#!  /usr/bin/perl",
		"#!/usr/bin/perl -w",
		"#!/usr/bin/env perl",
		"#!  /usr/bin/env   perl",
		"#!/usr/bin/env perl -w",
		"#!  /usr/bin/env   perl   -w",
		"#!/opt/local/bin/perl",
	}

	for _, c := range cases {
		r, _ := scanForSheBang([]byte(c))

		if r != "perl" {
			t.Errorf("Expected 'perl' got '%s' for %s", r, c)
		}
	}
}

func TestDetectSheBangEnvSplitString(t *testing.T) {
	ProcessConstants()

	cases := map[string]string{
		"#!/usr/bin/env -S python3 -u":            "Python",
		"#!/usr/bin/env -Spython3":                "Python",
		"#!/usr/bin/env -S node --flag":           "JavaScript",
		"#!/usr/bin/env FOO=bar python3":          "Python",
		"#!/usr/bin/env --split-string python3":   "Python",
		"#!/usr/bin/env -u ignored -S python3 -u": "Python",
	}
	for shebang, want := range cases {
		got, err := DetectSheBang([]byte(shebang))
		if err != nil || got != want {
			t.Errorf("DetectSheBang(%q) = %q, %v; want %q", shebang, got, err, want)
		}
	}
}

func TestDetectSheBangVersionedInterpreter(t *testing.T) {
	ProcessConstants()

	cases := map[string]string{
		"#!/usr/bin/python3.12":                "Python",
		"#!/bin/sh":                            "Shell",
		"#!/usr/bin/env python3.12":            "Python",
		"#!/usr/bin/python3.12 -u":             "Python",
		"#!/usr/bin/python3.12.1":              "Python",
		"#!/usr/bin/env perl5.36":              "Perl",
		"#!/usr/bin/perl5.36 -w":               "Perl",
		"#!/usr/bin/lua5.4":                    "Lua",
		"#!/usr/bin/env lua5.4":                "Lua",
		"#!/usr/bin/ruby3.2":                   "Ruby",
		"#!/usr/bin/env ruby3.2":               "Ruby",
		"#!/usr/bin/php8.2":                    "PHP",
		"#!/usr/bin/env -S python3.12 -u":      "Python",
		"#!/usr/bin/env -Spython3.12":          "Python",
		"#!/usr/bin/env --split-string lua5.4": "Lua",
		"#!/usr/bin/python3":                   "Python",
		"#!/usr/bin/python2":                   "Python",
		"#!/usr/bin/perl5":                     "Perl",
		"#!/usr/bin/php5":                      "PHP",
		"#!/usr/bin/env python3":               "Python",
	}
	for shebang, want := range cases {
		got, err := DetectSheBang([]byte(shebang))
		if err != nil || got != want {
			t.Errorf("DetectSheBang(%q) = %q, %v; want %q", shebang, got, err, want)
		}
	}
}

func TestDetectSheBangExactMatchBeatsTrimmed(t *testing.T) {
	ProcessConstants()

	for range 200 {
		for _, shebang := range []string{"#!/usr/bin/perl6", "#!/usr/bin/env perl6", "#!/usr/bin/perl6 -e"} {
			got, err := DetectSheBang([]byte(shebang))
			if err != nil || got != "Raku" {
				t.Fatalf("DetectSheBang(%q) = %q, %v; want Raku", shebang, got, err)
			}
		}
	}
}

func TestDetectSheBangExactMatchBeatsTrimmedSynthetic(t *testing.T) {
	saved := ShebangLookup
	t.Cleanup(func() { ShebangLookup = saved })

	ShebangLookup = map[string][]string{
		"Base":  {"zzinterp"},
		"Exact": {"zzinterp9"},
		"Other": {"zzother"},
	}

	for range 200 {
		got, err := DetectSheBang([]byte("#!/usr/bin/env zzinterp9"))
		if err != nil || got != "Exact" {
			t.Fatalf("got %q, %v; want Exact", got, err)
		}
		got, err = DetectSheBang([]byte("#!/usr/bin/zzinterp9.1"))
		if err != nil || got != "Base" {
			t.Fatalf("got %q, %v; want Base", got, err)
		}
	}
}

func TestDetectSheBangVersionedInterpreterUnknown(t *testing.T) {
	ProcessConstants()

	cases := []string{
		"#!/usr/bin/foo3.1",
		"#!/usr/bin/env foo3.1",
		"#!/usr/bin/3.12",
		"#!/usr/bin/env 3.12",
		"#!/usr/bin/.",
		"#!/usr/bin/pythonx3.12",
		"#!/usr/bin/python3.12x",
		"#!/usr/bin/python-3.12",
	}
	for _, shebang := range cases {
		got, err := DetectSheBang([]byte(shebang))
		if got != "" || err == nil {
			t.Errorf("DetectSheBang(%q) = %q, %v; want unknown shebang", shebang, got, err)
		}
	}
}

// Randomly try things to see what happens
func TestScanSheBangFuzz(t *testing.T) {
	for range 1000 {
		x, _ := scanForSheBang([]byte(randStringBytes(100)))

		if x == "NEVERHAPPEN" {
			t.Errorf("Errr wot?")
		}
	}
}

func TestCheckFullNameSheBang(t *testing.T) {
	ProcessConstants()

	r, n := DetectLanguage("name")

	if n != "name" {
		t.Error("Expected name to return")
	}

	if r[0] != "#!" {
		t.Error("Expected #! return")
	}
}

func TestCheckFullNameLicense(t *testing.T) {
	ProcessConstants()

	r, n := DetectLanguage("license")

	if n != "license" {
		t.Error("Expected name to return")
	}

	if r[0] != "License" {
		t.Error("Expected License return")
	}
}

func TestCheckFullNameXMake(t *testing.T) {
	ProcessConstants()

	r, n := DetectLanguage("xmake.lua")

	if n != "xmake.lua" {
		t.Error("Expected xmake.lua to return")
	}

	if r[0] != "XMake" {
		t.Error("Expected XMake return")
	}

	// count xmake.lua as a lua file if AllowListExtensions was set
	AllowListExtensions = []string{"lua"}
	r, n = DetectLanguage("xmake.lua")

	if n != "lua" {
		t.Error("Expected lua to return")
	}

	if r[0] != "Lua" {
		t.Error("Expected Lua return")
	}
	AllowListExtensions = []string{}
}

func TestGuessLanguageCoq(t *testing.T) {
	ProcessConstants()

	res := DetermineLanguage("", "", []string{"Coq", "SystemVerilog"}, []byte(`Require Hypothesis Inductive`))

	if res != "Coq" {
		t.Error("Expected guessed language to have been Coq got", res)
	}
}

func TestGuessLanguageQtTranslationSource(t *testing.T) {
	ProcessConstants()

	content := []byte(`<?xml version="1.0" ?><!DOCTYPE TS><TS version="2.1" language="ca">`)
	res := DetermineLanguage("", "", []string{"Qt Translation Source", "TypeScript"}, content)
	if res != "Qt Translation Source" {
		t.Errorf("Expected guessed language to have been Qt Translation Source, got %s", res)
	}
}

func TestGuessLanguageTypeScriptWithXmlString(t *testing.T) {
	ProcessConstants()

	content := []byte("export const sitemap = `<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset></urlset>`\n")
	res := DetermineLanguage("", "", []string{"Qt Translation Source", "TypeScript"}, content)
	if res != "TypeScript" {
		t.Errorf("Expected guessed language to have been TypeScript, got %s", res)
	}
}

func TestGuessLanguageProGuard(t *testing.T) {
	ProcessConstants()

	possible, _ := DetectLanguage("proguard-rules.pro")

	content := []byte("# Keep the models\n-keepattributes Signature\n-keep class com.example.model.** { *; }\n-dontwarn okio.**\n")
	res := DetermineLanguage("proguard-rules.pro", "", possible, content)
	if res != "ProGuard" {
		t.Errorf("Expected guessed language to have been ProGuard, got %s", res)
	}

	content = []byte("% facts\n:- dynamic parent/2.\nparent(tom, bob).\ngrandparent(X, Z) :- parent(X, Y), parent(Y, Z).\n")
	res = DetermineLanguage("family.pro", "", possible, content)
	if res != "Prolog" {
		t.Errorf("Expected guessed language to have been Prolog, got %s", res)
	}
}

// V, Coq and Verilog all use .v, and counting keywords cannot tell them apart:
// "end" is inside "append", "type " is in any Coq comment and "input" is a fine
// name for a variable in V. Most of these went to one of the other two.
func TestGuessLanguageSharedV(t *testing.T) {
	ProcessConstants()

	tests := []struct {
		name     string
		language string
		content  string
	}{
		{"V test file", "V", "module strconv\n\n// the output always ends with a zero\nfn test_append() {\n\tinput := 'begin'\n\tmut res := []u8{}\n\tassert quote(input) == res.bytestr()\n}\n"},
		{"V type alias", "V", "module json2\n\npub type Input = Any\n"},
		{"V cgo flags", "V", "module vorbis\n\n#flag linux -lm\n\n$if windows {\n\t#include <input.h>\n}\n"},
		{"V module on its own", "V", "module append\n"},
		{"Coq axiom", "Coq", "(** This type is what the import of older files return. *)\nAxiom proof_admitted : False.\nLtac admit := clear; abstract case proof_admitted.\n"},
		{"Coq goal", "Coq", "(* a match in the type of the enum *)\nGoal True.\n  exact I.\nQed.\n"},
		{"Coq section", "Coq", "Section Input.\n  Variable output : nat.\n  Let wire := output.\nEnd Input.\n"},
		{"Coq options", "Coq", "(* input and output of register type *)\nUnset Strict Implicit.\nSet Implicit Arguments.\n"},
		{"Verilog module", "Verilog", "/*\n  Module Name: counter\n  Import the type in the const struct.\n*/\nmodule counter\n  (input clk, output reg [3:0] q);\n  always @(posedge clk) q <= q + 1;\nendmodule\n"},
		{"Verilog defines", "Verilog", "// import the const, return the enum in the type\n`ifndef WIDTH\n`define WIDTH 8\n`endif\n"},
		{"Verilog attribute", "Verilog", "(* keep *)\nmodule top;\n  initial begin\n    $display(\"Qed\");\n  end\nendmodule\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			possible, _ := DetectLanguage("file.v")
			if len(possible) != 3 {
				t.Fatalf("Expected three languages for .v got %v", possible)
			}
			if got := DetermineLanguage("file.v", "", possible, []byte(test.content)); got != test.language {
				t.Errorf("Expected %s got %s", test.language, got)
			}
		})
	}
}

// When every candidate has heuristics and none of them matches the keywords
// still have to decide, rather than leave the file without a language.
func TestGuessLanguageKeywordsWhenNoHeuristicMatches(t *testing.T) {
	ProcessConstants()

	possible, _ := DetectLanguage("file.v")
	for language, content := range map[string]string{
		"Coq":     "(* Theorem and Lemma and Proof and Definition *)\n",
		"Verilog": "// module, endmodule, posedge, negedge and wire\n",
	} {
		if got := DetermineLanguage("file.v", "", possible, []byte(content)); got != language {
			t.Errorf("Expected %s got %q", language, got)
		}
	}
}

func TestGuessLanguageSystemVerilog(t *testing.T) {
	ProcessConstants()

	res := DetermineLanguage("", "", []string{"Coq", "SystemVerilog"}, []byte(`endmodule posedge edge always wire`))

	if res != "SystemVerilog" {
		t.Error("Expected guessed language to have been SystemVerilog got", res)
	}
}

func TestDetectLanguageIEC61131S7DCL(t *testing.T) {
	ProcessConstants()

	possible, ext := DetectLanguage("types.s7dcl")
	if ext != "s7dcl" {
		t.Error("Expected s7dcl got", ext)
	}
	found := slices.Contains(possible, "IEC61131-3")
	if !found {
		t.Error("Expected IEC61131-3 got", possible)
	}
}

func TestGuessLanguageIEC61131SCL(t *testing.T) {
	ProcessConstants()

	content := []byte(`FUNCTION_BLOCK "MotorControl"
VAR_INPUT
    Start : BOOL;
END_VAR
BEGIN
    IF Start THEN
        Speed := 100;
    END_IF;
END_FUNCTION_BLOCK`)

	res := DetermineLanguage("motor.scl", "", []string{"IEC61131-3", "Scallop"}, content)
	if res != "IEC61131-3" {
		t.Error("Expected guessed language to have been IEC61131-3 got", res)
	}
}

func TestGuessLanguageScallopSCL(t *testing.T) {
	ProcessConstants()

	content := []byte(`rel classes = {0, 1, 2}
rel count_enroll_cs_in_class(c, n) :-
  n = count(s: student(c, s), enroll(s, "CS") where c: classes(c))
query count_enroll_cs_in_class`)

	res := DetermineLanguage("scallop.scl", "", []string{"IEC61131-3", "Scallop"}, content)
	if res != "Scallop" {
		t.Error("Expected guessed language to have been Scallop got", res)
	}
}

// .h is shared between C / C++ / Objective-C. These exercise the regex
// heuristic disambiguation added for https://github.com/boyter/scc/issues/574

func TestDetectLanguageHeaderSharedExtension(t *testing.T) {
	ProcessConstants()

	possible, ext := DetectLanguage("foo.h")
	if ext != "h" {
		t.Error("Expected h got", ext)
	}
	for _, want := range []string{"C Header", "C++ Header", "Objective C"} {
		if !slices.Contains(possible, want) {
			t.Errorf("Expected %s among candidates got %v", want, possible)
		}
	}
}

func TestGuessLanguageHeaderCpp(t *testing.T) {
	ProcessConstants()

	content := []byte(`#ifndef EXAMPLE_CLASS
#define EXAMPLE_CLASS
class ExampleClass {
    public:
        ExampleClass();
    private:
        int MethodB();
};
#endif`)

	res := DetermineLanguage("example.h", "", []string{"C Header", "C++ Header", "Objective C"}, content)
	if res != "C++ Header" {
		t.Error("Expected guessed language to have been C++ Header got", res)
	}
}

func TestGuessLanguageHeaderObjectiveC(t *testing.T) {
	ProcessConstants()

	content := []byte(`#import <Foundation/Foundation.h>

@interface MyClass : NSObject
@property (nonatomic, strong) NSArray *items;
@end`)

	res := DetermineLanguage("myclass.h", "", []string{"C Header", "C++ Header", "Objective C"}, content)
	if res != "Objective C" {
		t.Error("Expected guessed language to have been Objective C got", res)
	}
}

func TestGuessLanguageHeaderPlainCFallback(t *testing.T) {
	ProcessConstants()

	content := []byte(`#ifndef FOO_H
#define FOO_H
int add(int a, int b);
void do_thing(void);
#endif`)

	res := DetermineLanguage("foo.h", "", []string{"C Header", "C++ Header", "Objective C"}, content)
	if res != "C Header" {
		t.Error("Expected guessed language to have been C Header got", res)
	}
}

// The result must not depend on the order candidates are supplied in, since
// ExtensionToLanguage is populated from a map with non-deterministic iteration.
func TestGuessLanguageHeaderDeterministic(t *testing.T) {
	ProcessConstants()

	content := []byte(`template <typename T>
class Foo {
    std::vector<T> items;
};`)

	orderings := [][]string{
		{"C Header", "C++ Header", "Objective C"},
		{"Objective C", "C++ Header", "C Header"},
		{"C++ Header", "Objective C", "C Header"},
	}
	for _, order := range orderings {
		res := DetermineLanguage("foo.h", "", order, content)
		if res != "C++ Header" {
			t.Errorf("Expected C++ Header for ordering %v got %s", order, res)
		}
	}
}

func TestGuessLanguageLanguageSetNoPossible(t *testing.T) {
	res := DetermineLanguage("", "Java", []string{}, []byte(`endmodule posedge edge always wire`))

	if res != "Java" {
		t.Error("Expected guessed language to have been Java got", res)
	}
}

func TestGuessLanguageSingleLanguageSet(t *testing.T) {
	res := DetermineLanguage("", "Java", []string{"Rust"}, []byte(`endmodule posedge edge always wire`))

	if res != "Rust" {
		t.Error("Expected guessed language to have been Rust got", res)
	}
}

func TestGuessLanguageLanguageEmptyContent(t *testing.T) {
	res := DetermineLanguage("", "", []string{"Rust"}, []byte(``))

	if res != "Rust" {
		t.Error("Expected guessed language to have been Rust got", res)
	}
}

// Benchmarks below

func BenchmarkScanSheBangFuzz(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _ = scanForSheBang([]byte(randStringBytes(100)))
	}
}

func BenchmarkScanSheBangReal(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _ = scanForSheBang([]byte("#!  /usr/bin/env   perl   -w"))
	}
}

func BenchmarkDetermineLanguage(b *testing.B) {
	ProcessConstants()

	coqContent := []byte("Require Hypothesis Inductive\n")
	systemVerilogContent := []byte("endmodule posedge edge always wire\n")
	largeCoqContent := []byte("Require Hypothesis Inductive\n" + strings.Repeat("x", 25_000))
	largeSystemVerilogContent := []byte("endmodule posedge edge always wire\n" + strings.Repeat("y", 25_000))
	possibleLanguages := []string{"Coq", "SystemVerilog"}

	benchmarks := []struct {
		name    string
		content []byte
	}{
		{name: "small_coq", content: coqContent},
		{name: "small_systemverilog", content: systemVerilogContent},
		{name: "large_coq_over_cutoff", content: largeCoqContent},
		{name: "large_systemverilog_over_cutoff", content: largeSystemVerilogContent},
	}

	for _, benchmark := range benchmarks {
		b.Run(benchmark.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(benchmark.content)))

			for i := 0; i < b.N; i++ {
				_ = DetermineLanguage("", "", possibleLanguages, benchmark.content)
			}
		})
	}
}

func TestDetectSheBangUTF8BOM(t *testing.T) {
	ProcessConstants()

	bom := string([]byte{239, 187, 191})

	matches := map[string]string{
		bom + "#!/usr/bin/env python3":       "Python",
		bom + "#!/usr/bin/env -S python3 -u": "Python",
		bom + "#!/bin/sh":                    "Shell",
		bom + "#!/usr/bin/perl\nprint 1;\n":  "Perl",
	}
	for content, want := range matches {
		got, err := DetectSheBang([]byte(content))
		if got != want || err != nil {
			t.Errorf("DetectSheBang(%q) = %q, %v; want %q and no error", content, got, err, want)
		}
	}

	for _, content := range []string{bom, bom + "not a shebang"} {
		if got, err := DetectSheBang([]byte(content)); got != "" || err == nil {
			t.Errorf("DetectSheBang(%q) = %q, %v; want no match and an error", content, got, err)
		}
	}
}
