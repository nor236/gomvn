// Package buildlog writes GoReleaser-style structured build logs with fmt.
package buildlog

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	timestampLayout = "20060102.15:04:05"
	defaultPadding  = 2
)

// Indentation levels. Each level adds two spaces of indentation.
const (
	Root   = 0
	Stage  = 1
	Detail = 2
)

// Field is an ordered key=value pair appended to a log line.
type Field struct {
	Key   string
	Value any
}

// F builds a structured log field.
func F(key string, value any) Field {
	return Field{Key: key, Value: value}
}

// Info writes an info log line:
//
//	<timestamp>   • message key=value key=value
func Info(indent int, msg string, fields ...Field) {
	write(false, indent, msg, fields)
}

// Error writes an error log line using the same layout with an error bullet.
func Error(indent int, msg string, fields ...Field) {
	write(true, indent, msg, fields)
}

func write(isError bool, indent int, msg string, fields []Field) {
	padding := defaultPadding + indent*defaultPadding
	bullet := "•"
	if isError {
		bullet = "⨯"
	}
	var b strings.Builder
	b.WriteString(time.Now().Format(timestampLayout))
	b.WriteByte(' ')
	fmt.Fprintf(&b, "%*s %s", padding+1, bullet, msg)
	for _, field := range fields {
		fmt.Fprintf(&b, " %s=%s", field.Key, formatValue(field.Value))
	}
	b.WriteByte('\n')
	fmt.Fprint(os.Stderr, b.String())
}

func formatValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case error:
		return formatValue(v.Error())
	case string:
		if v == "" || strings.ContainsAny(v, " \t\r\n\"=") {
			return strconv.Quote(v)
		}
		return v
	case time.Duration:
		return v.Round(time.Millisecond).String()
	default:
		return fmt.Sprint(v)
	}
}
