package web

import "testing"

func TestLatestVersionDir(t *testing.T) {
	tests := []struct {
		name string
		dirs []string
		want string
	}{
		{name: "single", dirs: []string{"2.4.0"}, want: "2.4.0"},
		{name: "numeric minor", dirs: []string{"2.10.0", "2.9.0"}, want: "2.10.0"},
		{name: "numeric major", dirs: []string{"10.0.0", "9.9.9"}, want: "10.0.0"},
		{name: "numeric patch", dirs: []string{"2.4.10", "2.4.9", "2.4.2"}, want: "2.4.10"},
		{name: "release after pre-release", dirs: []string{"2.5.0", "2.5.0-beta.1"}, want: "2.5.0"},
		{name: "pre-release order", dirs: []string{"2.5.0-beta.10", "2.5.0-beta.9"}, want: "2.5.0-beta.10"},
		{name: "version beats other names", dirs: []string{"2.4.0", "assets", "zz"}, want: "2.4.0"},
		{name: "other names stay lexical", dirs: []string{"assets", "build"}, want: "build"},
		{name: "empty", dirs: nil, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := latestVersionDir(tt.dirs); got != tt.want {
				t.Fatalf("latestVersionDir(%q) = %q, want %q", tt.dirs, got, tt.want)
			}
		})
	}
}
