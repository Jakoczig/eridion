package update_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"

	"github.com/Jakoczig/eridion/go/internal/releasetool"
	"github.com/Jakoczig/eridion/go/internal/update"
)

func (o *origin) renew(r releasetool.Renewal) (releasetool.Renewed, error) {
	return o.repo.Renew(o.root, o.keys["snapshot"], o.keys["timestamp"], r)
}

func (o *origin) file(name string) string { return filepath.Join(o.repo.Dir, "metadata", name) }

func offered(t testing.TB, o *origin) string {
	t.Helper()
	found, err := update.Audit(context.Background(), o.root, o.repo.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var versions []string
	for _, f := range found {
		versions = append(versions, f.Version)
	}
	slices.Sort(versions) // the list has no order
	return strings.Join(versions, " ")
}

// The renewal service has the snapshot and timestamp keys only. It keeps a
// repository alive for as long as the release list is valid, and nothing it
// does makes a package available that the release key did not approve.
func TestRenewalNeverPublishes(t *testing.T) {
	o := newOrigin(t)
	if _, err := o.renew(releasetool.Renewal{}); err == nil {
		t.Fatal("renewed an empty repository")
	}
	o.sign(must(o.repo.NewTargets(releasetool.Change{Add: []releasetool.Package{pack(t, "linux", "1.0.0")}})))
	if _, err := o.renew(releasetool.Renewal{}); err == nil {
		t.Fatal("a signed list was published without being named")
	}
	if done := must(o.renew(releasetool.Renewal{Accept: 1})); len(done.Added) != 1 || offered(t, o) != "1.0.0" {
		t.Fatalf("%+v", done)
	}

	// The next list is prepared, signed and uploaded: renewals ignore it.
	o.sign(must(o.repo.NewTargets(releasetool.Change{Add: []releasetool.Package{pack(t, "linux", "1.1.0")}})))
	for range 3 {
		if done := must(o.renew(releasetool.Renewal{})); done.Targets != 1 || len(done.Added) != 0 {
			t.Fatalf("%+v", done)
		}
	}
	if offered(t, o) != "1.0.0" {
		t.Fatal("a renewal published a release")
	}

	// Lists the release key did not sign, and packages that are not there.
	list := must(os.ReadFile(o.file("2.targets.json")))
	refuse := func(what string, change func()) {
		t.Helper()
		before := must(os.ReadFile(o.file("timestamp.json")))
		change()
		if _, err := o.renew(releasetool.Renewal{Accept: 2}); err == nil {
			t.Error("accepted: " + what)
		}
		if string(before) != string(must(os.ReadFile(o.file("timestamp.json")))) {
			t.Error("published something: " + what)
		}
		write(t, o.file("2.targets.json"), list)
	}
	refuse("a changed list", func() {
		write(t, o.file("2.targets.json"), []byte(strings.Replace(string(list), "Synthetic release 1.1.0", "Something else", 1)))
	})
	refuse("a list signed by the service's own key", func() {
		m := must(metadata.Targets().FromBytes(list))
		m.ClearSignatures()
		write(t, o.file("2.targets.json"), must(m.ToBytes(true)))
		o.check(o.repo.Sign("2.targets.json", o.keys["snapshot"]))
	})
	packages := must(filepath.Glob(filepath.Join(o.repo.Dir, "targets/releases/1.1.0/*")))
	data := must(os.ReadFile(packages[0]))
	refuse("a list whose package was changed", func() { write(t, packages[0], append(data[:len(data)-1:len(data)-1], data[len(data)-1]^1)) })
	refuse("a list whose package is missing", func() { o.check(os.Remove(packages[0])) })
	write(t, packages[0], data)
	if done := must(o.renew(releasetool.Renewal{Accept: 2})); len(done.Added) != 1 || offered(t, o) != "1.0.0 1.1.0" {
		t.Fatalf("%+v %s", done, offered(t, o))
	}
	if _, err := o.renew(releasetool.Renewal{Accept: 1}); err == nil {
		t.Fatal("went back to an older list")
	}
	// Other keys, also a valid one of another role.
	for _, k := range []string{"targets", "timestamp"} {
		if _, err := o.repo.Renew(o.root, o.keys[k], o.keys["timestamp"], releasetool.Renewal{}); err == nil {
			t.Error("the " + k + " key signed a snapshot")
		}
	}
}

// Dates: renewed after both short roles have expired, refused once the
// release list has, and reported in time.
func TestRenewalDates(t *testing.T) {
	o := newOrigin(t)
	now := time.Now()
	o.repo.Now = func() time.Time { return now }
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, "linux", "1.0.0")}})
	near := func() (out []string) {
		for _, e := range must(o.repo.Status(o.root)) {
			if e.Left(now) < releasetool.Warnings[e.Role] {
				out = append(out, e.Role)
			}
		}
		return out
	}
	if got := near(); len(got) != 0 {
		t.Fatal("a fresh repository warns", got)
	}
	start := now
	if now = start.Add(8 * 24 * time.Hour); strings.Join(near(), " ") != "timestamp" {
		t.Fatal(near())
	}
	now = start.Add(60 * 24 * time.Hour)
	if got := strings.Join(near(), " "); got != "snapshot timestamp" {
		t.Fatal(got)
	}
	must(o.renew(releasetool.Renewal{}))
	if got := near(); len(got) != 0 {
		t.Fatal("after the renewal", got)
	}
	now = start.Add(181 * 24 * time.Hour)
	if _, err := o.renew(releasetool.Renewal{}); err == nil || !strings.Contains(err.Error(), "release key") {
		t.Fatal("an expired list was renewed", err)
	}
	now = start.Add(400 * 24 * time.Hour)
	if _, err := o.renew(releasetool.Renewal{}); err == nil || !strings.Contains(err.Error(), "root") {
		t.Fatal("an expired root was used", err)
	}
}

