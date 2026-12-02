package worker

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"media-pipeline/model"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

type acknowledger struct {
	ack  atomic.Int32
	nack atomic.Int32
}

func (a *acknowledger) Ack(tag uint64, multiple bool) error           { a.ack.Add(1); return nil }
func (a *acknowledger) Nack(tag uint64, multiple, requeue bool) error { a.nack.Add(1); return nil }
func (a *acknowledger) Reject(tag uint64, requeue bool) error         { return nil }

func TestPoolAcknowledgments(t *testing.T) {
	a := &acknowledger{}
	messages := make(chan amqp.Delivery, 4)
	body, err := json.Marshal(model.VideoTask{
		ID:         uuid.NewString(),
		Filename:   "test.mp4",
		Resolution: "720p",
		CreatedAt:  time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		messages <- amqp.Delivery{Acknowledger: a, Body: body}
	}
	messages <- amqp.Delivery{Acknowledger: a, Body: []byte("broken JSON")}
	close(messages)
	if err := Run(context.Background(), messages, 3); err != nil {
		t.Fatal(err)
	}
	if a.ack.Load() != 3 || a.nack.Load() != 1 {
		t.Fatalf("ack=%d nack=%d", a.ack.Load(), a.nack.Load())
	}
}

func TestCanceledPool(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Run(ctx, make(chan amqp.Delivery), 3); err != nil {
		t.Fatal(err)
	}
}

func TestGracefulShutdownFinishesActiveTask(t *testing.T) {
	a := &acknowledger{}
	body, err := json.Marshal(model.VideoTask{
		ID:         uuid.NewString(),
		Filename:   "test.mp4",
		Resolution: "720p",
		CreatedAt:  time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	messages := make(chan amqp.Delivery)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, messages, 3) }()
	select {
	case messages <- amqp.Delivery{Acknowledger: a, Body: body}:
	case <-time.After(5 * time.Second):
		t.Fatal("pool did not receive task")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pool did not stop")
	}
	if a.ack.Load() != 1 {
		t.Fatal("active task was not acknowledged")
	}
}
