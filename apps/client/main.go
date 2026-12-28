package main

import (
	"flag"
	"log"
	"os"

	"github.com/heartleo/zlib/apps/client/app"
)

func run() error {
	dir := flag.String("data-dir", "", "local Noctua data directory")
	remote := flag.String("server-url", "", "connect to a Noctua server")
	shots := flag.String("demo-shot-dir", "", "capture a 2x walkthrough in an isolated library")
	flag.Parse()
	if *shots != "" {
		tmp, e := os.MkdirTemp("", "noctua-review-*")
		if e != nil {
			return e
		}
		defer os.RemoveAll(tmp)
		*dir = tmp
		*remote = ""
	}
	client, e := app.Connect(*dir, *remote)
	if e != nil {
		return e
	}
	if client.Local != nil {
		defer client.Local.Close()
	}
	if *shots != "" {
		return app.Capture(client, *shots)
	}
	return app.Run(client)
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
