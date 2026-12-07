package frontmatter

import (
	"strings"
	"testing"
)

// The table below is the rule: every edge case the package comment states is a
// row. End is the offset of the closing line's line break, BodyStart the first
// byte after it, and YAML the authored text between the delimiters.
func TestSpanOfEdgeCases(t *testing.T) {
	cases := []struct {
		name      string
		src       string
		has       bool
		opens     bool
		end       int
		bodyStart int
		yaml      string
		body      string
	}{
		{
			name: "with frontmatter",
			src:  "---\naliases:\n  - Atlas\n---\n# Body\n",
			has:  true, opens: true, end: 26, bodyStart: 27,
			yaml: "aliases:\n  - Atlas\n", body: "# Body\n",
		},
		{
			name: "without frontmatter",
			src:  "# Body\n\ntext\n",
			has:  false, opens: false, body: "# Body\n\ntext\n",
		},
		{
			name: "empty pair",
			src:  "---\n---\n# Body\n",
			has:  true, opens: true, end: 7, bodyStart: 8,
			yaml: "", body: "# Body\n",
		},
		{
			name: "empty pair closed by dots",
			src:  "---\n...\n# Body\n",
			has:  true, opens: true, end: 7, bodyStart: 8,
			yaml: "", body: "# Body\n",
		},
		{
			name: "bom with frontmatter",
			src:  "\ufeff---\nstatus: draft\n---\n# Body\n",
			has:  true, opens: true, end: 24, bodyStart: 25,
			yaml: "status: draft\n", body: "# Body\n",
		},
		{
			name: "bom without frontmatter",
			src:  "\ufeff# Body\n",
			has:  false, opens: false, body: "\ufeff# Body\n",
		},
		{
			name: "unterminated fence is markdown",
			src:  "---\nstatus: draft\n# Body\n",
			has:  false, opens: true, body: "---\nstatus: draft\n# Body\n",
		},
		{
			name: "a lone delimiter is markdown",
			src:  "---",
			has:  false, opens: false, body: "---",
		},
		{
			name: "four dashes are not a delimiter",
			src:  "----\n# Body\n",
			has:  false, opens: false, body: "----\n# Body\n",
		},
		{
			name: "crlf with frontmatter",
			src:  "---\r\nstatus: draft\r\n---\r\n# Body\r\n",
			has:  true, opens: true, end: 24, bodyStart: 25,
			yaml: "status: draft\r\n", body: "# Body\r\n",
		},
		{
			name: "crlf empty pair",
			src:  "---\r\n---\r\n# Body\r\n",
			has:  true, opens: true, end: 9, bodyStart: 10,
			yaml: "", body: "# Body\r\n",
		},
		{
			name: "trailing spaces on the delimiters",
			src:  "--- \nstatus: draft\n--- \n# Body\n",
			has:  true, opens: true, end: 23, bodyStart: 24,
			yaml: "status: draft\n", body: "# Body\n",
		},
		{
			name: "indented marker does not close",
			src:  "---\nkey: |\n  ---\n---\n# Body\n",
			has:  true, opens: true, end: 20, bodyStart: 21,
			yaml: "key: |\n  ---\n", body: "# Body\n",
		},
		{
			name: "closing line ends the file",
			src:  "---\nstatus: draft\n---",
			has:  true, opens: true, end: 21, bodyStart: 21,
			yaml: "status: draft\n", body: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			span := SpanOf(tc.src)
			if span.Has != tc.has {
				t.Fatalf("Has = %v, want %v (span %+v)", span.Has, tc.has, span)
			}
			if Opens(tc.src) != tc.opens {
				t.Fatalf("Opens = %v, want %v", Opens(tc.src), tc.opens)
			}
			if !tc.has {
				if span != (Span{}) {
					t.Fatalf("a note without frontmatter must have the zero span, got %+v", span)
				}
				if got := span.Body(tc.src); got != tc.body {
					t.Fatalf("Body = %q, want %q", got, tc.body)
				}
				return
			}
			if span.Start != 0 || span.End != tc.end || span.BodyStart != tc.bodyStart {
				t.Fatalf("span = %+v, want Start 0, End %d, BodyStart %d", span, tc.end, tc.bodyStart)
			}
			if got := span.YAML(tc.src); got != tc.yaml {
				t.Fatalf("YAML = %q, want %q", got, tc.yaml)
			}
			if got := span.Body(tc.src); got != tc.body {
				t.Fatalf("Body = %q, want %q", got, tc.body)
			}
		})
	}
}

