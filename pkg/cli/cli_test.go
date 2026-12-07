package cli

import (
	"bytes"
	"flag"
	"reflect"
	"strings"
	"testing"
)

func TestParseInterspersed(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	v := fs.Bool("v", false, "")
	x := fs.String("X", "", "")
	pos, err := Parse(fs, []string{"-X", "POST", "/whoami", "-v", "two"})
	if err != nil || !reflect.DeepEqual(pos, []string{"/whoami", "two"}) || !*v || *x != "POST" {
		t.Fatalf("pos %v v %v X %q err %v", pos, *v, *x, err)
	}
}

func TestMain(t *testing.T) {
	var got []string
	root := &Command{Name: "tool", Subs: []*Command{
		{Name: "greet", Args: "NAME", Help: "say hello", Run: func(fs *flag.FlagSet, args []string) error {
			loud := fs.Bool("loud", false, "shout")
			pos, err := Parse(fs, args)
			if err != nil {
				return err
			}
			if len(pos) != 1 {
				return Usagef("want one NAME")
			}
			got = append(got, pos[0])
			if *loud {
				got = append(got, "!")
			}
			return nil
		}},
		{Name: "group", Help: "nested", Subs: []*Command{{Name: "leaf", Run: func(*flag.FlagSet, []string) error {
			got = append(got, "leaf")
			return nil
		}}}},
	}}
	var out bytes.Buffer
	Stderr = &out
	for _, c := range []struct {
		args []string
		code int
		out  string // substring of stderr
	}{
		{[]string{"greet", "bob", "-loud"}, 0, ""},
		{[]string{"group", "leaf"}, 0, ""},
		{[]string{"greet"}, 2, "tool greet: want one NAME"},
		{[]string{"greet", "-nope", "x"}, 2, "flag provided but not defined: -nope"},
		{[]string{"greet", "-h"}, 0, "usage: tool greet [flags] NAME"},
		{[]string{"bogus"}, 2, `unknown command "bogus"`},
		{[]string{}, 2, "greet NAME  say hello"},
		{[]string{"group"}, 2, "usage: tool group <command>"},
		{[]string{"help"}, 0, "commands:"},
	} {
		out.Reset()
		if code := root.Main(c.args); code != c.code || !strings.Contains(out.String(), c.out) {
			t.Errorf("%v: code %d, stderr %q", c.args, code, out.String())
		}
	}
	if !reflect.DeepEqual(got, []string{"bob", "!", "leaf"}) {
		t.Errorf("ran %v", got)
	}
}
