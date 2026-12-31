// Package diaglog is ERIDION's local diagnostic log (G4H).
//
// Records are structured JSON lines written to <profile>/logs/eridion.log
// with bounded rotation, and the most recent ones are kept in memory for the
// launcher's diagnostic view. Warnings and errors are always recorded;
// informational records too; debug records only while verbose logging is on.
//
// Every record is redacted before it is stored: attributes whose names
// suggest secrets, bearer or basic credentials inside strings, and sensitive
// URL query values. Callers log identifiers through Commander (a short hash,
// never the Frontier ID) and URLs through Endpoint (scheme, host and path).
// The log never leaves the host unless the owner exports it.
package diaglog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// FileName is the active log file inside the log directory.
	FileName = "eridion.log"
	// MaxFileBytes rotates the active file; Keep older files are retained.
	MaxFileBytes = 4 << 20
	Keep         = 3
	ringSize     = 600
	maxValue     = 512
)

// Record is one stored entry, already redacted.
type Record struct {
	Time    string         `json:"time"`
	Level   string         `json:"level"`
	Event   string         `json:"event"`
	Message string         `json:"msg,omitempty"`
	Attrs   map[string]any `json:"attrs,omitempty"`
}

type sink struct {
	mu      sync.Mutex
	dir     string
	file    *os.File
	size    int64
	ring    []Record
	next    int
	full    bool
	verbose atomic.Bool
	failed  atomic.Bool
	written atomic.Int64
	now     func() time.Time
}

var current atomic.Pointer[sink]

// Init opens the log in dir/logs. It is safe to call once at startup; later
// calls replace the active sink. Without Init every call is a no-op.
func Init(profile string, verbose bool) error {
	s := &sink{now: time.Now}
	s.verbose.Store(verbose)
	if profile != "" {
		s.dir = filepath.Join(profile, "logs")
		if err := os.MkdirAll(s.dir, 0o700); err != nil {
			s.failed.Store(true) // the launcher says so
			current.Store(s)
			return err
		}
		if err := s.openLocked(); err != nil {
			s.failed.Store(true)
			current.Store(s)
			return err
		}
	}
	if old := current.Swap(s); old != nil {
		old.close()
	}
	return nil
}

// Close flushes and closes the active log file.
func Close() {
	if s := current.Load(); s != nil {
		s.close()
	}
}

func (s *sink) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}
}

