// porch files: manage the overlay (your files served in front of the
// proxied site).
//
//	porch files ls [PREFIX]         # path size type sha uploaded (-json)
//	porch files get PATH [-o FILE]  # contents to stdout, or FILE
//	porch files stat PATH           # metadata as JSON
//	porch files put FILE [PATH]     # upsert; PATH ending in / is a folder
//	    -new: fail if it exists; -if SHA: only replace that version
//	porch files mv PATH NEWPATH     # NEWPATH ending in / keeps the name
//	    -type T: also change the type; -if SHA
//	porch files rm PATH... [-if SHA]
//	porch files sync DIR [PREFIX]   # upload new/changed files (default /)
//	    -delete: also remove remote files not in DIR
//	    -n: show the plan only; -all: include dotfiles
//	    -x GLOB: skip files/folders with matching names (repeatable)
//	porch files pull PREFIX DIR     # the other way, to commit (see pull.go)
//	porch files prune [PREFIX]      # delete what GitHub Pages serves byte for byte
//
// porch put is porch files put. SHA is a sha256 prefix (12+ hex chars),
// as ls shows it.

package cmd

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"cobin.io/pkg/cli"
	"cobin.io/pkg/client"
	"cobin.io/pkg/overlay"
)

// call opens a connection and does one request, 4xx/5xx as an error.
func call(o *client.Options, method, target string, body []byte,
	ctype string) (*client.Result, error) {
	c, err := client.Open(*o)
	if err != nil {
		return nil, err
	}
	return c.Call(method, target, body, ctype)
}

// FilesLs is "porch files ls".
func FilesLs(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	asJSON := fs.Bool("json", false, "print the raw JSON")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return cli.ErrUsage
	}
	q := url.Values{}
	if len(pos) == 1 {
		q.Set("prefix", "/"+strings.TrimPrefix(pos[0], "/"))
	}
	target := client.APIURL(o.URL, "/files")
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	r, err := call(o, "GET", target, nil, "")
	if err != nil {
		return err
	}
	if *asJSON {
		os.Stdout.Write(r.Body)
		return nil
	}
	var list struct{ Files []overlay.Meta }
	if err := json.Unmarshal(r.Body, &list); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PATH\tSIZE\tTYPE\tSHA\tUPLOADED")
	for _, m := range list.Files {
		up := m.Uploaded.Local().Format("2006-01-02 15:04")
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			m.Path, humanSize(m.Size), m.Type, m.SHA256[:12], up)
	}
	return tw.Flush()
}

// FilesGet is "porch files get".
func FilesGet(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	out := fs.String("o", "", "write to this file instead of stdout")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return cli.ErrUsage
	}
	target := client.FileURL(o.URL, pos[0], nil)
	r, err := call(o, "GET", target, nil, "")
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = os.Stdout.Write(r.Body)
		return err
	}
	return os.WriteFile(*out, r.Body, 0o644)
}

// FilesStat is "porch files stat".
func FilesStat(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return cli.ErrUsage
	}
	target := client.FileURL(o.URL, pos[0], url.Values{"meta": {""}})
	r, err := call(o, "GET", target, nil, "")
	if err != nil {
		return err
	}
	var m overlay.Meta
	if err := json.Unmarshal(r.Body, &m); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	fmt.Println(string(b))
	return nil
}

// FilesPut is "porch files put".
func FilesPut(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	create := fs.Bool("new", false, "fail if the path already exists")
	ifSHA := fs.String("if", "",
		"only replace the file with this sha256 (prefix)")
	ctype := fs.String("type", "",
		"Content-Type (default: from the file extension)")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || len(pos) > 2 {
		return cli.ErrUsage
	}
	body, ct, err := client.ReadBody("@"+pos[0], *ctype)
	if err != nil {
		return err
	}
	q := url.Values{}
	if *create {
		q.Set("new", "")
	}
	if *ifSHA != "" {
		q.Set("if", *ifSHA)
	}
	target := client.FileURL(o.URL, putPath(pos[0], pos[1:]), q)
	r, err := call(o, "PUT", target, body, ct)
	if err != nil {
		return err
	}
	return printMeta(r, "put")
}

// FilesMv is "porch files mv".
func FilesMv(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	ctype := fs.String("type", "", "also change the Content-Type")
	ifSHA := fs.String("if", "", "only if the file has this sha256 (prefix)")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return cli.ErrUsage
	}
	to := pos[1]
	if strings.HasSuffix(to, "/") {
		to += path.Base(pos[0])
	}
	body, _ := json.Marshal(map[string]string{
		"path": "/" + strings.TrimPrefix(to, "/"),
		"type": *ctype,
	})
	q := url.Values{}
	if *ifSHA != "" {
		q.Set("if", *ifSHA)
	}
	target := client.FileURL(o.URL, pos[0], q)
	r, err := call(o, "PATCH", target, body, "application/json")
	if err != nil {
		return err
	}
	return printMeta(r, "moved to")
}

