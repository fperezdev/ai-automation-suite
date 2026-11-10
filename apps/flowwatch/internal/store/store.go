// Package store encapsula Mongo (corridas, flujos, crudos) y Redis (cola, dedupe, contadores).
package store

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"flowwatch/internal/rules"
)

type Store struct {
	MC     *mongo.Client
	DB     *mongo.Database
	Runs   *mongo.Collection
	Raw    *mongo.Collection
	Flows  *mongo.Collection
	Queue  *Queue
}

// Run es el documento guardado en la colección runs.
type Run struct {
	Flow         string         `bson:"flow" json:"flow"`
	RunID        string         `bson:"run_id" json:"run_id"`
	Status       string         `bson:"status" json:"status"`
	StartedAt    time.Time      `bson:"started_at" json:"started_at"`
	FinishedAt   time.Time      `bson:"finished_at" json:"finished_at"`
	DurationMS   int64          `bson:"duration_ms" json:"duration_ms"`
	Items        *int           `bson:"items,omitempty" json:"items,omitempty"`
	Error        string         `bson:"error,omitempty" json:"error,omitempty"`
	Meta         any            `bson:"meta,omitempty" json:"meta,omitempty"`
	ReceivedAt   time.Time      `bson:"received_at" json:"received_at"`
}

func Open(ctx context.Context, mongoURI, dbName string) (*Store, error) {
	cli, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		return nil, err
	}
	db := cli.Database(dbName)
	st := &Store{
		MC:    cli,
		DB:    db,
		Runs:  db.Collection("runs"),
		Raw:   db.Collection("events_raw"),
		Flows: db.Collection("flows"),
	}
	return st, nil
}

// EnsureIndexes crea los índices del plan (idempotente).
func (s *Store) EnsureIndexes(ctx context.Context) error {
	if _, err := s.Runs.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "flow", Value: 1}, {Key: "started_at", Value: -1}},
		Options: options.Index().SetName("flow_started"),
	}); err != nil {
		return err
	}
	if _, err := s.Runs.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "run_id", Value: 1}},
		Options: options.Index().SetName("run_id_unique").SetUnique(true),
	}); err != nil {
		return err
	}
	_, err := s.Raw.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "at", Value: 1}},
		Options: options.Index().SetName("ttl_30d").SetExpireAfterSeconds(2592000),
	})
	return err
}

// Ping verifica Mongo.
func (s *Store) Ping(ctx context.Context) error {
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return s.MC.Ping(c, nil)
}

// InsertRun guarda la corrida; devuelve rules.ErrDuplicate si el run_id ya existe.
func (s *Store) InsertRun(ctx context.Context, r Run) error {
	_, err := s.Runs.InsertOne(ctx, r)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return rules.ErrDuplicate
		}
		return err
	}
	return nil
}

// InsertRaw guarda el payload original para auditoría (TTL 30 días).
func (s *Store) InsertRaw(ctx context.Context, flow, runID string, payload any) error {
	_, err := s.Raw.InsertOne(ctx, bson.M{
		"flow": flow, "run_id": runID, "payload": payload, "at": time.Now().UTC(),
	})
	return err
}

// Summary agrega las corridas de los últimos días.
func (s *Store) Summary(ctx context.Context, flow string, days int) (Summary, error) {
	since := time.Now().UTC().AddDate(0, 0, -days)
	cur, err := s.Runs.Find(ctx, bson.M{"flow": flow, "started_at": bson.M{"$gte": since}},
		options.Find().SetSort(bson.D{{Key: "started_at", Value: -1}}).SetLimit(20000))
	if err != nil {
		return Summary{}, err
	}
	defer cur.Close(ctx)
	var runs []Run
	if err := cur.All(ctx, &runs); err != nil {
		return Summary{}, err
	}
	out := Summary{Flow: flow, Runs: len(runs)}
	dur := make([]int64, 0, len(runs))
	for _, r := range runs {
		if r.Status == "error" {
			out.Errors++
		}
		dur = append(dur, r.DurationMS)
		if out.LastRun == nil || r.StartedAt.After(*out.LastRun) {
			t := r.StartedAt
			out.LastRun = &t
		}
	}
	out.P50MS = rules.Percentile(dur, 50)
	out.P95MS = rules.Percentile(dur, 95)
	return out, nil
}

// Summary es la respuesta de GET /v1/flows/{flow}/summary.
type Summary struct {
	Flow       string    `json:"flow"`
	Runs       int       `json:"runs"`
	Errors     int       `json:"errors"`
	P50MS      int64     `json:"p50_ms"`
	P95MS      int64     `json:"p95_ms"`
	LastRun    *time.Time `json:"last_run"`
	ConsecErr  int64     `json:"consecutive_errors"`
}

// Recent devuelve las últimas corridas de un flujo.
func (s *Store) Recent(ctx context.Context, flow string, limit int) ([]Run, error) {
	cur, err := s.Runs.Find(ctx, bson.M{"flow": flow},
		options.Find().SetSort(bson.D{{Key: "started_at", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var runs []Run
	if err := cur.All(ctx, &runs); err != nil {
		return nil, err
	}
	for i := range runs {
		runs[i].Meta = Normalize(runs[i].Meta)
	}
	return runs, nil
}

// Normalize convierte los documentos BSON que el driver deja como bson.D/bson.A
// en map[string]any / []any para que el JSON del API sea JSON normal.
func Normalize(v any) any {
	switch t := v.(type) {
	case bson.D:
		m := make(map[string]any, len(t))
		for _, e := range t {
			m[e.Key] = Normalize(e.Value)
		}
		return m
	case bson.M:
		m := make(map[string]any, len(t))
		for k, val := range t {
			m[k] = Normalize(val)
		}
		return m
	case bson.A:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = Normalize(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = Normalize(val)
		}
		return out
	default:
		return v
	}
}

func (s *Store) String() string {
	return fmt.Sprintf("mongo=%s", s.DB.Name())
}
