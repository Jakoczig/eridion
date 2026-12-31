package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// typed runs a command at a terminal at which these lines are typed.
func typed(t *testing.T, args []string, lines ...string) error {
	t.Helper()
	keyboard, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer keyboard.Close()
	if err = unix.IoctlSetPointerInt(int(keyboard.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(int(keyboard.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	terminal, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	for _, line := range lines {
		if _, err = keyboard.WriteString(line + "\n"); err != nil {
			t.Fatal(err)
		}
	}
	before := os.Stdin
	os.Stdin = terminal
	defer func() { os.Stdin = before }()
	return run(args)
}

// Without a file each key's passphrase is asked for by itself.
func TestRenewalKeysAtATerminal(t *testing.T) {
	d := newDesk(t, snapshot, stamp)
	if err := typed(t, d.command("renew", "--accept", "1"), snapshot, stamp); err != nil {
		t.Fatal(err)
	}
	if err := typed(t, d.command("refresh"), snapshot, stamp); err != nil {
		t.Fatal(err)
	}
	if d.version() != 2 {
		t.Fatal("version", d.version())
	}
	before := d.published()
	for _, name := range []string{"renew", "refresh"} {
		if typed(t, d.command(name), snapshot, snapshot) == nil || typed(t, d.command(name), stamp, snapshot) == nil {
			t.Error(name, "accepted a wrong passphrase")
		}
		// One option does not make the other key's passphrase a question.
		if typed(t, d.command(name, "--snapshot-passphrase-file", d.path("snapshot.passphrase")), stamp) == nil {
			t.Error(name, "asked for the missing one")
		}
	}
	if d.published() != before {
		t.Error("the published files changed")
	}
}

// A passphrase from a file is the one that was typed when the key was made,
// also with spaces at its ends: only the line end belongs to the file.
func TestPassphraseFilesKeepSpaces(t *testing.T) {
	d := newDesk(t, snapshot, stamp)
	for i, secret := range []string{"  synthetic leading", "synthetic trailing  ", "\tsynthetic tabs\t", "              ", "\u00a0synthetic wide\u3000", "synthetic plain"} {
		key := d.path(fmt.Sprintf("spaces-%d.key", i))
		if err := typed(t, []string{"key-new", "--role", "targets", "--out", key}, secret, secret); err != nil {
			t.Fatalf("%q: %v", secret, err)
		}
		opens := func(content string) error {
			return run([]string{"sign", "--repository", d.repo, "--file", "1.targets.json", "--key", key, "--passphrase-file", d.put("typed", content)})
		}
		for _, end := range []string{"", "\n", "\r\n"} {
			// The key is no key of this repository; it only has to open.
			if err := opens(secret + end); err != nil && strings.Contains(err.Error(), "passphrase") {
				t.Errorf("%q with line end %q: %v", secret, end, err)
			}
		}
		if trimmed := strings.TrimSpace(secret); trimmed != secret && trimmed != "" {
			if err := opens(trimmed); err == nil || !strings.Contains(err.Error(), "wrong passphrase") {
				t.Errorf("%q opens without its spaces: %v", secret, err)
			}
		}
		if err := opens(" " + secret); err == nil || !strings.Contains(err.Error(), "wrong passphrase") {
			t.Errorf("%q opens with another space: %v", secret, err)
		}
	}
	// Nobody can type more than one line: such a file is a mistake.
	for _, content := range []string{offline + "\n\n", "\n" + offline, offline + "\nsecond\n", offline + "\r\r\n"} {
		d.refused(fmt.Sprintf("%d lines", strings.Count(content, "\n")), "one line", d.command("renew", "--passphrase-file", d.put("lines", content)))
	}
}

// The same for the two files of the renewal, as the services read them.
func TestRenewalKeysWithSpacesInTheirPassphrases(t *testing.T) {
	d := newDesk(t, "  "+snapshot, stamp+" ")
	d.run(d.command("renew", append(d.distinct(), "--accept", "1")...)...)
	if err := typed(t, d.command("renew"), "  "+snapshot, stamp+" "); err != nil {
		t.Fatal(err)
	}
	d.refused("without the leading spaces", "snapshot.key: wrong passphrase", d.command("renew", "--snapshot-passphrase-file", d.put("bare", snapshot), "--timestamp-passphrase-file", d.path("timestamp.passphrase")))
}
