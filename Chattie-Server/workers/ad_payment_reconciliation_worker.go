package workers

import (
	"context"
	"time"
)

type ADPaymentReconciliationProcessor interface {
	ReconcilePendingADPayments(ctx context.Context, limit int)
}

type ADPaymentReconciliationWorker struct {
	Processor ADPaymentReconciliationProcessor
	Interval  time.Duration
	Batch     int
}

func NewADPaymentReconciliationWorker(processor ADPaymentReconciliationProcessor) *ADPaymentReconciliationWorker {
	return &ADPaymentReconciliationWorker{
		Processor: processor,
		Interval:  30 * time.Second,
		Batch:     5,
	}
}

func (w *ADPaymentReconciliationWorker) Start(ctx context.Context) {
	if w.Processor == nil {
		return
	}
	interval := w.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		w.processBatch(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.processBatch(ctx)
			}
		}
	}()
}

func (w *ADPaymentReconciliationWorker) processBatch(ctx context.Context) {
	batch := w.Batch
	if batch <= 0 {
		batch = 5
	}
	batchCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	w.Processor.ReconcilePendingADPayments(batchCtx, batch)
}
