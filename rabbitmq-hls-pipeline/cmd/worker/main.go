package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"media-pipeline/internal/broker"
	"media-pipeline/internal/worker"
)

func run() error {
	conn, ch, err := broker.Open()
	if err != nil {
		return err
	}
	defer conn.Close()
	defer ch.Close()
	if err := ch.Qos(3, 0, false); err != nil {
		return err
	}
	msgs, err := ch.Consume(broker.Queue, "video-worker-pool", false, false, false, false, nil)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Println("[WORKER] Pool=3 Prefetch=3 Manual ACK; Ctrl+C to stop")
	if err := worker.Run(ctx, msgs, 3); err != nil {
		return err
	}
	if ctx.Err() == nil {
		return fmt.Errorf("delivery channel closed; restart worker after broker recovery")
	}
	if ctx.Err() != nil {
		log.Println("[WORKER] Active tasks finished; closing channel; unacknowledged messages return to queue")
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