// Parse is the projection on top of the span: same start and body offset, and
// only the unterminated opening is an error.
func TestParseAgreesWithSpan(t *testing.T) {
	for _, src := range []string{
		"---\naliases:\n  - Atlas\n---\n# Body\n",
		"# Body\n",
		"---\n---\n# Body\n",
		"\ufeff---\nstatus: draft\n---\n# Body\n",
		"---\nstatus: draft\n# Body\n",
		"---\n---\n",
		"---\r\nstatus: draft\r\n---\r\n# Body\r\n",
	} {
		span := SpanOf(src)
		doc := Parse(src)
		if span.Has {
			if doc.Err != nil {
				t.Fatalf("%q: Parse error %v for a closed span", src, doc.Err)
			}
			if doc.Start != span.Start || doc.End != span.BodyStart {
				t.Fatalf("%q: Parse start/end = %d/%d, span = %d/%d", src, doc.Start, doc.End, span.Start, span.BodyStart)
			}
			continue
		}
		if Opens(src) && doc.Err == nil {
			t.Fatalf("%q: an opened block with no closing delimiter must report an error", src)
		}
		if !Opens(src) && (doc.Err != nil || doc.End != 0) {
			t.Fatalf("%q: a note without a delimiter must parse as body, got err=%v end=%d", src, doc.Err, doc.End)
		}
	}
}

// Mask hides the block without moving a byte: search reads it, every offset
// after it stays the offset of the real source.
func TestMaskKeepsOffsetsAndHidesTheYAML(t *testing.T) {
	src := "---\naliases:\n  - Atlas Alias\n---\n# Atlas Overview\n\nBody\n"
	span := SpanOf(src)
	masked := span.Mask(src)
	if len(masked) != len(src) {
		t.Fatalf("masked length %d, want %d", len(masked), len(src))
	}
	if strings.Count(masked, "\n") != strings.Count(src, "\n") {
		t.Fatalf("mask changed the line count: %q", masked)
	}
	if body := span.Body(src); !strings.HasSuffix(masked, body) {
		t.Fatalf("mask changed the body: %q", masked)
	}
	for _, needle := range []string{"aliases", "Atlas Alias", "---"} {
		if strings.Contains(masked[:span.BodyStart], needle) {
			t.Fatalf("masked prefix still contains %q: %q", needle, masked[:span.BodyStart])
		}
		if !strings.Contains(src[:span.BodyStart], needle) {
			t.Fatalf("fixture: %q is not in the block", needle)
		}
	}
	// The alias text exists in the real source but not where the body is.
	if strings.Contains(span.Body(src), "Atlas Alias") {
		t.Fatal("fixture: the alias leaked into the body")
	}
}

// Creating a block for a BOM note keeps the BOM first, so the new block is
// found on the next parse.
func TestNewBlockGoesAfterTheBOM(t *testing.T) {
	src := "\ufeff# Body\n"
	core, err := EnsureCore(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(core, "\ufeff---\n") {
		t.Fatalf("EnsureCore put text before the BOM: %q", core)
	}
	if span := SpanOf(core); !span.Has || !strings.HasSuffix(span.Body(core), "# Body\n") {
		t.Fatalf("the new block is not found after the BOM: span=%+v core=%q", span, core)
	}
	replaced, err := ReplaceYAMLSource(src, "---\nstatus: draft\n---\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(replaced, "\ufeff---\n") || !strings.HasSuffix(replaced, "# Body\n") {
		t.Fatalf("ReplaceYAMLSource broke the BOM or the body: %q", replaced)
	}
}