func (s *sink) openLocked() error {
	f, err := os.OpenFile(filepath.Join(s.dir, FileName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	s.file, s.size = f, info.Size()
	return nil
}

// rotateLocked shifts eridion.log -> .1 -> .2 -> .3 and drops the oldest.
func (s *sink) rotateLocked() {
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}
	base := filepath.Join(s.dir, FileName)
	_ = os.Remove(base + "." + itoa(Keep))
	for i := Keep - 1; i >= 1; i-- {
		_ = os.Rename(base+"."+itoa(i), base+"."+itoa(i+1))
	}
	_ = os.Rename(base, base+".1")
	if s.openLocked() != nil {
		s.failed.Store(true)
	}
}

func itoa(i int) string { return string(rune('0' + i)) }

// SetVerbose switches debug records on or off.
func SetVerbose(on bool) {
	if s := current.Load(); s != nil {
		if s.verbose.Swap(on) != on {
			s.store(slog.LevelInfo, "diagnostics.verbose", "Verbose logging changed", []any{"enabled", on})
		}
	}
}

// Verbose reports whether debug records are kept.
func Verbose() bool {
	s := current.Load()
	return s != nil && s.verbose.Load()
}

// Dir is the log directory, empty when logging is not initialised.
func Dir() string {
	if s := current.Load(); s != nil {
		return s.dir
	}
	return ""
}

// Stats describes the log for the diagnostic view.
type Stats struct {
	Directory    string `json:"directory"`
	Verbose      bool   `json:"verbose"`
	WriteFailing bool   `json:"writeFailing"`
	BytesWritten int64  `json:"bytesWritten"`
	MaxBytes     int64  `json:"maxBytes"`
}

func CurrentStats() Stats {
	s := current.Load()
	if s == nil {
		return Stats{}
	}
	return Stats{Directory: s.dir, Verbose: s.verbose.Load(), WriteFailing: s.failed.Load(), BytesWritten: s.written.Load(), MaxBytes: MaxFileBytes * (Keep + 1)}
}

// Recent returns up to n of the newest in-memory records, oldest first.
func Recent(n int) []Record {
	s := current.Load()
	if s == nil {
		return []Record{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []Record
	if s.full {
		all = append(append(all, s.ring[s.next:]...), s.ring[:s.next]...)
	} else {
		all = append(all, s.ring[:s.next]...)
	}
	if n > 0 && len(all) > n {
		all = all[len(all)-n:]
	}
	out := make([]Record, len(all))
	copy(out, all)
	return out
}

func Debug(event, msg string, attrs ...any) { log(slog.LevelDebug, event, msg, attrs) }
func Info(event, msg string, attrs ...any)  { log(slog.LevelInfo, event, msg, attrs) }
func Warn(event, msg string, attrs ...any)  { log(slog.LevelWarn, event, msg, attrs) }
func Error(event, msg string, attrs ...any) { log(slog.LevelError, event, msg, attrs) }

// Enabled reports whether a record at level would be kept; callers use it to
// skip building expensive attributes.
func Enabled(level slog.Level) bool {
	s := current.Load()
	return s != nil && (level > slog.LevelDebug || s.verbose.Load())
}

func log(level slog.Level, event, msg string, attrs []any) {
	s := current.Load()
	if s == nil || (level <= slog.LevelDebug && !s.verbose.Load()) {
		return
	}
	s.store(level, event, msg, attrs)
}

func (s *sink) store(level slog.Level, event, msg string, attrs []any) {
	r := Record{Time: s.now().UTC().Format(time.RFC3339Nano), Level: strings.ToLower(level.String()), Event: event, Message: RedactText(msg)}
	if len(attrs) > 0 {
		r.Attrs = make(map[string]any, len(attrs)/2)
		for i := 0; i+1 < len(attrs); i += 2 {
			k, _ := attrs[i].(string)
			if k == "" {
				continue
			}
			r.Attrs[k] = redactValue(k, attrs[i+1])
		}
	}
	line, err := json.Marshal(r)
	if err != nil {
		return
	}
	line = append(line, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ring == nil {
		s.ring = make([]Record, ringSize)
	}
	s.ring[s.next] = r
	s.next = (s.next + 1) % ringSize
	if s.next == 0 {
		s.full = true
	}
	if s.file == nil {
		return
	}
	if s.size+int64(len(line)) > MaxFileBytes {
		s.rotateLocked()
		if s.file == nil {
			return
		}
	}
	n, err := s.file.Write(line)
	s.size += int64(n)
	s.written.Add(int64(n))
	s.failed.Store(err != nil)
}

var sensitiveKey = regexp.MustCompile(`(?i)(api[-_]?key|apikey|token|secret|password|passwd|authori[sz]ation|cookie|credential|session[-_]?id|verifier|refresh|bearer|private[-_]?key|^code$|^state$)`)
var bearer = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`)
var queryParam = regexp.MustCompile(`(?i)([?&](?:api[-_]?key|apikey|key|token|access_token|refresh_token|code|code_verifier|state|secret|password)=)[^&\s"']+`)
var longHex = regexp.MustCompile(`\b[A-Fa-f0-9]{32,}\b`)

// keyValue: a credential written as key=value or key: value in free text
// (19 December: found by the prerelease export's regression test).
var keyValue = regexp.MustCompile(`(?i)\b(api[-_]?key|apikey|access[-_]?token|refresh[-_]?token|id[-_]?token|token|secret|password|passwd|authorization|session[-_]?id|client[-_]?secret)(\s*[=:]\s*)["']?[^\s"'&;,]+`)

// homeUser matches the account name in home-directory paths (19 December,
// prerelease diagnostics): C:\Users\<name>, /home/<name>, /Users/<name>.
var homeUser = regexp.MustCompile(`(?i)(\b[A-Z]:[\\/]+Users[\\/]+)[^\\/"'\n]+|((?:^|[\s"'=(])/(?:home|Users)/)[^/\s"']+`)

// RedactText removes credentials embedded in free text and URLs.
func RedactText(v string) string {
	if v == "" {
		return v
	}
	v = bearer.ReplaceAllString(v, "$1 [REDACTED]")
	v = queryParam.ReplaceAllString(v, "${1}[REDACTED]")
	v = longHex.ReplaceAllString(v, "[REDACTED]")
	v = homeUser.ReplaceAllString(v, "${1}${2}[USER]")
	v = keyValue.ReplaceAllString(v, "${1}${2}[REDACTED]")
	if len(v) > maxValue {
		v = v[:maxValue] + "…"
	}
	return v
}

// operationStates are the fixed lifecycle names ERIDION logs under the key
// "state" (game actions, Spansh calculations). Any other value under that
// key, such as an OAuth state parameter, stays redacted.
var operationStates = map[string]bool{
	"waiting_focus": true, "checking": true, "confirmed": true, "unconfirmed": true, "manual": true,
	"failed": true, "cancelled": true, "submitting": true, "queued": true, "running": true,
	"completed": true, "rejected": true, "expired": true, "rate_limited": true,
}

func redactValue(k string, v any) any {
	if text, ok := v.(string); ok && strings.EqualFold(k, "state") && operationStates[text] {
		return text
	}
	if sensitiveKey.MatchString(k) {
		return "[REDACTED]"
	}
	switch x := v.(type) {
	case nil, bool, int, int32, int64, uint, uint32, uint64, float32, float64:
		return x
	case time.Duration:
		return x.Milliseconds()
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	case error:
		return RedactText(x.Error())
	case string:
		return RedactText(x)
	case []string:
		out := make([]string, len(x))
		for i, s := range x {
			out[i] = RedactText(s)
		}
		return out
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return "[unloggable]"
		}
		return RedactText(string(b))
	}
}

// Commander returns a short stable hash for a Frontier ID; the ID itself is
// never logged.
func Commander(fid string) string {
	if fid == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("eridion-log/" + fid))
	return hex.EncodeToString(sum[:4])
}

// Endpoint returns scheme://host/path without query or fragment.
func Endpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return RedactText(raw)
	}
	return u.Scheme + "://" + u.Host + u.EscapedPath()
}

// Export returns the sanitized log: the in-memory records followed by the
// rotated files' contents, newest last, each line re-redacted. maxBytes
// bounds the result.
func Export(ctx context.Context, maxBytes int) []byte {
	s := current.Load()
	var b bytes.Buffer
	if s == nil {
		return b.Bytes()
	}
	if s.dir != "" {
		base := filepath.Join(s.dir, FileName)
		files := []string{}
		for i := Keep; i >= 1; i-- {
			files = append(files, base+"."+itoa(i))
		}
		files = append(files, base)
		s.mu.Lock()
		if s.file != nil {
			_ = s.file.Sync()
		}
		s.mu.Unlock()
		for _, f := range files {
			if ctx.Err() != nil {
				break
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			for _, line := range bytes.Split(raw, []byte{'\n'}) {
				if len(line) == 0 {
					continue
				}
				b.WriteString(RedactText(string(line)))
				b.WriteByte('\n')
			}
		}
	} else {
		for _, r := range Recent(0) {
			line, _ := json.Marshal(r)
			b.Write(line)
			b.WriteByte('\n')
		}
	}
	out := b.Bytes()
	if maxBytes > 0 && len(out) > maxBytes {
		out = out[len(out)-maxBytes:]
		if i := bytes.IndexByte(out, '\n'); i >= 0 {
			out = out[i+1:]
		}
	}
	return out
}

// Changes logs a value only when it differs from the previous value for the
// same key, so steady state is not repeated.
type Changes struct {
	mu   sync.Mutex
	last map[string]string
}

func (c *Changes) Changed(key, value string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[string]string{}
	}
	if c.last[key] == value {
		return false
	}
	if len(c.last) > 1024 {
		c.last = map[string]string{}
	}
	c.last[key] = value
	return true
}

// Path shortens the user's home directory to "~" so logs and exports do not
// carry the account name in every path.
func Path(p string) string {
	if p == "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
