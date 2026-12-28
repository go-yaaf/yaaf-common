// Package logger Logger implementation based on slog
package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	loggerMu        sync.Mutex
	loggerSingleton atomic.Pointer[slog.Logger]

	logLevel             = slog.LevelInfo
	addSource            = false // Disabled by default to match original zap config
	output     io.Writer = os.Stderr
	isJson               = true
	timeLayout           = "2006-01-02 15:04:05" // Default time layout from original
)

func getLogger() *slog.Logger {
	if l := loggerSingleton.Load(); l != nil {
		return l
	}
	Init()
	return loggerSingleton.Load()
}

// init set default logging configuration
func init() {
	Init()
}

// region Logger configuration -----------------------------------------------------------------------------------------

// SetLevel log level DEBUG | INFO | WARN | ERROR
func SetLevel(level string) {
	level = strings.ToLower(level)
	lvl := slog.LevelInfo
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "info":
		lvl = slog.LevelInfo
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	}
	loggerMu.Lock()
	logLevel = lvl
	initLocked()
	loggerMu.Unlock()
}

// EnableJsonFormat configure log output as json (true) or text line (false)
func EnableJsonFormat(value bool) {
	loggerMu.Lock()
	isJson = value
	initLocked()
	loggerMu.Unlock()
}

// EnableStacktrace is not supported by slog and is a no-op.
func EnableStacktrace(value bool) {
	// slog does not have built-in stacktrace support like zap.
	// For error stack traces, consider wrapping errors and logging them.
}

// EnableCaller enables/disables logging the caller source file and line number.
func EnableCaller(value bool) {
	loggerMu.Lock()
	addSource = value
	initLocked()
	loggerMu.Unlock()
}

// SetTimeLayout define the log entry time layout.
func SetTimeLayout(layout string) {
	if len(layout) == 0 {
		layout = "2006-01-02 15:04:05"
	}
	loggerMu.Lock()
	timeLayout = layout
	initLocked()
	loggerMu.Unlock()
}

// Init initialize logger
func Init() {
	loggerMu.Lock()
	initLocked()
	loggerMu.Unlock()
}

func initLocked() {
	layout := timeLayout
	replaceAttr := func(groups []string, a slog.Attr) slog.Attr {
		// Customize time format
		if a.Key == slog.TimeKey && layout != "" {
			if t, ok := a.Value.Any().(time.Time); ok {
				a.Value = slog.StringValue(t.Format(layout))
			}
		}

		// Rename level to severity for GCP compatibility
		if a.Key == slog.LevelKey {
			a.Key = "severity"
			if level, ok := a.Value.Any().(slog.Level); ok {
				switch level {
				case slog.LevelDebug:
					a.Value = slog.StringValue("DEBUG")
				case slog.LevelInfo:
					a.Value = slog.StringValue("INFO")
				case slog.LevelWarn:
					a.Value = slog.StringValue("WARNING")
				case slog.LevelError:
					a.Value = slog.StringValue("ERROR")
				default:
					a.Value = slog.StringValue(level.String())
				}
			}
		}

		// Rename msg to message for GCP compatibility
		if a.Key == slog.MessageKey {
			a.Key = "message"
		}
		return a
	}

	opts := &slog.HandlerOptions{
		AddSource:   addSource,
		Level:       logLevel,
		ReplaceAttr: replaceAttr,
	}

	var handler slog.Handler
	if isJson {
		handler = slog.NewJSONHandler(output, opts)
	} else {
		handler = slog.NewTextHandler(output, opts)
	}
	l := slog.New(handler)
	loggerSingleton.Store(l)
	slog.SetDefault(l)
}

// endregion

// region Write to log -------------------------------------------------------------------------------------------------

// Debug log level
func Debug(format string, params ...any) {
	l := getLogger()
	if l.Enabled(context.Background(), slog.LevelDebug) {
		l.Debug(fmt.Sprintf(format, params...))
	}
}

// Info log level
func Info(format string, params ...any) {
	l := getLogger()
	if l.Enabled(context.Background(), slog.LevelInfo) {
		l.Info(fmt.Sprintf(format, params...))
	}
}

// Warn log level
func Warn(format string, params ...any) {
	l := getLogger()
	if l.Enabled(context.Background(), slog.LevelWarn) {
		l.Warn(fmt.Sprintf(format, params...))
	}
}

// Error log level
func Error(format string, params ...any) {
	l := getLogger()
	if l.Enabled(context.Background(), slog.LevelError) {
		l.Error(fmt.Sprintf(format, params...))
	}
}

// Fatal log level, followed by os.Exit(1)
func Fatal(format string, params ...any) {
	getLogger().Error(fmt.Sprintf(format, params...))
	os.Exit(1)
}

// endregion
