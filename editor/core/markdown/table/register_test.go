package table

import "testing"

func TestRegisterMarkdownPreservesHeaderAndAlignment(t *testing.T) {
	register := NewRegister(Rows, [][]string{{"one", "two"}}, []Alignment{AlignmentLeft, AlignmentRight}, []string{"A", "B"}, false, false, false)
	want := "| A | B |\n| :--- | ---: |\n| one | two |"
	if got := register.Markdown(); got != want {
		t.Fatalf("Markdown() = %q, want %q", got, want)
	}
	rows := register.RowsWithHeader()
	rows[0][0] = "mutated"
	if got := register.Markdown(); got != want {
		t.Fatalf("mutating returned rows changed register: %q", got)
	}
}

func TestRegisterMarkdownSerializesRegionWithCopiedFirstRowHeader(t *testing.T) {
	register := NewRegister(Cells, [][]string{{"x", "y"}, {"z", "w"}}, []Alignment{AlignmentCenter, AlignmentRight}, nil, false, true, false)
	want := "| x | y |\n| :---: | ---: |\n| z | w |"
	if got := register.Markdown(); got != want {
		t.Fatalf("Markdown() = %q, want %q", got, want)
	}
}

func TestRegisterCopiesInputAndOutputValues(t *testing.T) {
	rows := [][]string{{"before"}}
	alignments := []Alignment{AlignmentLeft}
	register := NewRegister(Rows, rows, alignments, nil, false, false, false)
	rows[0][0] = "changed input"
	alignments[0] = AlignmentRight
	if got := register.Rows()[0][0]; got != "before" {
		t.Fatalf("input mutation reached register: %q", got)
	}
	copyRows := register.Rows()
	copyRows[0][0] = "changed output"
	if got := register.Rows()[0][0]; got != "before" {
		t.Fatalf("output mutation reached register: %q", got)
	}
	if got := register.Alignments()[0]; got != AlignmentLeft {
		t.Fatalf("input alignment mutation reached register: %v", got)
	}
}
