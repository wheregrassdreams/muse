package helix

import (
	"testing"
	"time"
)

type intentHost struct{ intents []Intent }

func (h *intentHost) DispatchVimIntent(intent Intent) { h.intents = append(h.intents, intent) }

func TestHelixSequenceCommands(t *testing.T) {
	c := New()
	c.SetKeymap("helix")
	now := time.Now()

	if got, ok := c.feedSequenceText("2", now); !ok || got.Kind != CommandCountPrefix || c.Sequence().Count != 2 {
		t.Fatalf("count prefix = (%+v, %v), state=%+v", got, ok, c.View())
	}
	_, _ = c.ConsumeCounts()
	if got, ok := c.feedSequenceText("g", now); !ok || got.Kind != CommandPendingPrefix {
		t.Fatalf("g prefix = (%+v, %v)", got, ok)
	}
	if got, ok := c.feedSequenceText("j", now); !ok || got.Kind != CommandVertical || got.Direction != 1 {
		t.Fatalf("gj command = (%+v, %v)", got, ok)
	}
	if c.Pending() != "" {
		t.Fatalf("pending prefix after gj = %q", c.Pending())
	}
}

func TestStateViewIsDetached(t *testing.T) {
	c := New()
	c.SetBlockRegister([]string{"one", "two"})
	view := c.View()
	view.RegisterBlock[0] = "changed"
	if got := c.View().RegisterBlock[0]; got != "one" {
		t.Fatalf("mutating View changed controller state: %q", got)
	}
}

func TestHelixInterpretTextReturnsIntentsForHostDispatch(t *testing.T) {
	c := New()
	c.SetKeymap("helix")
	host := &intentHost{}
	now := time.Now()
	intent, handled := c.InterpretText("g", now)
	if !handled || intent.Kind != IntentPrefix || len(host.intents) != 0 {
		t.Fatalf("Helix prefix parse should return an undispatched typed intent: intent=%+v dispatched=%+v", intent, host.intents)
	}
	host.DispatchVimIntent(intent)
	intent, handled = c.InterpretText("j", now.Add(time.Millisecond))
	if !handled || intent.Kind != IntentCommand || len(host.intents) != 1 {
		t.Fatalf("Helix motion prefix should return an undispatched typed intent: intent=%+v dispatched=%+v", intent, host.intents)
	}
	host.DispatchVimIntent(intent)
	if got := host.intents[1]; got.Kind != IntentCommand || got.Command.Kind != CommandVertical || got.Command.Direction != 1 {
		t.Fatalf("dispatched Helix intent = %+v", got)
	}
}
