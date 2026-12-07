package cmd

import "testing"

func TestPutPath(t *testing.T) {
	for _, c := range []struct {
		file string
		to   []string
		want string
	}{
		{"me.png", nil, "/me.png"},
		{"dir/me.png", nil, "/me.png"},
		{"me.png", []string{"/img/"}, "/img/me.png"},
		{"me.png", []string{"img/"}, "/img/me.png"},
		{"home.html", []string{"/index.html"}, "/index.html"},
		{"me.png", []string{"/"}, "/me.png"},
	} {
		if got := putPath(c.file, c.to); got != c.want {
			t.Errorf("%s %v: got %q, want %q", c.file, c.to, got, c.want)
		}
	}
}
