package update_test

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/theupdateframework/go-tuf/v2/metadata"

	"github.com/Jakoczig/eridion/go/internal/releasetool"
	"github.com/Jakoczig/eridion/go/internal/update"
)

// The root that production builds embed, once there is one.
func TestProductionRoot(t *testing.T) {
	raw, err := os.ReadFile("trust/root.json")
	if os.IsNotExist(err) {
		t.Log("no production trust root yet: production builds have no update source")
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = update.CheckProductionRoot(raw); err != nil {
		t.Fatal(err)
	}
	// Signatures survive other line ends, but not the fingerprint that the
	// maintainer compares: .gitattributes keeps the file as it was signed.
	if bytes.ContainsRune(raw, '\r') {
		t.Fatal("the checkout changed the line ends of the trust root")
	}
}

func TestProductionRules(t *testing.T) {
	make := func(change func(map[string]releasetool.Role, map[string][]*releasetool.Key), signatures int) error {
		keys := map[string][]*releasetool.Key{}
		roles := map[string]releasetool.Role{}
		for _, name := range metadata.TOP_LEVEL_ROLE_NAMES {
			count, threshold := 1, 1
			if name == "root" {
				count, threshold = 3, 2
			}
			role := releasetool.Role{Threshold: threshold}
			for range count {
				k := newKey(t)
				keys[name] = append(keys[name], k)
				role.Keys = append(role.Keys, k.Public())
			}
			roles[name] = role
		}
		change(roles, keys)
		r := releasetool.Repository{Dir: t.TempDir()}
		name := must(r.NewRoot(roles))
		for _, k := range keys["root"][:signatures] {
			if err := r.Sign(name, k); err != nil {
				t.Fatal(err)
			}
		}
		return update.CheckProductionRoot(must(os.ReadFile(filepath.Join(r.Dir, "metadata", name))))
	}
	none := func(map[string]releasetool.Role, map[string][]*releasetool.Key) {}
	if err := make(none, 2); err != nil {
		t.Fatal(err)
	}
	if make(none, 1) == nil {
		t.Error("accepted a root below its threshold")
	}
	if make(func(r map[string]releasetool.Role, k map[string][]*releasetool.Key) {
		r["root"] = releasetool.Role{Keys: r["root"].Keys[:1], Threshold: 1}
	}, 1) == nil {
		t.Error("accepted a single root key")
	}
	if make(func(r map[string]releasetool.Role, k map[string][]*releasetool.Key) {
		r["timestamp"] = releasetool.Role{Keys: []ed25519.PublicKey{k["targets"][0].Public()}, Threshold: 1}
	}, 2) == nil {
		t.Error("accepted one key for two roles")
	}
}

// Nothing in the application or its launcher program can sign, and ordinary
// builds know neither a test root nor how to be given one.
func TestApplicationCannotSign(t *testing.T) {
	if testing.Short() {
		t.Skip("lists packages")
	}
	for _, program := range []string{"daedalus", "eridion-launcher"} {
		out, err := exec.Command("go", "list", "-deps", "../../cmd/"+program).CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		if strings.Contains(string(out), "internal/releasetool") {
			t.Errorf("%s contains the signing library", program)
		}
	}
	if state := update.TrustState(); !strings.Contains(state, `"test":false`) {
		t.Fatal(state)
	}
}

// The files a maintainer works with: an encrypted key and the whole path
// from a key to a repository that an installation accepts.
func TestKeyFiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "targets.key")
	k := newKey(t)
	if k.Save(file, "targets", []byte("short")) == nil {
		t.Fatal("a short passphrase was accepted")
	}
	if err := k.Save(file, "targets", []byte("synthetic passphrase")); err != nil {
		t.Fatal(err)
	}
	if k.Save(file, "targets", []byte("synthetic passphrase")) == nil {
		t.Fatal("a key file was overwritten")
	}
	if _, err := releasetool.LoadKey(file, []byte("another passphrase")); err == nil {
		t.Fatal("opened with a wrong passphrase")
	}
	again, err := releasetool.LoadKey(file, []byte("synthetic passphrase"))
	if err != nil || !again.Public().Equal(k.Public()) {
		t.Fatal(err)
	}
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, "linux", "2.0.0"), pack(t, "windows", "2.0.0")}})
	found, err := update.Audit(t.Context(), o.root, o.repo.Dir)
	if err != nil || len(found) != 2 {
		t.Fatal(found, err)
	}
	stored := must(filepath.Glob(filepath.Join(o.repo.Dir, "targets/releases/2.0.0/*")))
	write(t, stored[0], []byte("tampered"))
	if _, err = update.Audit(t.Context(), o.root, o.repo.Dir); err == nil {
		t.Fatal("the audit missed a changed package")
	}
}
