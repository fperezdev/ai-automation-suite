package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"flowwatch/internal/rules"
)

// Queue es la cola de eventos en Redis más los contadores del plan.
type Queue struct {
	RDB     *redis.Client
	RateMax int64
}

const (
	queueKey   = "fw:queue"
	rateWindow = 60 * time.Second
	rateMax    = 60
)

func OpenQueue(addr, password string) (*Queue, error) {
	rdb := redis.NewClient(&redis.Options{Addr: addr, Password: password})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, err
	}
	return &Queue{RDB: rdb}, nil
}

func (q *Queue) Ping(ctx context.Context) error { return q.RDB.Ping(ctx).Err() }

// Claim reserva el run_id por 24 h. Devuelve false si ya fue visto (409).
func (q *Queue) Claim(ctx context.Context, runID string) (bool, error) {
	return q.RDB.SetNX(ctx, "fw:dedupe:"+runID, "1", 24*time.Hour).Result()
}

// Release libera el run_id cuando el evento no llegó a encolarse.
func (q *Queue) Release(ctx context.Context, runID string) {
	q.RDB.Del(ctx, "fw:dedupe:"+runID)
}

// RateOK aplica la ventana de 60 s por flujo.
func (q *Queue) RateOK(ctx context.Context, flow string) (bool, error) {
	key := "fw:rate:" + flow
	n, err := q.RDB.Incr(ctx, key).Result()
	if err != nil {
		return false, err
	}
	if n == 1 {
		q.RDB.Expire(ctx, key, rateWindow)
	}
	max := q.RateMax
	if max <= 0 {
		max = rateMax
	}
	return n <= max, nil
}

// Push encola el evento (LPUSH) y devuelve la profundidad.
func (q *Queue) Push(ctx context.Context, ev *rules.Event) error {
	blob, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return q.RDB.LPush(ctx, queueKey, blob).Err()
}

// Pop saca un evento con BRPOP (bloqueante hasta timeout).
func (q *Queue) Pop(ctx context.Context, timeout time.Duration) (*rules.Event, error) {
	res, err := q.RDB.BRPop(ctx, timeout, queueKey).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}
	if len(res) != 2 {
		return nil, fmt.Errorf("respuesta BRPOP inesperada: %v", res)
	}
	var ev rules.Event
	if err := json.Unmarshal([]byte(res[1]), &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}

// Depth es el largo actual de la cola.
func (q *Queue) Depth(ctx context.Context) (int64, error) {
	return q.RDB.LLen(ctx, queueKey).Result()
}

// BumpError suma un error consecutivo y devuelve el total.
func (q *Queue) BumpError(ctx context.Context, flow string) (int64, error) {
	return q.RDB.Incr(ctx, "fw:consec:"+flow).Result()
}

// ResetConsec limpia el contador de errores seguidos al volver a ok.
func (q *Queue) ResetConsec(ctx context.Context, flow string) {
	q.RDB.Del(ctx, "fw:consec:"+flow, "fw:alerted:"+flow)
}

// Consec es el contador actual de errores seguidos.
func (q *Queue) Consec(ctx context.Context, flow string) int64 {
	n, _ := q.RDB.Get(ctx, "fw:consec:"+flow).Int64()
	return n
}

// AlertOnce devuelve true solo la primera vez que se dispara el flujo en el episodio.
func (q *Queue) AlertOnce(ctx context.Context, flow string) (bool, error) {
	return q.RDB.SetNX(ctx, "fw:alerted:"+flow, "1", 24*time.Hour).Result()
}

// IncrAlerts cuenta las alertas efectivamente enviadas por flujo.
func (q *Queue) IncrAlerts(ctx context.Context, flow string) {
	q.RDB.Incr(ctx, "fw:alerts:"+flow)
}

// Alerts devuelve cuántas alertas se enviaron para un flujo.
func (q *Queue) Alerts(ctx context.Context, flow string) int64 {
	n, _ := q.RDB.Get(ctx, "fw:alerts:"+flow).Int64()
	return n
}

// Flush borra las claves de FlowWatch (solo para pruebas).
func (q *Queue) Flush(ctx context.Context) error {
	keys, err := q.RDB.Keys(ctx, "fw:*").Result()
	if err != nil || len(keys) == 0 {
		return err
	}
	return q.RDB.Del(ctx, keys...).Err()
}
