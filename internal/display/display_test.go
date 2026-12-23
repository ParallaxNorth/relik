package display

import "testing"

func TestParseHyprlandFocusedMonitor(t *testing.T) {
	data := []byte(`[
		{"width":1920,"height":1080,"physicalWidth":310,"physicalHeight":200,"scale":1.0,"focused":false,"disabled":false,"mirrorOf":"none"},
		{"width":3840,"height":2160,"physicalWidth":600,"physicalHeight":340,"scale":2.0,"focused":true,"disabled":false,"mirrorOf":"none"}
	]`)
	got, err := parseHyprland(data)
	if err != nil {
		t.Fatalf("parseHyprland error: %v", err)
	}
	if got.Width != 3840 || got.Height != 2160 || got.Scale != 2.0 || got.WidthMM != 600 || got.HeightMM != 340 {
		t.Errorf("info = %+v, want 3840x2160 scale 2.0 600x340mm", got)
	}
}

func TestParseHyprlandFallsBackToActiveMonitor(t *testing.T) {
	data := []byte(`[
		{"width":1920,"height":1080,"focused":false,"disabled":true,"mirrorOf":"none"},
		{"width":2560,"height":1440,"focused":false,"disabled":false,"mirrorOf":"none"},
		{"width":3840,"height":2160,"focused":false,"disabled":false,"mirrorOf":"DP-1"}
	]`)
	got, err := parseHyprland(data)
	if err != nil {
		t.Fatalf("parseHyprland error: %v", err)
	}
	if got.Width != 2560 || got.Height != 1440 {
		t.Errorf("info = %+v, want 2560x1440", got)
	}
}

func TestParseXrandrPrimaryAndFirstConnected(t *testing.T) {
	data := []byte(`Screen 0: minimum 16 x 16, current 5760 x 2160, maximum 32767 x 32767
eDP-1 connected 1920x1080+0+0 (normal left inverted right x axis y axis) 310mm x 200mm
   1920x1080     60.00*+
HDMI-A-1 connected primary 3840x2160+1920+0 (normal left inverted right x axis y axis) 600mm x 340mm
   3840x2160     60.00*+
`)
	got, err := parseXrandr(data)
	if err != nil {
		t.Fatalf("parseXrandr error: %v", err)
	}
	if got.Width != 3840 || got.Height != 2160 || got.WidthMM != 600 || got.HeightMM != 340 {
		t.Errorf("info = %+v, want 3840x2160 600x340mm", got)
	}

	data = []byte(`Screen 0: minimum 16 x 16, current 1920 x 1080, maximum 32767 x 32767
eDP-1 connected 1920x1080+0+0 (normal left inverted right x axis y axis)
`)
	got, err = parseXrandr(data)
	if err != nil {
		t.Fatalf("parseXrandr error: %v", err)
	}
	if got.Width != 1920 || got.Height != 1080 {
		t.Errorf("info = %+v, want 1920x1080", got)
	}
}

func TestParseXrandrFallsBackToScreenSize(t *testing.T) {
	data := []byte(`Screen 0: minimum 16 x 16, current 2560 x 1440, maximum 32767 x 32767
eDP-1 connected (normal left inverted right x axis y axis)
`)
	got, err := parseXrandr(data)
	if err != nil {
		t.Fatalf("parseXrandr error: %v", err)
	}
	if got.Width != 2560 || got.Height != 1440 {
		t.Errorf("info = %+v, want 2560x1440", got)
	}
}

func TestParseSwayFocusedOutput(t *testing.T) {
	data := []byte(`[
		{"name":"DP-1","active":true,"focused":false,"scale":1.0,"current_mode":{"width":1920,"height":1080}},
		{"name":"eDP-1","active":true,"focused":true,"scale":1.6,"current_mode":{"width":3072,"height":1920}}
	]`)
	got, err := parseSway(data)
	if err != nil {
		t.Fatalf("parseSway error: %v", err)
	}
	if got.Width != 3072 || got.Height != 1920 || got.Scale != 1.6 {
		t.Errorf("info = %+v, want 3072x1920 scale 1.6", got)
	}
}

func TestParseWlrRandrEnabledOutput(t *testing.T) {
	data := []byte(`[
		{"name":"DP-1","enabled":false,"scale":1.0,"current_mode":{"width":1920,"height":1080}},
		{"name":"eDP-1","enabled":true,"scale":2.0,"current_mode":{"width":3840,"height":2160}}
	]`)
	got, err := parseWlrRandr(data)
	if err != nil {
		t.Fatalf("parseWlrRandr error: %v", err)
	}
	if got.Width != 3840 || got.Height != 2160 || got.Scale != 2.0 {
		t.Errorf("info = %+v, want 3840x2160 scale 2.0", got)
	}
}

func TestDefaultScale(t *testing.T) {
	tests := []struct {
		name string
		info Info
		want int
	}{
		{"1080p", Info{Width: 1920, Height: 1080}, 1},
		{"4k", Info{Width: 3840, Height: 2160}, 2},
		{"4k 27 inch", Info{Width: 3840, Height: 2160, WidthMM: 600, HeightMM: 340}, 2},
		{"1440p 27 inch", Info{Width: 2560, Height: 1440, WidthMM: 600, HeightMM: 340}, 1},
		{"laptop 3072x1920 scaled", Info{Width: 3072, Height: 1920, Scale: 1.6}, 2},
		{"laptop 3072x1920 high ppi", Info{Width: 3072, Height: 1920, WidthMM: 310, HeightMM: 200}, 2},
		{"2560x1600 laptop", Info{Width: 2560, Height: 1600, WidthMM: 280, HeightMM: 180}, 2},
		{"1080p ultrawide", Info{Width: 3840, Height: 1080, WidthMM: 950, HeightMM: 270}, 1},
	}
	for _, tc := range tests {
		if got := tc.info.DefaultScale(); got != tc.want {
			t.Errorf("%s: DefaultScale() = %d, want %d (info %+v)", tc.name, got, tc.want, tc.info)
		}
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := parseHyprland([]byte(`[]`)); err == nil {
		t.Error("parseHyprland empty output succeeded")
	}
	if _, err := parseXrandr([]byte(`Screen 0`)); err == nil {
		t.Error("parseXrandr empty output succeeded")
	}
	if _, err := parseSway([]byte(`not json`)); err == nil {
		t.Error("parseSway invalid JSON succeeded")
	}
}
