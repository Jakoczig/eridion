package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Synthetic passphrases, one for each key.
const (
	offline  = "synthetic offline passphrase"
	snapshot = "synthetic snapshot passphrase"
	stamp    = "synthetic timestamp passphrase"
)

// desk is a signing computer with synthetic keys, whose update repository
// is published once.
type desk struct {
	t    *testing.T
	dir  string
	repo string
}

func (d desk) path(name string) string { return filepath.Join(d.dir, name) }

func (d desk) put(name, text string) string {
	d.t.Helper()
	if err := os.WriteFile(d.path(name), []byte(text), 0o600); err != nil {
		d.t.Fatal(err)
	}
	return d.path(name)
}

func (d desk) run(args ...string) {
	d.t.Helper()
	if err := run(args); err != nil {
		d.t.Fatal(args[0], err)
	}
}

// newDesk makes the keys with these passphrases for snapshot and timestamp.
func newDesk(t *testing.T, forSnapshot, forTimestamp string) desk {
	t.Helper()
	d := desk{t: t, dir: t.TempDir()}
	d.repo = d.path("updates")
	public := map[string]string{}
	for _, k := range []struct{ name, role, secret string }{
		{"root-1", "root", offline}, {"root-2", "root", offline}, {"root-3", "root", offline}, {"targets", "targets", offline},
		{"snapshot", "snapshot", forSnapshot}, {"timestamp", "timestamp", forTimestamp},
	} {
		// The line end belongs to the file, not to the passphrase.
		d.run("key-new", "--role", k.role, "--out", d.path(k.name+".key"), "--passphrase-file", d.put(k.name+".passphrase", k.secret+"\n"))
		raw, err := os.ReadFile(d.path(k.name + ".key"))
		var v struct{ Public string }
		if err != nil || json.Unmarshal(raw, &v) != nil {
			t.Fatal(err)
		}
		public[k.name] = v.Public
	}
	d.run("root-new", "--repository", d.repo, "--role", fmt.Sprintf("root=%s,%s,%s:2", public["root-1"], public["root-2"], public["root-3"]),
		"--role", "targets="+public["targets"]+":1", "--role", "snapshot="+public["snapshot"]+":1", "--role", "timestamp="+public["timestamp"]+":1")
	d.run("targets", "--repository", d.repo)
	for _, s := range [][2]string{{"1.root.json", "root-1"}, {"1.root.json", "root-3"}, {"1.targets.json", "targets"}} {
		d.run("sign", "--repository", d.repo, "--file", s[0], "--key", d.path(s[1]+".key"), "--passphrase-file", d.path(s[1]+".passphrase"))
	}
	return d
}

// command is one of the two that sign with both renewal keys.
func (d desk) command(name string, more ...string) []string {
	args := []string{name, "--repository", d.repo, "--snapshot-key", d.path("snapshot.key"), "--timestamp-key", d.path("timestamp.key")}
	if name == "renew" {
		args = append(args, "--root", filepath.Join(d.repo, "metadata", "1.root.json"))
	}
	return append(args, more...)
}

func (d desk) distinct() []string {
	return []string{"--snapshot-passphrase-file", d.path("snapshot.passphrase"), "--timestamp-passphrase-file", d.path("timestamp.passphrase")}
}

func (d desk) version() int64 {
	d.t.Helper()
	raw, err := os.ReadFile(filepath.Join(d.repo, "metadata", "timestamp.json"))
	var v struct{ Signed struct{ Version int64 } }
	if err != nil || json.Unmarshal(raw, &v) != nil {
		d.t.Fatal(err)
	}
	return v.Signed.Version
}

// published is every file of the repository with its content and time.
func (d desk) published() string {
	d.t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(d.repo, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		fmt.Fprintln(&all, path, info.Mode(), info.ModTime().UnixNano())
		if !e.IsDir() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			all.Write(raw)
		}
		return nil
	})
	if err != nil {
		d.t.Fatal(err)
	}
	return all.String()
}

// refused runs a command that must fail for this reason and change nothing.
func (d desk) refused(what, reason string, args []string) {
	d.t.Helper()
	before := d.published()
	err := run(args)
	if err == nil {
		d.t.Errorf("%s: accepted", what)
	} else if !strings.Contains(err.Error(), reason) {
		d.t.Errorf("%s: %q does not say %q", what, err, reason)
	} else if strings.Contains(err.Error(), "synthetic") {
		d.t.Errorf("%s: the message shows a passphrase: %q", what, err)
	}
	if d.published() != before {
		d.t.Errorf("%s: the published files changed", what)
	}
}

