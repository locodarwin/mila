package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"text/tabwriter"

	"github.com/locodarwin/mila/server/internal/config"
	"github.com/locodarwin/mila/server/internal/office"
)

const officeUsage = `usage: mila office install [--from <folder>] [settings flags]
       mila office status [settings flags]`

// officeRun installs the Word and Excel editors in the data directory, or
// says which are there. Both work with the server running; it serves what
// it found when it started, so restart it after an install.
func officeRun(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(officeUsage)
	}
	switch args[0] {
	case "install":
		return officeInstall(args[1:], out)
	case "status":
		return officeStatus(args[1:], out)
	}
	return errors.New(officeUsage)
}

// splitFrom takes --from <folder> (or --from=<folder>) out of args, leaving
// the settings flags.
func splitFrom(args []string) (string, []string, error) {
	from := ""
	var rest []string
	for i := 0; i < len(args); i++ {
		a := strings.TrimPrefix(strings.TrimPrefix(args[i], "-"), "-")
		flagged := strings.HasPrefix(args[i], "-")
		if flagged && a == "from" {
			if i+1 >= len(args) {
				return "", nil, errors.New("--from needs a folder")
			}
			from = args[i+1]
			i++
		} else if v, ok := strings.CutPrefix(a, "from="); ok && flagged {
			from = v
		} else {
			rest = append(rest, args[i])
		}
	}
	return from, rest, nil
}

func officeInstall(args []string, out io.Writer) error {
	from, rest, err := splitFrom(args)
	if err != nil {
		return err
	}
	cfg, err := config.LoadFromOS("mila office install", rest)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	in := office.Installer{Dir: office.Dir(cfg.DataDir), From: from, Log: out}
	if err := in.Install(ctx, office.Pinned); err != nil {
		return err
	}
	if cfg.OfficeOriginURL() == "" {
		_, err = fmt.Fprintln(out, "Mila serves them once its editor is wordcraft: MILA_EDITOR=wordcraft with MILA_OFFICE_ORIGIN set; see docs/self-hosting.md. Then restart Mila.")
	} else {
		_, err = fmt.Fprintf(out, "Restart Mila to serve them at %s, or open Settings, Admin, Editing, which serves them at once.\n", cfg.OfficeOriginURL())
	}
	return err
}

func officeStatus(args []string, out io.Writer) error {
	cfg, err := config.LoadFromOS("mila office status", args)
	if err != nil {
		return err
	}
	dir := office.Dir(cfg.DataDir)
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "EDITOR\tINSTALLED\tTHIS MILA'S")
	for _, st := range office.Status(dir) {
		v := st.Version
		if v == "" {
			v = "no"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\n", st.App, v, st.Pinned)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	where := "off: this Mila's editor is " + cfg.EditorChoice() + ", not wordcraft (MILA_EDITOR)"
	if o := cfg.OfficeOriginURL(); o != "" {
		where = "served at " + o
		if cfg.OfficeListen != "" {
			where += ", listening on " + cfg.OfficeListen
		}
	}
	_, err = fmt.Fprintf(out, "Folder: %s\nEditing Word and Excel files: %s\n", dir, where)
	return err
}
