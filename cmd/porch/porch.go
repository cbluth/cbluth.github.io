// Command porch serves the site (no command) and is its API client.
// The handlers are in pkg/cmd; pkg/cli parses flags and prints usage.
package main

import (
	"flag"
	"fmt"
	"os"

	"cobin.io/pkg/cli"
	"cobin.io/pkg/cmd"
)

var version = "dev" // set with -ldflags "-X main.version=..."

func main() {
	files := &cli.Command{
		Name: "files",
		Help: "manage overlay files (served in front of the upstream)",
		Subs: []*cli.Command{{
			Run:  cmd.FilesLs,
			Name: "ls", Args: "[PREFIX]",
			Help: "list files",
		}, {
			Run:  cmd.FilesGet,
			Name: "get", Args: "PATH",
			Help: "download a file",
		}, {
			Run:  cmd.FilesStat,
			Name: "stat", Args: "PATH",
			Help: "show a file's metadata",
		}, {
			Run:  cmd.FilesPut,
			Name: "put", Args: "FILE [PATH]",
			Help: "upload; PATH ending in / is a folder",
		}, {
			Run:  cmd.FilesMv,
			Name: "mv", Args: "PATH NEWPATH",
			Help: "rename; NEWPATH ending in / keeps the name",
		}, {
			Run:  cmd.FilesRm,
			Name: "rm", Args: "PATH...",
			Help: "delete (-if SHA with one PATH)",
		}, {
			Run:  cmd.FilesSync,
			Name: "sync", Args: "DIR [PREFIX]",
			Help: "make PREFIX (default /) match DIR",
		}, {
			Run:  cmd.FilesPull,
			Name: "pull", Args: "PREFIX DIR",
			Help: "download PREFIX's files into DIR, to commit (not private, pinned or drafts)",
		}, {
			Run:  cmd.FilesPrune,
			Name: "prune", Args: "[PREFIX]",
			Help: "delete the files GitHub Pages serves byte for byte (-upstream URL)",
		}},
	}

	site := &cli.Command{
		Name: "porch",
		Help: "Without a command, serve: defaults, then -config, then env.",
		Run:  cmd.Serve(version),
		Subs: []*cli.Command{{
			Name: "run",
			Help: "your own site on this machine, no setup (data: ~/.local/share/porch)",
			Run:  cmd.RunSite(version),
		}, {
			Name: "admin-link",
			Help: "a new one-time link that signs a browser in as porch run's admin",
			Run:  cmd.AdminLink,
		}, {
			Name: "api", Args: "PATH",
			Help: "signed request to $PORCH_URL/api/PATH",
			Run:  cmd.API,
		}, {
			Name: "request", Args: "URL",
			Help: "signed request to any https URL",
			Run:  cmd.Request,
		}, files, {
			Name: "put", Args: "FILE [PATH]",
			Help: "upload a file (porch files put)",
			Run:  cmd.FilesPut,
		}, {
			Name: "sign", Args: "URL",
			Help: "print signature headers, for curl -H @-",
			Run:  cmd.Sign,
		}, {
			Name: "login", Args: "[CODE]",
			Help: "approve a browser sign-in (/#!/admin); no CODE: a QR code for a phone",
			Run:  cmd.Login,
		}, {
			Name: "discover", Args: "[URL]",
			Help: "verify a site's /.well-known/site.json",
			Run:  cmd.Discover,
		}, {
			Name: "keygen",
			Help: "new Ed25519 key (PEM, 0600); prints its public key",
			Run:  cmd.Keygen,
		}, {
			Name: "blog-index", Args: "DIR",
			Help: "print DIR's posts as JSON (the build's blog/index.json)",
			Run:  cmd.BlogIndex,
		}, {
			Name: "blog-pages", Args: "DIR OUT",
			Help: "a page per post in DIR: OUT/<slug>/index.html (the build's /blog/<slug>/)",
			Run:  cmd.BlogPages,
		}, {
			Name: "music-pull", Args: "DIR",
			Help: "copy the site's converted tracks into DIR (for GitHub Pages)",
			Run:  cmd.MusicPull,
		}, {
			Name: "version",
			Help: "print porch's version",
			Run: func(fs *flag.FlagSet, args []string) error {
				if _, err := cli.Parse(fs, args); err != nil {
					return err
				}
				fmt.Println(version)
				return nil
			},
		}, {
			Name: "pubkey",
			Help: "print a key's public key, for api.public_keys",
			Run:  cmd.Pubkey,
		}, {
			Name: "certgen",
			Help: "self-signed server cert: DIR/site.{crt,key}",
			Run:  cmd.Certgen,
		}},
	}

	os.Exit(site.Main(os.Args[1:]))
}
