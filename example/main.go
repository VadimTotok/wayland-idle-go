package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	wlidle "github.com/VadimTotok/wayland-idle-go"
)

func main() {
	timeout := 5 * time.Second
	w, err := wlidle.New(timeout)
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()

	fmt.Printf("Watcher running, timeout %v. Initial state: idle=%v\n", timeout, w.Idle())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	last := false
	for {
		select {
		case <-sig:
			return
		case <-ticker.C:
			cur := w.Idle()
			if cur != last {
				if cur {
					fmt.Println("IDLE")
				} else {
					fmt.Println("ACTIVE")
				}
				last = cur
			}
		}
	}
}
