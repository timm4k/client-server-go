package broker

import (
	"os"

	amqp "github.com/rabbitmq/amqp091-go"
)

const Queue = "video_tasks"

func URL() string {
	if value := os.Getenv("AMQP_URL"); value != "" {
		return value
	}
	return "amqp://guest:guest@localhost:5672/"
}

func Open() (*amqp.Connection, *amqp.Channel, error) {
	conn, err := amqp.Dial(URL())
	if err != nil {
		return nil, nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	if _, err = ch.QueueDeclare(Queue, true, false, false, false, nil); err != nil {
		ch.Close()
		conn.Close()
		return nil, nil, err
	}
	return conn, ch, nil
}
