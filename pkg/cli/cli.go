// Package cli is a small command-line framework on the standard library's flag package:
// a tree of commands, flags anywhere among the arguments, generated usage, exit codes.
// It depends only on the standard library; copy it into any project.
//
//	root := &cli.Command{Name: "tool", Subs: []*cli.Command{{
//		Name: "greet", Args: "NAME", Help: "say hello",
//		Run: func(fs *flag.FlagSet, args []string) error {
//			loud := fs.Bool("loud", false, "shout")
//			pos, err := cli.Parse(fs, args) // flags may also come after NAME
//			if err != nil {
//				return err
//			}
//			if len(pos) != 1 {
//				return cli.Usagef("want one NAME")
//			}
//			fmt.Println("hello", pos[0], *loud)
//			return nil
//		},
//	}}}
//	os.Exit(root.Main(os.Args[1:]))
//
// Exit codes: 0 ok (and -h), 1 the command failed, 2 bad usage (usage is printed).
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

// Command is a command, a group of subcommands, or both: Run then handles
// args that don't start with a subcommand's name.
type Command struct {
	Name string // as typed
	Args string // synopsis after the name and flags, e.g. "PATH [NEWPATH]"
	Help string // first line is the summary in lists; all of it shows in the command's usage

	// Run defines its flags on fs, calls Parse, and does the work.
	// Return Parse's error as is, and ErrUsage or Usagef for bad arguments.
	Run  func(fs *flag.FlagSet, args []string) error
	Subs []*Command

	parent *Command
}

// ErrUsage reports bad arguments: Main prints the command's usage and returns 2.
var ErrUsage = errors.New("bad usage")

type usageError struct{ msg string }

func (e usageError) Error() string        { return e.msg }
func (e usageError) Is(target error) bool { return target == ErrUsage }

// Usagef is ErrUsage with a message, printed above the usage.
func Usagef(format string, a ...any) error { return usageError{fmt.Sprintf(format, a...)} }

// Stderr is where Main writes errors and usage.
var Stderr io.Writer = os.Stderr

// Main runs args (without the program name) and returns the exit code.
func (c *Command) Main(args []string) int {
	c.parent = nil
	return c.exec(args)
}

func (c *Command) exec(args []string) int {
	if len(args) > 0 {
		if s := c.Sub(args[0]); s != nil {
			s.parent = c
			return s.exec(args[1:])
		}
	}
	fs := flag.NewFlagSet(c.Path(), flag.ContinueOnError)
	fs.SetOutput(io.Discard) // Main prints usage itself
	var err error
	switch {
	case c.Run != nil:
		err = c.Run(fs, args)
	case len(args) == 0:
		err = ErrUsage
	case args[0] == "help" || args[0] == "-h" || args[0] == "-help" || args[0] == "--help":
		err = flag.ErrHelp
	default:
		err = Usagef("unknown command %q", args[0])
	}

	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		c.PrintUsage(fs)
		return 0
	case errors.Is(err, ErrUsage):
		if msg := err.Error(); msg != ErrUsage.Error() {
			fmt.Fprintf(Stderr, "%s: %s\n", c.Path(), msg)
		}
		c.PrintUsage(fs)
		return 2
	}
	fmt.Fprintf(Stderr, "%s: %v\n", c.Path(), err)
	return 1
}

// Parse parses fs's flags anywhere in args ("ls /img -json" = "ls -json /img") and
// returns the positional arguments. Its error (flag.ErrHelp for -h, a usage error
// for a bad flag) is meant to be returned from Run as is.
func Parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return pos, err
			}
			return pos, Usagef("%v", err)
		}
		if args = fs.Args(); len(args) == 0 {
			return pos, nil
		}
		pos, args = append(pos, args[0]), args[1:]
	}
}

// Sub returns the subcommand called name, or nil.
func (c *Command) Sub(name string) *Command {
	for _, s := range c.Subs {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// Path is the command as typed from the root, e.g. "tool files ls".
func (c *Command) Path() string {
	if c.parent == nil {
		return c.Name
	}
	return c.parent.Path() + " " + c.Name
}

// PrintUsage writes the synopsis, help, subcommands and fs's flags (fs may be nil) to Stderr.
func (c *Command) PrintUsage(fs *flag.FlagSet) {
	w := Stderr
	flags := fs != nil && hasFlags(fs)
	syn := c.Path()
	if len(c.Subs) > 0 {
		syn += " <command>"
	}
	if flags {
		syn += " [flags]"
	}
	if c.Args != "" {
		syn += " " + c.Args
	}
	fmt.Fprintf(w, "usage: %s\n", syn)
	if c.Help != "" {
		fmt.Fprintf(w, "\n%s\n", c.Help)
	}
	if len(c.Subs) > 0 {
		fmt.Fprintln(w, "\ncommands:")
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, s := range c.Subs {
			summary, _, _ := strings.Cut(s.Help, "\n")
			fmt.Fprintf(tw, "  %s\t%s\n", strings.TrimSpace(s.Name+" "+s.Args), summary)
		}
		tw.Flush()
		fmt.Fprintf(w, "\nRun \"%s <command> -h\" for its flags.\n", c.Path())
	}
	if flags {
		fmt.Fprintln(w, "\nflags:")
		fs.SetOutput(w)
		fs.PrintDefaults()
		fs.SetOutput(io.Discard)
	}
}

func hasFlags(fs *flag.FlagSet) bool {
	n := 0
	fs.VisitAll(func(*flag.Flag) { n++ })
	return n > 0
}

// Env returns the environment variable key, or def if it is unset or empty.
func Env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
