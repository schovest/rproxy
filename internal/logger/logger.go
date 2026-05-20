package logger

import (
	"fmt"
	"io"
	"os"
	"time"
)

type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

func (l Level) String() string {
	switch l {
	case Debug:
		return "DEBUG"
	case Info:
		return "INFO"
	case Warn:
		return "WARN"
	case Error:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     Level     `json:"level"`
	Rule      string    `json:"rule,omitempty"`
	Message   string    `json:"message"`
}

type Logger struct {
	ring   *RingBuffer
	stdout io.Writer
}

var Default = &Logger{
	ring:   NewRingBuffer(1000),
	stdout: os.Stdout,
}

func (l *Logger) log(level Level, rule, format string, args ...interface{}) {
	entry := LogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Rule:      rule,
		Message:   fmt.Sprintf(format, args...),
	}
	l.ring.Push(entry)
	fmt.Fprintf(l.stdout, "[%s] %s %s: %s\n",
		entry.Timestamp.Format("15:04:05"), level, rule, entry.Message)
}

func Infof(rule, format string, args ...interface{})  { Default.log(Info, rule, format, args...) }
func Warnf(rule, format string, args ...interface{})  { Default.log(Warn, rule, format, args...) }
func Errorf(rule, format string, args ...interface{}) { Default.log(Error, rule, format, args...) }
func Debugf(rule, format string, args ...interface{}) { Default.log(Debug, rule, format, args...) }

func Entries() []LogEntry          { return Default.ring.All() }
func Subscribe() chan LogEntry     { return Default.ring.Subscribe() }
func Unsubscribe(ch chan LogEntry) { Default.ring.Unsubscribe(ch) }