// Each renewal key can have a passphrase of its own (maintainer decision of
// 30 December), and a refused attempt never changes what is published.
func TestRenewalKeysWithTheirOwnPassphrases(t *testing.T) {
	d := newDesk(t, snapshot, stamp)
	d.refused("a check before the first release", "nothing is published yet", d.command("renew", d.distinct()...))
	d.run(d.command("renew", append(d.distinct(), "--accept", "1")...)...)
	d.run(d.command("renew", d.distinct()...)...)
	d.run(d.command("refresh", d.distinct()...)...)
	d.run("verify", "--repository", d.repo, "--root", filepath.Join(d.repo, "metadata", "1.root.json"))
	if d.version() != 3 {
		t.Fatal("version", d.version())
	}

	s, ts, shared := "--snapshot-passphrase-file", "--timestamp-passphrase-file", "--passphrase-file"
	good, goodStamp := d.path("snapshot.passphrase"), d.path("timestamp.passphrase")
	wrong, empty := d.put("wrong", "synthetic wrong passphrase"), d.put("empty", "\n")
	missing := d.path("missing")
	for _, name := range []string{"renew", "refresh"} {
		for _, c := range []struct {
			what, reason string
			args         []string
		}{
			{"only the snapshot's file", "together", []string{s, good}},
			{"only the timestamp's file", "together", []string{ts, goodStamp}},
			{"an empty name for the snapshot", "together", []string{s, "", ts, goodStamp}},
			{"an empty name for the timestamp", "together", []string{s, good, ts, ""}},
			{"two empty names", "together", []string{s, "", ts, ""}},
			{"both ways", "not both", []string{s, good, ts, goodStamp, shared, good}},
			{"both ways, one incomplete", "not both", []string{s, good, shared, good}},
			{"both ways, the shared one empty", "not both", []string{s, good, ts, goodStamp, shared, ""}},
			{"the snapshot's for both", "timestamp.key: wrong passphrase", []string{shared, good}},
			{"the timestamp's for both", "snapshot.key: wrong passphrase", []string{shared, goodStamp}},
			{"exchanged", "snapshot.key: wrong passphrase", []string{s, goodStamp, ts, good}},
			{"wrong for the snapshot", "snapshot.key: wrong passphrase", []string{s, wrong, ts, goodStamp}},
			{"wrong for the timestamp", "timestamp.key: wrong passphrase", []string{s, good, ts, wrong}},
			{"an empty file for the snapshot", "is empty", []string{s, empty, ts, goodStamp}},
			{"an empty file for the timestamp", "is empty", []string{s, good, ts, empty}},
			{"no file for the snapshot", "missing", []string{s, missing, ts, goodStamp}},
			{"no file for the timestamp", "missing", []string{s, good, ts, missing}},
			{"no terminal to ask at", "only read from a terminal", nil},
		} {
			d.refused(name+": "+c.what, c.reason, d.command(name, c.args...))
		}
		// Right passphrases, but each key in the other's place.
		exchanged := d.command(name, s, goodStamp, ts, good)
		for i, a := range exchanged {
			switch a {
			case d.path("snapshot.key"):
				exchanged[i] = d.path("timestamp.key")
			case d.path("timestamp.key"):
				exchanged[i] = d.path("snapshot.key")
			}
		}
		d.refused(name+": exchanged keys", "key of the present root", exchanged)
	}
	d.refused("a new list", "timestamp.key: wrong passphrase", d.command("renew", s, good, ts, wrong, "--accept", "2"))

	// Other commands use one key: there the two options say nothing.
	for _, args := range [][]string{
		{"sign", "--repository", d.repo, "--file", "1.targets.json", "--key", d.path("targets.key")},
		{"key-new", "--role", "targets", "--out", d.path("new.key")},
		{"status", "--repository", d.repo, "--root", filepath.Join(d.repo, "metadata", "1.root.json")},
	} {
		d.refused(args[0], "only for refresh and renew", append(args, d.distinct()...))
	}
	if _, err := os.Stat(d.path("new.key")); !os.IsNotExist(err) {
		t.Error("a key was written")
	}

	d.run(d.command("renew", d.distinct()...)...)
	if d.version() != 4 {
		t.Fatal("version", d.version())
	}
}

// What worked before still does: one file for both keys.
func TestRenewalKeysWithOnePassphrase(t *testing.T) {
	d := newDesk(t, snapshot, snapshot)
	d.run(d.command("renew", "--passphrase-file", d.path("snapshot.passphrase"), "--accept", "1")...)
	d.run(d.command("refresh", "--passphrase-file", d.path("timestamp.passphrase"))...)
	d.run(d.command("renew", "--snapshot-passphrase-file", d.path("snapshot.passphrase"), "--timestamp-passphrase-file", d.path("snapshot.passphrase"))...)
	if d.version() != 3 {
		t.Fatal("version", d.version())
	}
	d.refused("a wrong one", "snapshot.key: wrong passphrase", d.command("renew", "--passphrase-file", d.path("targets.passphrase")))
}
