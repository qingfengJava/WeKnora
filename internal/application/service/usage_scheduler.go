package service

import (
	"context"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/robfig/cron/v3"
)

// usageScheduleSpec runs the T+1 aggregation at 02:00 local time daily.
const usageScheduleSpec = "0 0 2 * * *"

// UsageAggregationScheduler owns "when" the daily usage counters run; the
// computation lives in AdminResourceService.AggregateUsage. First start
// backfills the last 30 days so governance pages have history immediately.
// Best-effort: startup errors are logged, never fatal (feishu scheduler
// convention).
type UsageAggregationScheduler struct {
	svc  *AdminResourceService
	cron *cron.Cron
}

// NewUsageAggregationScheduler wires the scheduler into the dig container.
func NewUsageAggregationScheduler(svc *AdminResourceService) *UsageAggregationScheduler {
	return &UsageAggregationScheduler{svc: svc}
}

// Start registers the daily job and bootstraps history when the table is empty.
func (s *UsageAggregationScheduler) Start(ctx context.Context) error {
	parser := cron.NewParser(
		cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor,
	)
	s.cron = cron.New(cron.WithParser(parser), cron.WithChain(cron.Recover(cron.DefaultLogger)))
	chain := cron.NewChain(cron.SkipIfStillRunning(cron.DefaultLogger))
	if _, err := s.cron.AddJob(usageScheduleSpec, chain.Then(cron.FuncJob(func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		yesterday := time.Now().AddDate(0, 0, -1)
		if err := s.svc.AggregateUsage(runCtx, yesterday); err != nil {
			logger.Warnf(runCtx, "[usage] daily aggregation failed: %v", err)
			return
		}
		logger.Infof(runCtx, "[usage] daily aggregation finished for %s", yesterday.Format("2006-01-02"))
	}))); err != nil {
		return err
	}
	s.cron.Start()

	go func() {
	 bootCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		var n int64
		if err := s.svc.db.WithContext(bootCtx).Table("resource_usage_daily").Count(&n).Error; err != nil {
			logger.Warnf(bootCtx, "[usage] bootstrap count failed: %v", err)
			return
		}
		if n > 0 {
			return
		}
		if err := s.svc.BackfillUsage(bootCtx, 30); err != nil {
			logger.Warnf(bootCtx, "[usage] bootstrap backfill failed: %v", err)
		}
	}()

	logger.Infof(ctx, "[usage] aggregation scheduler started at %q", usageScheduleSpec)
	return nil
}

// Stop halts the cron and waits for in-flight ticks.
func (s *UsageAggregationScheduler) Stop() {
	if s.cron != nil {
		<-s.cron.Stop().Done()
	}
}