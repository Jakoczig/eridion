package desktop

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Shell is what the native window needs from the program that starts it.
type Shell struct {
	// WebData is the folder for the web view's own data (WebView2 on
	// Windows). Empty leaves the platform's default.
	WebData string
	// Failed is told why the window system stopped the program. It runs
	// before the process ends and must not start anything new.
	Failed func(error)
}

type shellKey struct{}

func WithShell(ctx context.Context, s Shell) context.Context {
	return context.WithValue(ctx, shellKey{}, s)
}

func shellOf(ctx context.Context) Shell {
	s, _ := ctx.Value(shellKey{}).(Shell)
	return s
}

// nativeError records what Wails reports. Without a console its own output
// would be lost.
func (s Shell) nativeError(err error) {
	var fatal *application.FatalError
	if !errors.As(err, &fatal) {
		diaglog.Error("desktop.error", err.Error())
		return
	}
	cause := fatal.Unwrap() // without Wails' banner
	if cause == nil {
		cause = errors.New("the native window failed")
	}
	diaglog.Error("desktop.fatal", cause.Error())
	if s.Failed != nil {
		s.Failed(cause)
	}
}

// nativeLog sends Wails' own warnings and errors to the diagnostic log, and
// its details while verbose logging is on.
type nativeLog struct{ attrs []any }

func (nativeLog) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn || diaglog.Enabled(slog.LevelDebug)
}

func (l nativeLog) Handle(_ context.Context, r slog.Record) error {
	attrs := append([]any{}, l.attrs...)
	r.Attrs(func(a slog.Attr) bool { attrs = append(attrs, a.Key, a.Value.Resolve().Any()); return true })
	switch {
	case r.Level >= slog.LevelError:
		diaglog.Error("desktop.native", r.Message, attrs...)
	case r.Level >= slog.LevelWarn:
		diaglog.Warn("desktop.native", r.Message, attrs...)
	default:
		diaglog.Debug("desktop.native", r.Message, attrs...)
	}
	return nil
}

func (l nativeLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := nativeLog{append([]any{}, l.attrs...)}
	for _, a := range attrs {
		out.attrs = append(out.attrs, a.Key, a.Value.Resolve().Any())
	}
	return out
}

func (l nativeLog) WithGroup(string) slog.Handler { return l }
