package diaglog

import "testing"

// 19 December: account names in home-directory paths never reach exports.
func TestRedactTextRemovesHomeDirectoryUsers(t *testing.T) {
	for in, want := range map[string]string{
		`open C:\Users\Alice Smith\Saved Games\x.log: denied`: `open C:\Users\[USER]\Saved Games\x.log: denied`,
		`C:/Users/alice/AppData/Local/ERIDION`:                `C:/Users/[USER]/AppData/Local/ERIDION`,
		`stat /home/alice/.local/share/eridion: no such file`: `stat /home/[USER]/.local/share/eridion: no such file`,
		`path="/Users/bob/Library/Logs"`:                      `path="/Users/[USER]/Library/Logs"`,
		`Fixture Alpha / 12 LY`:                               `Fixture Alpha / 12 LY`,
		`denied; apikey=SYNTHETIC-KEY-1, retry`:               `denied; apikey=[REDACTED], retry`,
		`refresh_token: "SYNTHETIC-R" expired`:                `refresh_token: [REDACTED]" expired`,
		`Token=abc123 Password = hunter2`:                     `Token=[REDACTED] Password = [REDACTED]`,
		`3 tokens queued; state=queued`:                       `3 tokens queued; state=queued`,
	} {
		if got := RedactText(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
