package history

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A later version converts the database; this version cannot use it any more,
// says so without changing it, and continues with the copy made before the
// conversion. The converted database is kept.
func TestEarlierVersionAfterConversion(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	if ok, err := Usable(dir); !ok || err != nil {
		t.Fatal("a profile without a database is not usable", err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.Exec("INSERT INTO commander(fid,latest_name,updated_at) VALUES('SYNTHETIC','Before',?)", utc()); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if ok, err := Usable(dir); !ok || err != nil {
		t.Fatal("this version's own database is not usable", err)
	}
	began := time.Now()
	// "The next version": one more migration, with its own copy before it.
	saved := migrations
	migrations = append(append([]string{}, saved...), "CREATE TABLE of_the_next_version(x TEXT);")
	next, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = next.writer.Exec("UPDATE commander SET latest_name='After'"); err != nil {
		t.Fatal(err)
	}
	next.Close()
	migrations = saved
	if ok, err := Usable(dir); ok || err != nil {
		t.Fatal("a converted database counts as usable", err)
	}
	if err = StageEarlier(context.Background(), dir, time.Now().Add(time.Hour)); !errors.Is(err, ErrNoEarlierCopy) {
		t.Fatal("used a copy from before the update began", err)
	}
	if err = StageEarlier(context.Background(), dir, began); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var name string
	if err = s.reader.QueryRow("SELECT latest_name FROM commander").Scan(&name); err != nil || name != "Before" {
		t.Fatal(name, err)
	}
	kept, _ := filepath.Glob(filepath.Join(dir, "backups", "pre-restore-*.sqlite"))
	if len(kept) != 1 {
		t.Fatal("the converted database was not kept")
	}
	if info, err := os.Stat(kept[0]); err != nil || info.Size() == 0 {
		t.Fatal(err)
	}
}
