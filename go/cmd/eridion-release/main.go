// The maintainer's release program: it makes the update packages, and on the
// signing computer it creates keys, prepares the signed repository and
// checks it as an installation would. It never contacts anything and never
// publishes. The procedures are in docs/release/.
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/Jakoczig/eridion/go/internal/releasetool"
	"github.com/Jakoczig/eridion/go/internal/update"
)

const usage = `eridion-release <command>

  pack        --folder F --version V --revision R --os O --out FILE    make an update package (no keys)
  key-new     --role ROLE --out FILE                                   create an encrypted signing key
  key-public  --key FILE                                               print a key's public part
  root-new    --repository R --role ROLE=HEX[,HEX...]:THRESHOLD ...    write the next trust root, unsigned
  root-renew  --repository R                                           the same keys with a new date, unsigned
  root-check  --file FILE                                              hold a root to the production rules
  targets     --repository R [--add FILE ...] [--remove V ...]         write the next list of releases, unsigned
              --released DATE --notes FILE [--from V]
  sign        --repository R --file NAME --key FILE                    add one signature
  refresh     --repository R --snapshot-key FILE --timestamp-key FILE  sign the next snapshot and timestamp
  renew       --repository R --root FILE --snapshot-key FILE           new dates for what is published, and nothing else
              --timestamp-key FILE [--accept N] [--beyond N]           N: publish the signed list N.targets.json;
                                                                       number above N after restoring an old copy
  status      --repository R --root FILE                               dates of what is published; exit code 3 if one is near
  verify      --repository R --root FILE                               read everything as an installation would

Passphrases are asked for, each key's by itself. The renewal service
(docs/release/ct111.md) and tests with synthetic keys read them from files:

  refresh, renew   --snapshot-passphrase-file FILE --timestamp-passphrase-file FILE
                   a file for each key, always both
  every command    --passphrase-file FILE    one file for every key of the command

A file holds the passphrase as one line, exactly as it is typed, with the
spaces at its ends.
`

var errNear = errors.New("signed information expires soon or has expired")

type many []string

