package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"time"

	"media-pipeline/internal/broker"
	"media-pipeline/model"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

func run() error {
	count := flag.Int("count", 1, "Number of tasks")
	filename := flag.String("file", "test.mp4", "Input filename")
	resolution := flag.String("resolution", "720p", "Target resolution")
	flag.Parse()
	if *count < 1 {
		return fmt.Errorf("count must be positive")
	}
	task := model.VideoTask{
		ID:         uuid.NewString(),
		Filename:   *filename,
		Resolution: *resolution,
		CreatedAt:  time.Now().UTC(),
	}
	if err := task.Validate(); err != nil {
		return err
	}
	conn, ch, err := broker.Open()
	if err != nil {
		return err
	}
	defer conn.Close()
	defer ch.Close()
	if err := ch.Confirm(false); err != nil {
		return err
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))
	for i := 0; i < *count; i++ {
		task.ID = uuid.NewString()
		task.CreatedAt = time.Now().UTC()
		body, err := json.Marshal(task)
		if err != nil {
			return err
		}
		if err := ch.Publish("", broker.Queue, false, false, amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			MessageId:    task.ID,
			Timestamp:    task.CreatedAt,
			Body:         body,
		}); err != nil {
			return err
		}
		select {
		case confirmation, ok := <-confirms:
			if !ok || !confirmation.Ack {
				return fmt.Errorf("broker did not confirm publication")
			}
		case <-time.After(10 * time.Second):
			return fmt.Errorf("publication confirmation timed out")
		}
		log.Printf("[PRODUCER] Published ID=%s Filename=%s Resolution=%s", task.ID, task.Filename, task.Resolution)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
