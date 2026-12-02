package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"media-pipeline/model"

	amqp "github.com/rabbitmq/amqp091-go"
)

func Run(ctx context.Context, msgs <-chan amqp.Delivery, count int) error {
	if count < 1 {
		return fmt.Errorf("worker count must be positive")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	failures := make(chan error, count)
	for id := 1; id <= count; id++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				var msg amqp.Delivery
				var ok bool
				select {
				case <-ctx.Done():
					return
				case msg, ok = <-msgs:
					if !ok {
						return
					}
				}
				var task model.VideoTask
				err := json.Unmarshal(msg.Body, &task)
				if err == nil {
					err = task.Validate()
				}
				if err != nil {
					log.Printf("[WORKER-%d] Invalid message: %v; reject without requeue", id, err)
					if err := msg.Nack(false, false); err != nil {
						cancel()
						failures <- err
						return
					}
					continue
				}
				log.Printf("[WORKER-%d] START ID=%s Filename=%s Resolution=%s", id, task.ID, task.Filename, task.Resolution)
				time.Sleep(time.Second)
				if err := msg.Ack(false); err != nil {
					cancel()
					failures <- err
					return
				}
				log.Printf("[WORKER-%d] DONE ID=%s ACK", id, task.ID)
			}
		}(id)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		return err
	}
	return nil
}
