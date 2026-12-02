package main

import (
	"bufio"
	"fmt"
	"log"
	"os"

	"github.com/gorilla/websocket"
)

func main() {
	c, _, err := websocket.DefaultDialer.Dial("ws://localhost:8080/api/v1/ws", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	fmt.Println("Connected. Type message and press Enter. Ctrl+C to exit")
	go func() {
		for {
			_, msg, err := c.ReadMessage()
			if err != nil {
				log.Println("Disconnected:", err)
				os.Exit(0)
			}
			fmt.Println("<", string(msg))
		}
	}()
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		if err := c.WriteMessage(websocket.TextMessage, scanner.Bytes()); err != nil {
			log.Fatal(err)
		}
	}
	if err := scanner.Err(); err != nil {
		log.Print(err)
	}
}
