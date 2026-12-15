package edit

import (
	"fmt"
	"testing"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

func TestTableColumnTransactionsAcceptFirstByteAndCellOffsets(t *testing.T) {
	for _, offset := range []text.Offset{0, 2} {
		t.Run(fmt.Sprintf("offset-%d", offset), func(t *testing.T) {
			session := text.MustSession("| a | b |\n| --- | --- |\n| 1 | 2 |\n| 3 | 4 |\n")
			snapshot := Parse(session.Snapshot())
			if _, ok := snapshot.TableAt(offset); !ok {
				t.Fatalf("TableAt(%d) did not find table beginning at byte 0", offset)
			}

			plan, ok := snapshot.InsertTableColumn(offset, 1)
			if !ok {
				t.Fatalf("InsertTableColumn(%d) rejected table", offset)
			}
			apply(t, session, snapshot, plan)

			for _, row := range []int{0, 2, 3} {
				snapshot = Parse(session.Snapshot())
				plan, ok = snapshot.ReplaceTableCell(offset, row, 1, "xy")
				if !ok {
					t.Fatalf("ReplaceTableCell(%d, %d, 1) rejected table", offset, row)
				}
				apply(t, session, snapshot, plan)
			}

			for _, suffix := range []string{"y", "x"} {
				snapshot = Parse(session.Snapshot())
				plan, ok = snapshot.BackspaceTableColumnIncludingHeader(offset, 1, suffix)
				if !ok {
					t.Fatalf("BackspaceTableColumnIncludingHeader(%d, 1, %q) rejected table", offset, suffix)
				}
				apply(t, session, snapshot, plan)
			}

			want := "| a |   | b |\n| --- | --- | --- |\n| 1 |   | 2 |\n| 3 |   | 4 |\n"
			if got := session.Snapshot().Text(); got != want {
				t.Fatalf("insert/backspace transactions = %q, want %q", got, want)
			}
		})
	}
}