// FilesRm is "porch files rm".
func FilesRm(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	ifSHA := fs.String("if", "",
		"only if the file has this sha256 (prefix); one PATH only")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 || (*ifSHA != "" && len(pos) != 1) {
		return cli.ErrUsage
	}
	c, err := client.Open(*o)
	if err != nil {
		return err
	}
	q := url.Values{}
	if *ifSHA != "" {
		q.Set("if", *ifSHA)
	}
	var failed int
	for _, p := range pos {
		_, err := c.Call("DELETE", client.FileURL(o.URL, p, q), nil, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", p, err)
			failed++
			continue
		}
		fmt.Println("deleted", "/"+strings.TrimPrefix(p, "/"))
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d not deleted", failed, len(pos))
	}
	return nil
}

// globs is a repeatable flag.
type globs []string

func (g *globs) String() string { return strings.Join(*g, ",") }
func (g *globs) Set(v string) error {
	if _, err := filepath.Match(v, ""); err != nil {
		return err
	}
	*g = append(*g, v)
	return nil
}

func printMeta(r *client.Result, verb string) error {
	var m overlay.Meta
	if err := json.Unmarshal(r.Body, &m); err != nil {
		return err
	}
	fmt.Printf("%s %s  (%s, %s, sha %s)\n",
		verb, m.Path, humanSize(m.Size), m.Type, m.SHA256[:12])
	return nil
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1fK", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%dB", n)
}

// putPath is where a file is stored: the given path, or a folder (ending
// in /) plus the file's name, or /name.
func putPath(file string, to []string) string {
	name := filepath.Base(file)
	if len(to) == 0 || to[0] == "" {
		return "/" + name
	}
	p := "/" + strings.TrimPrefix(to[0], "/")
	if strings.HasSuffix(p, "/") {
		p += name
	}
	return p
}

// FilesSync is "porch files sync".
func FilesSync(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	withDelete := fs.Bool("delete", false,
		"also delete remote files under PREFIX that are not in DIR")
	dryRun := fs.Bool("n", false, "show what would change, change nothing")
	all := fs.Bool("all", false, "include dotfiles and dot-directories")
	var exclude globs
	fs.Var(&exclude, "x",
		"skip files and folders whose name matches this glob (repeatable)")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || len(pos) > 2 {
		return cli.ErrUsage
	}
	dir, prefix := pos[0], "/"
	if len(pos) == 2 {
		prefix = "/" + strings.Trim(pos[1], "/") + "/"
		if prefix == "//" {
			prefix = "/"
		}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("%s: not a directory", dir)
	}

	local, skipped, err := client.LocalFiles(dir, prefix, *all, exclude...)
	if err != nil {
		return err
	}
	c, err := client.Open(*o)
	if err != nil {
		return err
	}
	q := url.Values{"prefix": {prefix}}
	listURL := client.APIURL(o.URL, "/files") + "?" + q.Encode()
	r, err := c.Call("GET", listURL, nil, "")
	if err != nil {
		return err
	}
	var list struct{ Files []overlay.Meta }
	if err := json.Unmarshal(r.Body, &list); err != nil {
		return err
	}
	plan := client.PlanSync(local, list.Files, *withDelete)
	plan.Skipped = skipped

	for _, p := range plan.Skipped {
		fmt.Fprintf(os.Stderr, "skip %s (not a valid site path)\n", p)
	}
	var failed, uploaded, deleted int
	for _, f := range plan.Upload {
		mark, q := "+", url.Values{"new": {""}}
		if f.Remote != nil {
			mark, q = "~", url.Values{"if": {f.Remote.SHA256}}
		}
		fmt.Printf("%s %s  (%s)\n", mark, f.Path, humanSize(f.Size))
		if *dryRun {
			continue
		}
		body, ct, err := client.ReadBody("@"+f.Local, "")
		if err == nil {
			target := client.FileURL(o.URL, f.Path, q)
			_, err = c.Call("PUT", target, body, ct)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "  %s: %v\n", f.Path, err)
			failed++
			continue
		}
		uploaded++
	}
	for _, m := range plan.Delete {
		fmt.Printf("- %s\n", m.Path)
		if *dryRun {
			continue
		}
		q := url.Values{"if": {m.SHA256}}
		_, err := c.Call("DELETE", client.FileURL(o.URL, m.Path, q), nil, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "  %s: %v\n", m.Path, err)
			failed++
			continue
		}
		deleted++
	}

	summary := fmt.Sprintf("%d uploaded, %d deleted, %d unchanged",
		uploaded, deleted, plan.Same)
	if *dryRun {
		summary = fmt.Sprintf(
			"dry run: %d to upload, %d to delete, %d unchanged",
			len(plan.Upload), len(plan.Delete), plan.Same)
	}
	if !*withDelete {
		extra := 0
		for _, m := range list.Files {
			if _, ok := local[m.Path]; !ok {
				extra++
			}
		}
		if extra > 0 {
			summary += fmt.Sprintf(
				", %d remote-only kept (-delete removes them)", extra)
		}
	}
	fmt.Println(summary)
	if failed > 0 || len(plan.Skipped) > 0 {
		return fmt.Errorf("%d failed, %d skipped", failed, len(plan.Skipped))
	}
	return nil
}
