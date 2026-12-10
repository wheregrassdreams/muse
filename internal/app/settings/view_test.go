package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

func TestThemeChoiceEmitsTypedTheme(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{}, func(action Action) { actions = append(actions, action) })
	}, 820, 620)
	tester.Frame()
	if err := tester.Click(i18n.ThemeDark()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != ThemeChanged || actions[0].Theme != ThemeDark {
		t.Fatalf("actions = %+v, want dark theme change", actions)
	}
}

func TestWindowBackdropControlsEmitTypedActions(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{Appearance: Appearance{WindowBlur: true, WindowOpacity: 0.7}}, func(action Action) {
			actions = append(actions, action)
		})
	}, 820, 620)
	tester.Frame()
	if !tester.HasText(i18n.SettingsWindowOpacity()) {
		t.Fatal("window opacity slider is missing while window blur is enabled")
	}
	if err := tester.Click(i18n.SettingsWindowBlur()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != WindowBlurChanged || actions[0].Enabled {
		t.Fatalf("actions = %+v, want window-blur toggle", actions)
	}
}

func TestPageNavigationEmitsTypedPage(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{}, func(action Action) { actions = append(actions, action) })
	}, 820, 620)
	tester.Frame()
	if err := tester.Click(i18n.SettingsEditor()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != SelectPage || actions[0].Page != EditorPage {
		t.Fatalf("actions = %+v, want editor-page selection", actions)
	}
}

func TestAssistantSaveAndCapabilityActions(t *testing.T) {
	var actions []Action
	state := newController()
	state.SetPage(AssistantPage)
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{}, func(action Action) { actions = append(actions, action) })
	}, 820, 620)
	tester.Frame()
	if err := tester.Click(i18n.AiSaveModelSettings()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != SaveAssistant {
		t.Fatalf("actions = %+v, want save-assistant", actions)
	}
}

func TestLayoutTogglesEmitTypedActions(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{Appearance: Appearance{TabsInside: true}}, func(action Action) {
			actions = append(actions, action)
		})
	}, 820, 760)
	tester.Frame()
	if err := tester.Click(i18n.SettingsFlatEditor()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(i18n.SettingsTabsInside()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0].Kind != FlatEditorChanged || !actions[0].Enabled ||
		actions[1].Kind != TabsInsideChanged || actions[1].Enabled {
		t.Fatalf("actions = %+v, want flat=true and tabs-inside=false", actions)
	}
}