// After an older copy was restored, installations refuse its versions until
// the numbers are above those they have seen.
func TestRenewalAfterRestoringACopy(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, "linux", "1.0.0")}})
	backup := t.TempDir()
	o.check(os.CopyFS(backup, os.DirFS(o.repo.Dir)))
	for range 5 {
		must(o.renew(releasetool.Renewal{}))
	}
	seen := t.TempDir()
	if err := o.source(seen).Check(); err != nil {
		t.Fatal(err)
	}
	o.check(os.RemoveAll(filepath.Join(o.repo.Dir, "metadata")))
	o.check(os.CopyFS(filepath.Join(o.repo.Dir, "metadata"), os.DirFS(filepath.Join(backup, "metadata"))))
	must(o.renew(releasetool.Renewal{}))
	if err := o.source(seen).Check(); err == nil {
		t.Fatal("an installation went back")
	}
	must(o.renew(releasetool.Renewal{Beyond: 100}))
	if err := o.source(seen).Check(); err != nil {
		t.Fatal(err)
	}
}

// After a change of keys the service follows the new root: the old release
// key's list is not renewed, a newly signed one is accepted.
func TestRenewalAfterKeyChange(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, "linux", "1.0.0")}})
	old := map[string]*releasetool.Key{}
	roles := map[string]releasetool.Role{}
	for _, name := range metadata.TOP_LEVEL_ROLE_NAMES {
		old[name] = o.keys[name]
		if name != metadata.ROOT {
			o.keys[name] = newKey(t)
		}
		roles[name] = releasetool.Role{Keys: []ed25519.PublicKey{o.keys[name].Public()}, Threshold: 1}
	}
	o.sign(must(o.repo.NewRoot(roles)))
	if _, err := o.repo.Renew(o.root, old["snapshot"], old["timestamp"], releasetool.Renewal{}); err == nil {
		t.Fatal("revoked keys renewed the repository")
	}
	if _, err := o.renew(releasetool.Renewal{}); err == nil || !strings.Contains(err.Error(), "earlier release key") {
		t.Fatal(err)
	}
	if _, err := o.repo.Status(o.root); err == nil {
		t.Fatal("the status hides a list that installations refuse")
	}
	o.sign(must(o.repo.NewTargets(releasetool.Change{})))
	if done := must(o.renew(releasetool.Renewal{Accept: 2})); len(done.Added) != 0 {
		t.Fatalf("%+v", done)
	}
	if offered(t, o) != "1.0.0" {
		t.Fatal("not accepted by an installation")
	}
	var v struct{ Signed struct{ Version int64 } }
	o.check(json.Unmarshal(must(os.ReadFile(o.file("timestamp.json"))), &v))
	if v.Signed.Version != 2 {
		t.Fatal(v)
	}
}
