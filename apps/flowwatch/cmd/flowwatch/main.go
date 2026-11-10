// Comando flowwatch: ingestor y worker del plan docs/plan-flowwatch.md.
//
//	flowwatch serve    # API HTTP (:8095)
//	flowwatch worker   # consume fw:queue
//	flowwatch all      # ambos en un proceso (desarrollo)
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"flowwatch/internal/alert"
	"flowwatch/internal/server"
	"flowwatch/internal/store"
	"flowwatch/internal/worker"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	mode := "all"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	mongoURI := env("MONGO_URI", "mongodb://127.0.0.1:27018")
	dbName := env("MONGO_DB", "flowwatch")
	redisAddr := env("REDIS_ADDR", "127.0.0.1:6380")
	redisPass := env("REDIS_PASSWORD", "")
	addr := env("LISTEN", ":8095")
	token := env("FLOWWATCH_TOKEN", "")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, mongoURI, dbName)
	if err != nil {
		log.Fatalf("mongo: %v", err)
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = st.MC.Disconnect(c)
	}()
	if err := st.EnsureIndexes(ctx); err != nil {
		log.Fatalf("indices: %v", err)
	}

	q, err := store.OpenQueue(redisAddr, redisPass)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}

	if v := env("RATE_MAX", ""); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			q.RateMax = n
		}
	}

	notifier := &alert.Notifier{File: os.Getenv("ALERT_FILE")}
	if cmd := os.Getenv("ALERT_CMD"); cmd != "" {
		parts := strings.Fields(cmd)
		notifier.Cmd, notifier.Args = parts[0], parts[1:]
	}

	w := &worker.Worker{Store: st, Queue: q, Alert: notifier}

	switch mode {
	case "worker":
		if err := w.Run(ctx); err != nil {
			log.Fatalf("worker: %v", err)
		}
		return
	case "serve", "all":
	default:
		log.Fatalf("modo desconocido %q (serve|worker|all)", mode)
	}

	go func() {
		if err := w.Run(ctx); err != nil {
			log.Printf("worker: %v", err)
		}
	}()

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.New(st, q, token),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("flowwatch %s en %s (mongo=%s redis=%s)", mode, addr, mongoURI, redisAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("apagando...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}
