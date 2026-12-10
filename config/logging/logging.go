package logging

import (
	"fmt"
	"os"
	"strings"
)

type LogLevel string

const (
	Debug LogLevel = "debug"
	Info  LogLevel = "info"
	Warn  LogLevel = "warn"
	Error LogLevel = "error"
)

func GetLogLevel() LogLevel {
	if IsDebug() {
		return Debug
	}
	logLevel := strings.ToLower(strings.TrimSpace(os.Getenv("SUI_LOG_LEVEL")))
	if logLevel == "" {
		return Info
	}
	level := LogLevel(logLevel)
	if isValidLogLevel(level) {
		return level
	}
	fmt.Fprintf(os.Stderr, "WARNING - invalid SUI_LOG_LEVEL %q; falling back to %q\n", logLevel, Info)
	return Info
}

func isValidLogLevel(level LogLevel) bool {
	switch level {
	case Debug, Info, Warn, Error:
		return true
	default:
		return false
	}
}

func IsDebug() bool {
	return os.Getenv("SUI_DEBUG") == "true"
}
