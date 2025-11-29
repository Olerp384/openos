package log

import (
    "fmt"
    stdlog "log"
    "os"
    "strings"
    "sync"
    "time"
)

// Level describes the severity of a log message.
type Level int

const (
    // LevelError logs only errors.
    LevelError Level = iota
    // LevelWarn logs warnings and errors.
    LevelWarn
    // LevelInfo logs informational messages.
    LevelInfo
    // LevelDebug logs everything.
    LevelDebug
)

// ParseLevel converts a string into a Level, defaulting to LevelInfo.
func ParseLevel(s string) Level {
    switch strings.ToLower(s) {
    case "error":
        return LevelError
    case "warn", "warning":
        return LevelWarn
    case "info":
        return LevelInfo
    case "debug":
        return LevelDebug
    default:
        return LevelInfo
    }
}

// Logger is a very small structured logger used throughout the runtime.
type Logger struct {
    mu    sync.Mutex
    level Level
    std   *stdlog.Logger
}

// New creates a Logger that writes to stderr.
func New(level Level) *Logger {
    return &Logger{
        level: level,
        std:   stdlog.New(os.Stderr, "", 0),
    }
}

// WithLevel returns a copy of the logger with a new level.
func (l *Logger) WithLevel(level Level) *Logger {
    c := *l
    c.level = level
    return &c
}

func (l *Logger) logf(level Level, prefix, format string, args ...interface{}) {
    if l == nil || level > l.level {
        return
    }
    l.mu.Lock()
    defer l.mu.Unlock()
    ts := time.Now().UTC().Format(time.RFC3339Nano)
    l.std.Printf("%s [%s] %s", ts, prefix, fmt.Sprintf(format, args...))
}

// Errorf logs an error.
func (l *Logger) Errorf(format string, args ...interface{}) {
    l.logf(LevelError, "ERROR", format, args...)
}

// Warnf logs a warning.
func (l *Logger) Warnf(format string, args ...interface{}) {
    l.logf(LevelWarn, "WARN", format, args...)
}

// Infof logs an informational message.
func (l *Logger) Infof(format string, args ...interface{}) {
    l.logf(LevelInfo, "INFO", format, args...)
}

// Debugf logs debugging information.
func (l *Logger) Debugf(format string, args ...interface{}) {
    l.logf(LevelDebug, "DEBUG", format, args...)
}

// Level returns the current logging level.
func (l *Logger) Level() Level {
    if l == nil {
        return LevelInfo
    }
    return l.level
}

// DebugEnabled indicates whether debugging logs are enabled.
func (l *Logger) DebugEnabled() bool {
    return l.Level() >= LevelDebug
}
