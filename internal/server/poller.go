package server

import (
	"context"
	"sync"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"

	"github.com/go-kratos/kratos/v3/log"
)

// Poller 实现 kratos transport.Server, 随应用生命周期启停后台周期轮询、受控配置定时备份与历史数据 TTL 清理。
type Poller struct {
	poll           *biz.PollUsecase
	jobs           biz.JobRepo
	devices        biz.DeviceRepo
	backups        *biz.BackupUsecase
	sys            biz.SystemRepo
	tel            *biz.Telemetry
	backupInterval time.Duration
	pruneOpts      biz.PruneOptions
	lastBackupAt   time.Time
	lastPruneAt    time.Time
	backupRunning  sync.Mutex
	stop           chan struct{}
	done           chan struct{}
}

func NewPoller(
	c *conf.Collector,
	dc *conf.Data,
	poll *biz.PollUsecase,
	jobs biz.JobRepo,
	devices biz.DeviceRepo,
	backups *biz.BackupUsecase,
	sys biz.SystemRepo,
	tel *biz.Telemetry,
) *Poller {
	var pruneOpts biz.PruneOptions
	if dc != nil && dc.GetDatabase() != nil {
		pruneOpts.RetentionDays = int(dc.GetDatabase().GetRetentionDays())
		pruneOpts.MetricRetentionDays = int(dc.GetDatabase().GetMetricRetentionDays())
	}
	if c != nil {
		pruneOpts.MaxBackupsPerDevice = int(c.GetMaxBackupsPerDevice())
	}
	var bi time.Duration
	if c != nil {
		bi = c.GetBackupInterval().AsDuration()
	}
	return &Poller{
		poll:           poll,
		jobs:           jobs,
		devices:        devices,
		backups:        backups,
		sys:            sys,
		tel:            tel,
		backupInterval: bi,
		pruneOpts:      pruneOpts,
		stop:           make(chan struct{}),
		done:           make(chan struct{}),
	}
}

func (p *Poller) Start(ctx context.Context) error {
	defer close(p.done)
	if err := p.jobs.FailRunning(ctx); err != nil {
		log.Warn("cleanup stale discovery jobs failed", "err", err)
	}
	// 初始化最近一次自动备份时间,防止进程重启时触发全网备份风暴
	if p.sys != nil {
		if latest, err := p.sys.LatestScheduledBackupAt(ctx); err == nil && !latest.IsZero() {
			p.lastBackupAt = latest
		}
	}
	opts := p.poll.Options()
	if opts.DisablePoller {
		log.Info("background poller disabled")
		<-p.stop
		return nil
	}

	tick := opts.PollInterval / 4
	if tick < 15*time.Second {
		tick = 15 * time.Second
	}
	if tick > time.Minute {
		tick = time.Minute
	}
	log.Info("background poller started", "poll_interval", opts.PollInterval, "check_every", tick)

	ticker := time.NewTicker(tick)
	defer ticker.Stop()

	for {
		select {
		case <-p.stop:
			return nil
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			started := time.Now()
			runCtx, cancel := context.WithTimeout(context.Background(), opts.PollInterval)
			n, err := p.poll.RunDue(runCtx)
			cancel()
			if p.tel != nil {
				p.tel.RecordPoll(n, time.Since(started), err)
			}
			if err != nil {
				log.Warn("poller run failed", "err", err)
			} else if n > 0 {
				log.Info("poller cycle completed", "polled_devices", n)
			}
			// 周期配置备份(避免零值风暴 + 受控并发)
			if p.backupInterval > 0 && p.backups != nil && time.Since(p.lastBackupAt) >= p.backupInterval {
				p.lastBackupAt = time.Now()
				go p.runScheduledBackups()
			}
			// 历史表生命周期 TTL 清理(每 6 小时执行一次)
			if p.sys != nil && time.Since(p.lastPruneAt) >= 6*time.Hour {
				p.lastPruneAt = time.Now()
				go p.runHistoryPrune()
			}
		}
	}
}

func (p *Poller) runScheduledBackups() {
	if !p.backupRunning.TryLock() {
		return
	}
	defer p.backupRunning.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	devs, err := p.devices.ListAll(ctx)
	if err != nil {
		return
	}
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, d := range devs {
		if !d.Managed || d.Status != biz.StatusOnline {
			continue
		}
		devID := d.ID
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			_, _ = p.backups.Run(ctx, devID, "scheduled")
		}()
	}
	wg.Wait()
}

func (p *Poller) runHistoryPrune() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pruned, err := p.sys.PruneHistory(ctx, p.pruneOpts)
	if err != nil {
		log.Warn("history TTL prune failed", "err", err)
		return
	}
	if pruned > 0 {
		log.Info("history TTL prune completed", "deleted_rows", pruned)
	}
}

func (p *Poller) Stop(ctx context.Context) error {
	select {
	case <-p.stop:
	default:
		close(p.stop)
	}
	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
