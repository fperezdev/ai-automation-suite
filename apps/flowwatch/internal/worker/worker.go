// Package worker consume la cola, guarda corridas y dispara alertas.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"flowwatch/internal/alert"
	"flowwatch/internal/rules"
	"flowwatch/internal/store"
)

const AlertThreshold = 3

type Worker struct {
	Store *store.Store
	Queue *store.Queue
	Alert *alert.Notifier
}

// Run consume hasta que el contexto se cancele.
func (w *Worker) Run(ctx context.Context) error {
	log.Printf("worker: escuchando fw:queue")
	for {
		if ctx.Err() != nil {
			return nil
		}
		ev, err := w.Queue.Pop(ctx, 2*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Printf("worker: BRPOP: %v", err)
			time.Sleep(time.Second)
			continue
		}
		if ev == nil {
			continue
		}
		if err := w.handle(ctx, ev); err != nil {
			log.Printf("worker: run %s: %v", ev.RunID, err)
		}
	}
}

func (w *Worker) handle(ctx context.Context, ev *rules.Event) error {
	var meta any
	if len(ev.Meta) > 0 {
		_ = json.Unmarshal(ev.Meta, &meta)
	}
	run := store.Run{
		Flow:       ev.Flow,
		RunID:      ev.RunID,
		Status:     ev.Status,
		StartedAt:  ev.StartedAt.UTC(),
		FinishedAt: ev.FinishedAt.UTC(),
		DurationMS: ev.DurationMS(),
		Items:      ev.Items,
		Error:      ev.Error,
		Meta:       meta,
		ReceivedAt: time.Now().UTC(),
	}
	if err := w.Store.InsertRun(ctx, run); err != nil {
		if errors.Is(err, rules.ErrDuplicate) {
			log.Printf("worker: duplicado %s (ignorado)", ev.RunID)
			return nil
		}
		return err
	}

	if ev.Status == "ok" {
		w.Queue.ResetConsec(ctx, ev.Flow)
		return nil
	}

	n, err := w.Queue.BumpError(ctx, ev.Flow)
	if err != nil {
		return err
	}
	if n < AlertThreshold {
		return nil
	}
	first, err := w.Queue.AlertOnce(ctx, ev.Flow)
	if err != nil || !first {
		return err
	}
	msg := w.Alert.Message(ev.Flow, n, ev.Error, ev.RunID)
	if err := w.Alert.Send(ctx, msg); err != nil {
		w.Queue.RDB.Del(ctx, "fw:alerted:"+ev.Flow)
		return err
	}
	w.Queue.IncrAlerts(ctx, ev.Flow)
	log.Printf("worker: alerta enviada flow=%s consec=%d", ev.Flow, n)
	return nil
}
