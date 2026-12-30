package main

import (
	"fmt"
	"os"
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
