//go:build fontlab

package fontlab

import (
	"log"
	"path"
	"strings"
)

// fontFace is one candidate the lab can offer: the bytes as built in, and the
// family and weight the file name claims they are.
type fontFace struct {
	family string
	weight int
	data   []byte
}

// faceStyle identifies one family's weight, so a family with static and
// variable files of the same style is registered once.
type faceStyle struct {
	family string
	weight int
}

// embeddedFaces reads the faces compiled into the binary. The lab is a
// development tool, so a face that fails to parse or to register is dropped
// with a log line instead of stopping the app: comparing the others is still
// useful.
func embeddedFaces() []fontFace {
	entries, err := faceFiles.ReadDir("fonts")
	if err != nil {
		log.Printf("fontlab: cannot read embedded fonts: %v", err)
		return nil
	}
	faces := make([]fontFace, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || isPlaceholder(name) {
			continue
		}
		if ext := strings.ToLower(path.Ext(name)); ext != ".ttf" && ext != ".otf" {
			continue
		}
		data, err := faceFiles.ReadFile("fonts/" + name)
		if err != nil {
			log.Printf("fontlab: cannot read %s: %v", name, err)
			continue
		}
		family, weight := faceName(name)
		if family == "" {
			continue
		}
		faces = append(faces, fontFace{family: family, weight: weight, data: data})
	}
	return faces
}

// isPlaceholder reports the files that only exist so a build with no downloaded
// face still satisfies //go:embed's requirement that every pattern matches.
func isPlaceholder(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), "placeholder.")
}

// The downloadable faces do not all say their family plainly: the lower-case
// camel names are one word, and variable fonts end in VF. A small table settles
// those; everything else falls back to the dash and underscore. Keeping the
// table short is deliberate, since a wrong guess only costs a log line and one
// entry in the panel.
var knownFamilies = map[string]string{
	"LXGWNeoXiHei":       "LXGW Neo XiHei",
	"MiSans":             "MiSans",
	"NotoSansSC":         "Noto Sans SC",
	"NotoSansSC-VF":      "Noto Sans SC",
	"OPPOSans":           "OPPO Sans",
	"HarmonyOS Sans SC":  "HarmonyOS Sans SC",
	"SarasaGothic":       "Sarasa Gothic",
	"SarasaGothicSC":     "Sarasa Gothic SC",
	"SarasaFixedJ":       "Sarasa Fixed J",
	"SarasaFixedSC":      "Sarasa Fixed SC",
	"SarasaTermSC":       "Sarasa Term SC",
	"SarasaUI":           "Sarasa UI",
	"SarasaMonoSC":       "Sarasa Mono SC",
	"LXGWWenKai":         "LXGW WenKai",
	"LXGWWenKaiMono":     "LXGW WenKai Mono",
	"LXGWWenKaiGB":       "LXGW WenKai GB",
	"LXGWWenKaiMonoGB":   "LXGW WenKai Mono GB",
	"SourceHanSansSC":    "Source Han Sans SC",
	"SourceHanSansSC-VF": "Source Han Sans SC",
}

var weightNames = map[string]int{
	"thin":       100,
	"extralight": 200,
	"ultralight": 200,
	"light":      300,
	"regular":    400,
	"book":       400,
	"medium":     500,
	"semibold":   600,
	"demibold":   600,
	"bold":       700,
	"extrabold":  800,
	"ultrabold":  800,
	"black":      900,
	"heavy":      900,
}

// faceName splits a file name into the family to register and the weight it
// names. Underscores and dashes divide the parts, so "HarmonyOS_Sans_SC_Regular"
// is a regular face of "HarmonyOS Sans SC"; the table above handles the names
// where that rule would split the family wrong.
func faceName(file string) (string, int) {
	base := strings.TrimSuffix(file, path.Ext(file))
	parts := strings.FieldsFunc(base, func(r rune) bool { return r == '-' || r == '_' })
	weight := 400
	familyParts := make([]string, 0, len(parts))
	for _, part := range parts {
		if w, ok := weightNames[strings.ToLower(part)]; ok {
			weight = w
			continue
		}
		familyParts = append(familyParts, part)
	}
	if len(familyParts) == 0 {
		return "", weight
	}
	family := strings.Join(familyParts, " ")
	for _, key := range []string{base, family, strings.Join(familyParts, "")} {
		if known, ok := knownFamilies[key]; ok {
			family = known
			break
		}
	}
	return family, weight
}
