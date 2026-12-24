package update

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"debug/elf"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A release package is a ZIP file with exactly the files of the application
// folder and, first, a manifest that names each of them. The package as a
// whole is authenticated by TUF; the manifest makes sure that what is
// unpacked is complete, nothing else, and of the release it claims to be.
const (
	manifestName   = "MANIFEST.json"
	manifestSchema = "eridion-package/1"
	identityName   = "BUILD-IDENTITY.json"
	launcherFolder = "launcher"
)

type Manifest struct {
	Schema     string         `json:"schema"`
	Version    string         `json:"version"`
	Revision   string         `json:"revision"`
	OS         string         `json:"os"`
	Arch       string         `json:"arch"`
	DataFormat int            `json:"dataFormat"`
	Files      []ManifestFile `json:"files"`
}

type ManifestFile struct {
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	Executable bool   `json:"executable,omitempty"`
}

// AppName and LauncherName are the programs of an installation. Their places
// never change: firewall rules, shortcuts and pinned icons refer to them.
func AppName(os string) string {
	if os == "windows" {
		return "eridion.exe"
	}
	return "eridion"
}

func LauncherName(os string) string {
	if os == "windows" {
		return "ERIDION.exe"
	}
	return "eridion-launcher"
}

// PackageFiles names everything an application folder consists of; true
// marks a program. A package with any other file is refused.
func PackageFiles(os string) map[string]bool {
	files := map[string]bool{
		AppName(os):                             true,
		launcherFolder + "/" + LauncherName(os): true,
		identityName:                            false,
		"LICENSE.txt":                           false,
		"THIRD-PARTY-NOTICES.txt":               false,
		"README.txt":                            false,
	}
	if os == "linux" {
		files["eridion.png"] = false
	}
	return files
}

// checkFiles compares the listed files with the platform's fixed set.
func (m Manifest) checkFiles() error {
	want := PackageFiles(m.OS)
	if len(m.Files) != len(want) {
		return errors.New("unexpected number of files")
	}
	seen := map[string]bool{}
	var total int64
	for _, f := range m.Files {
		program, known := want[f.Path]
		if !known || seen[f.Path] || program != f.Executable || f.Size <= 0 || f.Size > maxContent || len(f.SHA256) != 64 {
			return fmt.Errorf("unexpected file %q", f.Path)
		}
		seen[f.Path] = true
		if total += f.Size; total > maxContent {
			return errors.New("too large")
		}
	}
	return nil
}

// Size is the unpacked size of the application folder.
func (m Manifest) Size() (n int64) {
	for _, f := range m.Files {
		n += f.Size
	}
	return n
}

// Pack writes the application folder dir as a package. The same folder
// always gives the same bytes.
func Pack(dir string, m Manifest, out io.Writer) (Manifest, error) {
	m.Schema, m.Files = manifestSchema, nil
	content := map[string][]byte{}
	want := PackageFiles(m.OS)
	names := make([]string, 0, len(want))
	for name := range want {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		full := filepath.Join(dir, filepath.FromSlash(name))
		info, err := os.Lstat(full)
		if err != nil {
			return m, err
		}
		if !info.Mode().IsRegular() {
			return m, fmt.Errorf("%s is not a regular file", name)
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return m, err
		}
		if err = checkContent(name, data, want[name], m.OS); err != nil {
			return m, err
		}
		sum := sha256.Sum256(data)
		content[name] = data
		m.Files = append(m.Files, ManifestFile{Path: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Executable: want[name]})
	}
	if err := errors.Join(m.checkFiles(), checkIdentity(m, content[identityName])); err != nil {
		return m, err
	}
	raw, _ := json.MarshalIndent(m, "", "  ")
	z := zip.NewWriter(out)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestCompression) })
	add := func(name string, data []byte, mode fs.FileMode) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}
		h.SetMode(mode)
		w, err := z.CreateHeader(h)
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	}
	if err := add(manifestName, append(raw, '\n'), 0o644); err != nil {
		return m, err
	}
	for _, f := range m.Files {
		mode := fs.FileMode(0o644)
		if f.Executable {
			mode = 0o755
		}
		if err := add(f.Path, content[f.Path], mode); err != nil {
			return m, err
		}
	}
	return m, z.Close()
}

