//go:build fontlab

package fontlab

import (
	"testing"

	"muse/typography"
)

func TestFaceName(t *testing.T) {
	for _, test := range []struct {
		file   string
		family string
		weight int
	}{
		{"LXGWNeoXiHei.ttf", "LXGW Neo XiHei", 400},
		{"MiSans-Regular.ttf", "MiSans", 400},
		{"MiSans-Bold.otf", "MiSans", 700},
		{"HarmonyOS_Sans_SC_Light.ttf", "HarmonyOS Sans SC", 300},
		{"HarmonyOS_Sans_SC_Regular.ttf", "HarmonyOS Sans SC", 400},
		{"HarmonyOS_Sans_SC_Medium.ttf", "HarmonyOS Sans SC", 500},
		{"HarmonyOS_Sans_SC_Bold.ttf", "HarmonyOS Sans SC", 700},
		{"MiSans-Heavy.ttf", "MiSans", 900},
		{"MiSans-Demibold.ttf", "MiSans", 600},
		{"NotoSansSC-Bold.otf", "Noto Sans SC", 700},
		{"NotoSansSC-Medium.otf", "Noto Sans SC", 500},
		{"NotoSansSC-VF.ttf", "Noto Sans SC", 400},
		{"SarasaGothicSC-SemiBold.ttf", "Sarasa Gothic SC", 600},
		{"SarasaGothicSC_DemiBold.otf", "Sarasa Gothic SC", 600},
		{"SourceHanSansSC-ExtraLight.ttf", "Source Han Sans SC", 200},
		{"SomeFace-Heavy.ttf", "SomeFace", 900},
		{"Some_Face-Light.otf", "Some Face", 300},
		{"Regular.ttf", "", 400},
	} {
		family, weight := faceName(test.file)
		if family != test.family || weight != test.weight {
			t.Errorf("faceName(%q) = %q, %d; want %q, %d", test.file, family, weight, test.family, test.weight)
		}
	}
}

func TestDefaultsFillMissingChoices(t *testing.T) {
	defaults := defaultChoices([]string{"First Face", "Second Face"})
	if got := defaults[document]; got != (choice{Family: "First Face", Weight: 400}) {
		t.Fatalf("document default = %+v", got)
	}
	if got := defaults[heading]; got != (choice{Family: "First Face", Weight: 600}) {
		t.Fatalf("heading default = %+v", got)
	}
	if got := defaults[code].Family; got != "" {
		t.Fatalf("code default family = %q, want the system's", got)
	}

	loaded := withDefaults([targetCount]choice{
		document: {Family: "Second Face"},
	}, defaults)
	if loaded[document].Weight != 400 {
		t.Errorf("document weight = %d, want 400", loaded[document].Weight)
	}
	if loaded[heading].Family != "Second Face" || loaded[heading].Weight != 600 {
		t.Errorf("heading = %+v, want the document family at 600", loaded[heading])
	}
	if loaded[code].Family != "" {
		t.Errorf("code family = %q, want the system default", loaded[code].Family)
	}
}

func TestCyclesAdvanceAndPersist(t *testing.T) {
	t.Setenv("MUSE_CONFIG_DIR", t.TempDir())
	defer typography.SetHeadingWeights(0, 0)

	lab.mu.Lock()
	lab.families = []string{"First Face", "Second Face"}
	lab.choices = defaultChoices(lab.families)
	lab.mu.Unlock()

	cycleFamily(document)
	cycleWeight(heading)

	loaded, err := readChoices()
	if err != nil {
		t.Fatalf("read saved choices: %v", err)
	}
	if got := loaded[document].Family; got != "Second Face" {
		t.Errorf("document family after one click = %q, want Second Face", got)
	}
	if got := loaded[heading].Weight; got != 700 {
		t.Errorf("heading weight after one click = %d, want 700", got)
	}
	if got := typography.Style(1, 16).Weight; got != 800 {
		t.Errorf("H1 weight = %d, want 800 above the selected 700", got)
	}
	if got := typography.Style(3, 16).Weight; got != 700 {
		t.Errorf("H3 weight = %d, want the selected 700", got)
	}
}
