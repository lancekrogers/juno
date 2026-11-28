package main

import "testing"

func TestTarget(t *testing.T) {
	known := map[string]string{"Downloads": "/home/u/Downloads", "Desktop": "/home/u/Desktop"}
	cases := []struct {
		launch, last, place, dir string
		trouble                  bool
	}{
		// A folder given at start always wins, whatever is said.
		{"/tmp/test-downloads", "", "Downloads", "/tmp/test-downloads", false},
		{"/tmp/test-downloads", "/home/u/Desktop", "Desktop", "/tmp/test-downloads", false},
		{"/tmp/test-downloads", "", "", "/tmp/test-downloads", false},
		// No folder at start: the named one, else the last one.
		{"", "", "Downloads", "/home/u/Downloads", false},
		{"", "/home/u/Downloads", "Desktop", "/home/u/Desktop", false},
		{"", "/home/u/Downloads", "", "/home/u/Downloads", false},
		// Nothing to go on, or a folder that does not exist: ask, do nothing.
		{"", "", "", "", true},
		{"", "/home/u/Downloads", "Documents", "", true},
	}
	for _, c := range cases {
		dir, trouble := target(c.launch, c.last, c.place, known)
		if dir != c.dir || (trouble != "") != c.trouble {
			t.Errorf("target(%q, %q, %q) = %q, %q; want %q, trouble=%v", c.launch, c.last, c.place, dir, trouble, c.dir, c.trouble)
		}
	}
}
