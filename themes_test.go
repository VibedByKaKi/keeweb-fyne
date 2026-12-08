package main

import (
	"encoding/json"
	"image/color"
	"math"
	"os"
	"regexp"
	"strconv"
	"testing"
)

var rgbaRe = regexp.MustCompile(`rgba?\(([\d.]+),\s*([\d.]+),\s*([\d.]+)`)

func parseCSS(t *testing.T, s string) color.NRGBA {
	t.Helper()
	if m := rgbaRe.FindStringSubmatch(s); m != nil {
		f := func(x string) uint8 { v, _ := strconv.ParseFloat(x, 64); return uint8(v) }
		return color.NRGBA{f(m[1]), f(m[2]), f(m[3]), 255}
	}
	switch s {
	case "grey", "gray":
		return hexColor("#808080")
	}
	return hexColor(s)
}

func closeTo(a, b color.NRGBA) bool {
	d := func(x, y uint8) float64 { return math.Abs(float64(x) - float64(y)) }
	return d(a.R, b.R) <= 2 && d(a.G, b.G) <= 2 && d(a.B, b.B) <= 2
}

// testdata/keeweb-themes.json holds the CSS variables that app.keeweb.info computes for every theme class.
func TestThemesMatchKeeWeb(t *testing.T) {
	raw, err := os.ReadFile("testdata/keeweb-themes.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string]string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(kwThemes) {
		t.Fatalf("KeeWeb has %d themes, this app has %d", len(want), len(kwThemes))
	}
	for _, th := range kwThemes {
		vars, ok := want[th.Key]
		if !ok {
			t.Errorf("theme %s is missing in KeeWeb", th.Key)
			continue
		}
		p := th.colors()
		check := func(name string, got color.NRGBA) {
			if w := parseCSS(t, vars[name]); !closeTo(got, w) {
				t.Errorf("%s %s is %v, KeeWeb has %s", th.Key, name, got, vars[name])
			}
		}
		check("background-color", p.Background)
		check("text-color", p.Text)
		check("action-color", p.Action)
		check("error-color", p.Error)
		check("muted-color", p.Muted)
		check("secondary-background-color", p.Secondary)
		check("selected-item-color", p.Selected)
		check("selected-on-secondary-item-color", p.SelectedOnSecondary)
		check("light-border-color", p.LightBorder)
		check("base-border-color", p.BaseBorder)
		check("text-contrast-action-color", p.ActionText)
		check("unselected-background-color-hover", p.Hover)
		check("intermediate-background-color", p.Input)
	}
}