func (m *many) String() string     { return strings.Join(*m, " ") }
func (m *many) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "eridion-release:", err)
		if errors.Is(err, errNear) {
			os.Exit(3)
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	repository := f.String("repository", "", "")
	file := f.String("file", "", "")
	out := f.String("out", "", "")
	key := f.String("key", "", "")
	snapshotKey := f.String("snapshot-key", "", "")
	timestampKey := f.String("timestamp-key", "", "")
	passphrase := f.String("passphrase-file", "", "")
	snapshotPassphrase := f.String("snapshot-passphrase-file", "", "")
	timestampPassphrase := f.String("timestamp-passphrase-file", "", "")
	folder := f.String("folder", "", "")
	version := f.String("version", "", "")
	revision := f.String("revision", "", "")
	system := f.String("os", "", "")
	released := f.String("released", "", "")
	from := f.String("from", "", "")
	notes := f.String("notes", "", "")
	root := f.String("root", "", "")
	accept := f.Int64("accept", 0, "")
	beyond := f.Int64("beyond", 0, "")
	var roles, add, remove many
	f.Var(&roles, "role", "")
	f.Var(&add, "add", "")
	f.Var(&remove, "remove", "")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("unexpected argument " + f.Arg(0))
	}
	// Before anything is read: which file opens which of the two keys.
	given := map[string]bool{}
	f.Visit(func(v *flag.Flag) { given[v.Name] = true })
	if given["snapshot-passphrase-file"] || given["timestamp-passphrase-file"] {
		switch {
		case args[0] != "refresh" && args[0] != "renew":
			return errors.New("--snapshot-passphrase-file and --timestamp-passphrase-file are only for refresh and renew")
		case given["passphrase-file"]:
			return errors.New("give --passphrase-file for both keys, or a file for each key, not both")
		case *snapshotPassphrase == "" || *timestampPassphrase == "":
			return errors.New("--snapshot-passphrase-file and --timestamp-passphrase-file belong together, each with a file")
		}
	} else {
		*snapshotPassphrase, *timestampPassphrase = *passphrase, *passphrase
	}
	r := releasetool.Repository{Dir: *repository}
	if strings.Contains("root-new root-renew targets sign refresh renew status verify", args[0]) && *repository == "" {
		return errors.New("--repository is needed")
	}
	load := func(path, passphrase string) (*releasetool.Key, error) {
		if path == "" {
			return nil, errors.New("a key file is needed")
		}
		secret, err := ask("Passphrase for "+filepath.Base(path), passphrase)
		if err != nil {
			return nil, err
		}
		k, err := releasetool.LoadKey(path, secret)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		return k, nil
	}
	switch args[0] {
	case "pack":
		return pack(*folder, *out, update.Manifest{Version: *version, Revision: *revision, OS: *system, Arch: "amd64", DataFormat: update.DataFormat})
	case "key-new":
		if len(roles) != 1 || *out == "" {
			return errors.New("--role and --out are needed")
		}
		k, err := releasetool.NewKey()
		if err != nil {
			return err
		}
		secret, err := ask("New passphrase", *passphrase)
		if err != nil {
			return err
		}
		if *passphrase == "" {
			again, err := ask("The same passphrase again", "")
			if err != nil {
				return err
			}
			if !bytes.Equal(secret, again) {
				return errors.New("the passphrases differ; no key was written")
			}
		}
		if err = k.Save(*out, roles[0], secret); err != nil {
			return err
		}
		fmt.Println(hex.EncodeToString(k.Public()))
		return nil
	case "key-public":
		raw, err := os.ReadFile(*key)
		if err != nil {
			return err
		}
		var v struct{ Role, Public string }
		if err = json.Unmarshal(raw, &v); err != nil {
			return err
		}
		fmt.Println(v.Role, v.Public)
		return nil
	case "root-new":
		parsed, err := parseRoles(roles)
		if err != nil {
			return err
		}
		return written(r.NewRoot(parsed))
	case "root-renew":
		return written(r.NewRoot(nil))
	case "root-check":
		raw, err := os.ReadFile(*file)
		if err == nil {
			err = update.CheckProductionRoot(raw)
		}
		if err != nil {
			return err
		}
		fmt.Println("This root meets the production rules. SHA-256:", update.Fingerprint(raw))
		return nil
	case "targets":
		change := releasetool.Change{Remove: remove}
		var lines []string
		if len(add) > 0 {
			raw, err := os.ReadFile(*notes)
			if err != nil {
				return fmt.Errorf("--notes: %w", err)
			}
			if _, err = time.Parse(time.DateOnly, *released); err != nil {
				return errors.New("--released needs a date such as 2027-01-31")
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- ")); line != "" {
					lines = append(lines, line)
				}
			}
		}
		for _, path := range add {
			m, err := update.PackageManifest(path)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			change.Add = append(change.Add, releasetool.Package{Info: update.Describe(m, *released, *from, lines), File: path})
		}
		return written(r.NewTargets(change))
	case "sign":
		k, err := load(*key, *passphrase)
		if err != nil {
			return err
		}
		return r.Sign(*file, k)
	case "refresh":
		s, err := load(*snapshotKey, *snapshotPassphrase)
		if err != nil {
			return err
		}
		t, err := load(*timestampKey, *timestampPassphrase)
		if err != nil {
			return err
		}
		return r.Refresh(s, t)
	case "renew":
		trusted, err := os.ReadFile(*root)
		if err != nil {
			return fmt.Errorf("--root: %w", err)
		}
		if *accept < 0 || *beyond < 0 {
			return errors.New("versions are positive")
		}
		s, err := load(*snapshotKey, *snapshotPassphrase)
		if err != nil {
			return err
		}
		t, err := load(*timestampKey, *timestampPassphrase)
		if err != nil {
			return err
		}
		done, err := r.Renew(trusted, s, t, releasetool.Renewal{Accept: *accept, Beyond: *beyond})
		if err != nil {
			return err
		}
		fmt.Printf("Published list of releases %d with snapshot %d and timestamp %d\n", done.Targets, done.Snapshot, done.Timestamp)
		for _, name := range done.Added {
			fmt.Println("  now offered:", name)
		}
		return nil
	case "status":
		trusted, err := os.ReadFile(*root)
		if err != nil {
			return fmt.Errorf("--root: %w", err)
		}
		all, err := r.Status(trusted)
		if err != nil {
			return err
		}
		var near error
		for _, e := range all {
			left, mark := e.Left(time.Now()), ""
			if left < releasetool.Warnings[e.Role] {
				near, mark = errNear, "  NEEDS ATTENTION"
			}
			fmt.Printf("%-9s version %-4d until %s (%d days)%s\n", e.Role, e.Version, e.Expires.UTC().Format(time.DateOnly), left, mark)
		}
		return near
	case "verify":
		raw, err := os.ReadFile(*root)
		if err != nil {
			return fmt.Errorf("--root: %w", err)
		}
		found, err := update.Audit(context.Background(), raw, *repository)
		if err != nil {
			return err
		}
		sort.Slice(found, func(i, j int) bool { return found[i].TargetPath() < found[j].TargetPath() })
		fmt.Println("An installation with trust root", update.Fingerprint(raw)[:16], "accepts this repository. It offers:")
		for _, info := range found {
			fmt.Printf("  %s %s/%s  revision %s\n", info.Version, info.OS, info.Arch, info.Revision[:12])
		}
		return nil
	}
	return errors.New("unknown command " + args[0])
}

func written(name string, err error) error {
	if err == nil {
		fmt.Println(name)
	}
	return err
}

func pack(folder, out string, m update.Manifest) error {
	if folder == "" || out == "" {
		return errors.New("--folder and --out are needed")
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	m, err = update.Pack(folder, m, f)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(out)
		return err
	}
	// The installers carry the same folder with the same manifest.
	return update.WriteManifest(folder, m)
}

func parseRoles(all []string) (map[string]releasetool.Role, error) {
	out := map[string]releasetool.Role{}
	for _, v := range all {
		name, rest, ok := strings.Cut(v, "=")
		keys, threshold, ok2 := strings.Cut(rest, ":")
		n, err := strconv.Atoi(threshold)
		if !ok || !ok2 || err != nil {
			return nil, fmt.Errorf("unreadable role %q", v)
		}
		role := releasetool.Role{Threshold: n}
		for _, k := range strings.Split(keys, ",") {
			raw, err := hex.DecodeString(k)
			if err != nil || len(raw) != ed25519.PublicKeySize {
				return nil, fmt.Errorf("unreadable public key %q", k)
			}
			role.Keys = append(role.Keys, raw)
		}
		out[name] = role
	}
	return out, nil
}

func ask(what, file string) ([]byte, error) {
	if file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		// Only the line end belongs to the file. Everything else, spaces at
		// the ends as well, is the passphrase as it was typed for the key.
		line, ended := bytes.CutSuffix(raw, []byte("\n"))
		if ended {
			line = bytes.TrimSuffix(line, []byte("\r"))
		}
		if len(line) == 0 {
			return nil, errors.New("the passphrase file " + file + " is empty")
		}
		if bytes.ContainsAny(line, "\r\n") {
			return nil, errors.New("the passphrase file " + file + " has more than one line")
		}
		return line, nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil, errors.New("passphrases are only read from a terminal")
	}
	fmt.Fprint(os.Stderr, what+": ")
	raw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return raw, err
}
