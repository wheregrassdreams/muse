package helix

// Sequence is a detached snapshot of a multi-key Helix sequence.
type Sequence struct {
	Count         int
	OperatorCount int
	Pending       string
	Linewise      bool
}
