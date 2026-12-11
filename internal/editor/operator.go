package editor

// editOperator is the semantic verb of a modal edit: delete, change or yank.
// Keymaps and table menus parse their own spelling once; the editor core only
// sees this value.
type editOperator uint8

const (
	operatorDelete editOperator = iota + 1
	operatorChange
	operatorYank
)

func (o editOperator) String() string {
	switch o {
	case operatorDelete:
		return "d"
	case operatorChange:
		return "c"
	case operatorYank:
		return "y"
	default:
		return ""
	}
}

func editOperatorOf(name string) (editOperator, bool) {
	switch name {
	case "d":
		return operatorDelete, true
	case "c":
		return operatorChange, true
	case "y":
		return operatorYank, true
	default:
		return 0, false
	}
}
