package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"golang.org/x/sync/errgroup"
)

func startReportTask(group *errgroup.Group, load func() error) {
	group.Go(func() (err error) {
		defer usagestats.RecoverReportLoad(&err)
		return load()
	})
}
