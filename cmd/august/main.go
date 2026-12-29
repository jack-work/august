package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/figaro"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	os.Exit(run(ctx, &app{
		forms: func(person string) august.Forms {
			return &figaro.Forms{Socket: figaro.Socket(), Person: person}
		},
		figaro: os.Getenv("FIGARO_ARIA"),
		user:   os.Getenv("USER"),
		now:    time.Now,
		newID:  august.RandomID,
		read:   readFile,
		in:     os.Stdin,
		out:    os.Stdout,
		err:    os.Stderr,
	}, os.Args[1:]))
}

func readFile(path string, in io.Reader) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(in)
	}
	return os.ReadFile(path)
}
