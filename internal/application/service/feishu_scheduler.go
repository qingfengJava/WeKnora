package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/robfig/cron/v3"
)

// feishuSyncScheduleParser 与数据源调度器保持一致：6 段表达式（秒在最前）。
var feishuSyncScheduleParser = cron.NewParser(
	cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor,
)

// feishuScheduleReloadInterval 控制配置热更新的检查频率。运营在控制台改完
// cron 表达式后，最迟一分钟内生效，不需要重启进程。
const feishuScheduleReloadInterval = time.Minute

// FeishuSyncScheduler 只负责“什么时候跑一次同步”，真正的执行逻辑在
// FeishuOrgSyncService。调度与执行分离，手动触发与定时触发共用同一条路径，
// 单飞判断因此天然一致。
type FeishuSyncScheduler struct {
	settings interfaces.SystemSettingService
	syncSvc  interfaces.FeishuOrgSyncService

	mu      sync.Mutex
	cron    *cron.Cron
	entryID cron.EntryID
	current string

	stopCh chan struct{}
	doneCh chan struct{}
}

// NewFeishuSyncScheduler wires the scheduler into the dig container.
func NewFeishuSyncScheduler(
	settings interfaces.SystemSettingService,
	syncSvc interfaces.FeishuOrgSyncService,
) *FeishuSyncScheduler {
	return &FeishuSyncScheduler{settings: settings, syncSvc: syncSvc}
}

// Start 装配 cron 并注册每日任务。启动失败不阻断容器（best-effort），
// 与数据源调度器的约定一致。
func (s *FeishuSyncScheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	s.cron = cron.New(
		cron.WithParser(feishuSyncScheduleParser),
		cron.WithChain(cron.Recover(cron.DefaultLogger)),
	)
	s.stopCh = make(chan struct{})
	s.doneCh = make(chan struct{})
	s.mu.Unlock()

	s.reload(ctx)
	s.cron.Start()

	go s.watchSchedule(ctx)
	logger.Infof(ctx, "[feishu] sync scheduler started")
	return nil
}

// Stop 停止 cron 与配置监听，等待仍在执行的 tick 收尾。
func (s *FeishuSyncScheduler) Stop() {
	s.mu.Lock()
	cronInstance := s.cron
	stopCh := s.stopCh
	doneCh := s.doneCh
	s.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if cronInstance != nil {
		<-cronInstance.Stop().Done()
	}
	if doneCh != nil {
		select {
		case <-doneCh:
		case <-time.After(3 * time.Second):
		}
	}
}

// watchSchedule 定期比对配置，实现 cron 表达式与开关的热更新。
func (s *FeishuSyncScheduler) watchSchedule(ctx context.Context) {
	defer close(s.doneCh)

	ticker := time.NewTicker(feishuScheduleReloadInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.reload(ctx)
		}
	}
}

// reload 根据当前配置决定是否注册任务。表达式未变化时直接返回，避免
// 每分钟重建一次 entry 导致计时被重置。
func (s *FeishuSyncScheduler) reload(ctx context.Context) {
	cfg := loadFeishuRuntimeConfig(ctx, s.settings)

	spec := strings.TrimSpace(cfg.SyncSchedule)
	key := ""
	if cfg.SyncEnabled && cfg.configured() && spec != "" {
		key = spec
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if key == s.current {
		return
	}
	if s.entryID != 0 {
		s.cron.Remove(s.entryID)
		s.entryID = 0
	}
	s.current = key

	if key == "" {
		logger.Infof(ctx, "[feishu] sync schedule disabled")
		return
	}

	if _, err := feishuSyncScheduleParser.Parse(key); err != nil {
		logger.Warnf(ctx, "[feishu] invalid sync schedule %q: %v", key, err)
		return
	}

	chain := cron.NewChain(cron.SkipIfStillRunning(cron.DefaultLogger))
	entryID, err := s.cron.AddJob(key, chain.Then(cron.FuncJob(func() {
		// 定时任务使用独立上下文，不受请求生命周期影响。
		runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		run, runErr := s.syncSvc.RunSync(runCtx, types.FeishuSyncTriggerSchedule, "")
		if runErr != nil {
			logger.Warnf(runCtx, "[feishu] scheduled sync skipped: %v", runErr)
			return
		}
		logger.Infof(runCtx, "[feishu] scheduled sync finished status=%s employees=%d disabled=%d",
			run.Status, run.EmployeeCount, run.DisabledCount)
	})))
	if err != nil {
		logger.Warnf(ctx, "[feishu] failed to register sync schedule %q: %v", key, err)
		return
	}
	s.entryID = entryID
	logger.Infof(ctx, "[feishu] sync scheduled at %q", key)
}
