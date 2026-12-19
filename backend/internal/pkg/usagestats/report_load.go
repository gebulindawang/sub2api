package usagestats

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/Wei-Shaw/sub2api/internal/util/logredact"
)

func RecoverReportLoad(err *error) {
	if recovered := recover(); recovered != nil {
		slog.Error("report load panicked", "panic_type", fmt.Sprintf("%T", recovered), "stack", logredact.RedactText(string(debug.Stack())))
		*err = errors.New("admin report load failed")
	}
}
