package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"golang.org/x/sync/errgroup"
)

type dashboardReportSectionError struct {
	message string
	cause   error
}

func (e *dashboardReportSectionError) Error() string {
	if e == nil {
		return ""
	}
	return e.message
}

func (e *dashboardReportSectionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func wrapDashboardReportSectionError(message string, cause error) error {
	return &dashboardReportSectionError{message: message, cause: cause}
}

func startReportTask(group *errgroup.Group, load func() error) {
	group.Go(func() (err error) {
		defer usagestats.RecoverReportLoad(&err)
		return load()
	})
}
