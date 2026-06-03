package api

import "testing"

func TestSystemStatusMajorVersion(t *testing.T) {
	cases := []struct {
		version string
		want    int
	}{
		{"3.0.10.1567", 3},
		{"4.0.0.1", 4},
		{"4", 4},
		{"", 0},
		{"garbage", 0},
		{".5", 0},
		{"10.2.1", 10},
	}
	for _, c := range cases {
		got := SystemStatus{Version: c.version}.MajorVersion()
		if got != c.want {
			t.Errorf("MajorVersion(%q) = %d, want %d", c.version, got, c.want)
		}
	}
}
