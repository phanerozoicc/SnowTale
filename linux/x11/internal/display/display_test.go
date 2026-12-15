package display

import "testing"

// The two monitors of a laptop: HDMI-0 as the primary one above eDP-1-1.
var monitors = []Info{
	{Name: "HDMI-0", Screen: 0, X: 0, Y: 0, Width: 1920, Height: 1080, Primary: true},
	{Name: "eDP-1-1", Screen: 0, X: 0, Y: 1080, Width: 1920, Height: 1200},
}

func TestSelectorMatch(t *testing.T) {
	cases := []struct {
		selector  string
		want      []bool
		unmatched int
	}{
		{"", []bool{true, true}, 0},
		{"all", []bool{true, true}, 0},
		{"*", []bool{true, true}, 0},
		{"0", []bool{true, false}, 0},
		{"1", []bool{false, true}, 0},
		{"0,1", []bool{true, true}, 0},
		{"eDP-1-1", []bool{false, true}, 0},
		{"edp", []bool{false, true}, 0},
		{"hdmi", []bool{true, false}, 0},
		{"HDMI-1,eDP-1-1", []bool{false, true}, 1}, // "HDMI-1" matches nothing: HDMI-0 is only a prefix of "hdmi", not of "hdmi1"
		{"primary", []bool{true, false}, 0},
		{"PRIMARY, eDP-1-1", []bool{true, true}, 0},
		{"DP-3", []bool{false, false}, 1},
	}
	for _, c := range cases {
		got, unmatched := ParseSelector(c.selector).Match(monitors)
		if len(unmatched) != c.unmatched {
			t.Errorf("%q: %d unmatched tokens (%v)", c.selector, len(unmatched), unmatched)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%q: monitor %d selected = %v, want %v", c.selector, i, got[i], c.want[i])
			}
		}
	}
}

// Outputs with the same name on different X screens (Xvfb calls its only output
// "screen" on every screen) are told apart by a "#n" suffix: that suffix is what
// --list-displays shows, so it has to select exactly that monitor. The bare
// first duplicate is exactly one monitor's full name, so it must select only
// that one — otherwise its snow could never be turned off alone (the prefix
// rule would drag the suffixed duplicates along).
func TestSelectorMatchDuplicateNames(t *testing.T) {
	dup := []Info{
		{Name: "screen", Screen: 0, Width: 1920, Height: 1080},
		{Name: "screen#2", Screen: 1, Width: 1280, Height: 800},
	}
	cases := map[string][]bool{
		"screen":    {true, false}, // exact full name of the first duplicate
		"screen#2":  {false, true},
		"SCREEN#2 ": {false, true},
		"screen#1":  {false, false},
	}
	for selector, want := range cases {
		got, _ := ParseSelector(selector).Match(dup)
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%q: monitor %d selected = %v, want %v", selector, i, got[i], want[i])
			}
		}
	}
}