// readPackage checks a whole package against its signed description and
// gives each verified file to write (nil to check only).
func readPackage(data []byte, want ReleaseInfo, write func(ManifestFile, []byte) error) (Manifest, error) {
	var m Manifest
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return m, err
	}
	if len(z.File) == 0 || len(z.File) > 64 || z.File[0].Name != manifestName {
		return m, errors.New("no package manifest")
	}
	raw, err := readEntry(z.File[0], 1<<20)
	if err != nil {
		return m, err
	}
	if err = strict(raw, &m); err != nil {
		return m, fmt.Errorf("package manifest: %w", err)
	}
	if m.Schema != manifestSchema || m.Version != want.Version || m.Revision != want.Revision || m.OS != want.OS || m.Arch != want.Arch || m.DataFormat != want.DataFormat {
		return m, errors.New("the package is not the release it was announced as")
	}
	if err = m.checkFiles(); err != nil {
		return m, fmt.Errorf("package manifest: %w", err)
	}
	if m.Size() != want.Unpacked {
		return m, errors.New("the package has another size than announced")
	}
	listed := map[string]ManifestFile{}
	for _, f := range m.Files {
		listed[f.Path] = f
	}
	for _, entry := range z.File[1:] {
		f, ok := listed[entry.Name]
		if !ok || !filepath.IsLocal(entry.Name) || strings.Contains(entry.Name, `\`) || path.Clean(entry.Name) != entry.Name || !entry.Mode().IsRegular() {
			return m, fmt.Errorf("unexpected entry %q", entry.Name)
		}
		delete(listed, entry.Name) // a second entry of this name is unexpected
		content, err := readEntry(entry, f.Size)
		if err != nil {
			return m, err
		}
		sum := sha256.Sum256(content)
		if int64(len(content)) != f.Size || hex.EncodeToString(sum[:]) != f.SHA256 {
			return m, fmt.Errorf("%s differs from the manifest", f.Path)
		}
		if err = checkContent(f.Path, content, f.Executable, m.OS); err != nil {
			return m, err
		}
		if f.Path == identityName {
			if err = checkIdentity(m, content); err != nil {
				return m, err
			}
		}
		if write != nil {
			if err = write(f, content); err != nil {
				return m, err
			}
		}
	}
	if len(listed) != 0 {
		return m, errors.New("the package is incomplete")
	}
	return m, nil
}

func readEntry(entry *zip.File, limit int64) ([]byte, error) {
	if entry.UncompressedSize64 > uint64(limit) || entry.Flags&1 != 0 {
		return nil, fmt.Errorf("%s has an unexpected size", entry.Name)
	}
	r, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = fmt.Errorf("%s has an unexpected size", entry.Name)
	}
	return data, err
}

// checkContent: programs are 64-bit programs of the platform, and nothing
// else is a program or script.
func checkContent(name string, data []byte, program bool, os string) error {
	switch {
	case !program:
		for _, start := range []string{"MZ", "\x7fELF", "#!", "\xcf\xfa\xed\xfe"} {
			if bytes.HasPrefix(data, []byte(start)) {
				return fmt.Errorf("%s is an unexpected program", name)
			}
		}
		return nil
	case os == "windows":
		f, err := pe.NewFile(bytes.NewReader(data))
		if err != nil || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
			return fmt.Errorf("%s is not a 64-bit Windows program", name)
		}
	default:
		f, err := elf.NewFile(bytes.NewReader(data))
		if err != nil || f.Machine != elf.EM_X86_64 || f.Type != elf.ET_EXEC && f.Type != elf.ET_DYN {
			return fmt.Errorf("%s is not a 64-bit Linux program", name)
		}
	}
	return nil
}

// checkIdentity: the build identity beside the program names this release.
func checkIdentity(m Manifest, raw []byte) error {
	var id struct {
		Product, Version, Revision string
		Target                     struct{ OS, Arch string }
	}
	if json.Unmarshal(raw, &id) != nil || id.Product != "ERIDION" || id.Revision != m.Revision || id.Target.OS != m.OS || id.Target.Arch != m.Arch {
		return errors.New("the build identity is of another release")
	}
	if version, _, _ := strings.Cut(id.Version, "+"); version != m.Version {
		return errors.New("the build identity is of another version")
	}
	return nil
}

// strict decodes one JSON document without unknown fields.
func strict(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

// ReadManifest reads the manifest kept in an application folder.
func ReadManifest(dir string) (Manifest, error) {
	var m Manifest
	raw, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return m, err
	}
	if err = strict(raw, &m); err != nil {
		return m, err
	}
	if m.Schema != manifestSchema {
		return m, errors.New("unknown package manifest")
	}
	return m, m.checkFiles()
}

// VerifyFolder compares an application folder with its manifest: every file
// present and unchanged, and nothing beside them.
func VerifyFolder(dir string) (Manifest, error) {
	m, err := ReadManifest(dir)
	if err != nil {
		return m, err
	}
	for _, f := range m.Files {
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		info, err := os.Lstat(full)
		if err != nil {
			return m, err
		}
		if !info.Mode().IsRegular() || info.Size() != f.Size {
			return m, fmt.Errorf("%s was changed", f.Path)
		}
		sum, err := fileSum(full)
		if err != nil {
			return m, err
		}
		if sum != f.SHA256 {
			return m, fmt.Errorf("%s was changed", f.Path)
		}
	}
	count := 0
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			count++
		}
		return err
	})
	if err == nil && count != len(m.Files)+1 {
		err = errors.New("the folder has unexpected files")
	}
	return m, err
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// unpack writes a verified package to dir, which must not exist, and checks
// the result once more from the disk.
func unpack(data []byte, want ReleaseInfo, dir string) (Manifest, error) {
	if err := os.Mkdir(dir, 0o755); err != nil {
		return Manifest{}, err
	}
	m, err := readPackage(data, want, func(f ManifestFile, content []byte) error {
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if f.Executable {
			mode = 0o755
		}
		out, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		_, err = out.Write(content)
		return errors.Join(err, out.Sync(), out.Close())
	})
	if err != nil {
		return m, err
	}
	if err = WriteManifest(dir, m); err != nil {
		return m, err
	}
	return VerifyFolder(dir)
}

// CheckPackage checks a whole package against its description.
func CheckPackage(data []byte, want ReleaseInfo) error {
	_, err := readPackage(data, want, nil)
	return err
}

// Describe gives the description of a package that was just made.
func Describe(m Manifest, released, from string, notes []string) ReleaseInfo {
	return ReleaseInfo{Schema: infoSchema, Version: m.Version, Revision: m.Revision, OS: m.OS, Arch: m.Arch, Released: released, DataFormat: m.DataFormat, From: from, Unpacked: m.Size(), Notes: notes}
}

// PackageManifest reads the manifest of a package file.
func PackageManifest(file string) (Manifest, error) {
	var m Manifest
	z, err := zip.OpenReader(file)
	if err != nil {
		return m, err
	}
	defer z.Close()
	if len(z.File) == 0 || z.File[0].Name != manifestName {
		return m, errors.New("no package manifest")
	}
	raw, err := readEntry(z.File[0], 1<<20)
	if err != nil {
		return m, err
	}
	return m, strict(raw, &m)
}

// WriteManifest puts the manifest beside the files it names.
func WriteManifest(dir string, m Manifest) error {
	raw, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(filepath.Join(dir, manifestName), append(raw, '\n'), 0o644)
}
