package kit

import "testing"

func TestFluidSizeBoundsAndRamp(t *testing.T) {
	tests := []struct {
		name  string
		width float32
		want  float32
	}{
		{name: "compact", width: 1000, want: 24},
		{name: "compact boundary", width: 1200, want: 24},
		{name: "half ramp", width: 1320, want: 26},
		{name: "quarter ramp rounds half", width: 1260, want: 25},
		{name: "wide boundary", width: 1440, want: 28},
		{name: "wide", width: 1800, want: 28},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := fluidSize(testCase.width, 1200, 1440, 24, 28)
			if got != testCase.want {
				t.Fatalf("fluidSize(%v) = %v, want %v", testCase.width, got, testCase.want)
			}
		})
	}
}
