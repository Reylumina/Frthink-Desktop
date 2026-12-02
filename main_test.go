package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestWindowSizeForUsesDIPWorkArea(t *testing.T) {
	tests := []struct {
		name       string
		workWidth  int
		workHeight int
		wantWidth  int
		wantHeight int
	}{
		{"1080p at 100%", 1920, 1040, 1440, 900},
		{"1440p at 150%", 1706, 960, 1440, 900},
		{"1080p at 150%", 1280, 696, 1256, 672},
		{"1080p at 125%", 1536, 840, 1440, 816},
		{"768p at 100%", 1366, 728, 1342, 704},
		{"1024 wide at 100%", 1024, 768, 1000, 744},
		{"200% compact display", 642, 432, 618, 408},
		{"no display information", 0, 0, 1440, 900},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			width, height := windowSizeFor(tt.workWidth, tt.workHeight)
			if width != tt.wantWidth || height != tt.wantHeight {
				t.Fatalf("windowSizeFor(%d, %d) = %dx%d, want %dx%d",
					tt.workWidth, tt.workHeight, width, height, tt.wantWidth, tt.wantHeight)
			}
		})
	}
}

func TestWindowBoundsForCentersOnDisplay(t *testing.T) {
	tests := []struct {
		name string
		work mygo.Rectangle
		want mygo.Rectangle
	}{
		{"primary 1080p", mygo.Rectangle{Width: 1920, Height: 1040}, mygo.Rectangle{X: 240, Y: 70, Width: 1440, Height: 900}},
		{"right of primary", mygo.Rectangle{X: 1920, Width: 1920, Height: 1040}, mygo.Rectangle{X: 2160, Y: 70, Width: 1440, Height: 900}},
		{"left of primary", mygo.Rectangle{X: -1920, Width: 1920, Height: 1040}, mygo.Rectangle{X: -1680, Y: 70, Width: 1440, Height: 900}},
		{"compact 200% display", mygo.Rectangle{Width: 642, Height: 432}, mygo.Rectangle{X: 12, Y: 12, Width: 618, Height: 408}},
		{"no display information", mygo.Rectangle{}, mygo.Rectangle{Width: 1440, Height: 900}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := windowBoundsFor(tt.work); got != tt.want {
				t.Fatalf("windowBoundsFor(%+v) = %+v, want %+v", tt.work, got, tt.want)
			}
		})
	}
}

func TestWindowStateFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window-state.json")
	store := windowStateFile{path: path}
	want := map[string]mygo.WindowState{
		"main": {X: 40, Y: 60, Width: 1236, Height: 816, Maximized: false},
	}
	if err := store.SaveWindowStates(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["main"] != want["main"] {
		t.Fatalf("loaded states = %+v, want %+v", got, want)
	}
}
