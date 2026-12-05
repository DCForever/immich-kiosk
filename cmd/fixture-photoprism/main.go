// Command fixture-photoprism runs a fake PhotoPrism /api/v1 server on loopback for UI testing.
//
// From the repo root, in a sandbox with no published ports:
//
//	go run ./cmd/fixture-photoprism                  # 127.0.0.1:13242
//	mkdir -m 755 config && cp fixture.photoprism.config.yaml config/config.yaml
//	go run .                                         # kiosk on :13000
//
// It serves three repo demo images and accepts only the dummy token "fixture-token".
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/damongolding/immich-kiosk/internal/photoprism/fixtures"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:13242", "loopback address to listen on")
	assets := flag.String("assets", "", "directory holding demo_1.jpg, demo_2.jpg and portrait.jpeg (default: find ./assets upward from the working directory)")
	flag.Parse()

	if err := run(*addr, *assets); err != nil {
		log.Fatal(err)
	}
}

func run(addr, assets string) error {
	if assets == "" {
		found, err := fixtures.FindAssetsDir(".")
		if err != nil {
			return err
		}
		assets = found
	}
	cat, err := fixtures.Load(assets)
	if err != nil {
		return err
	}
	ln, err := fixtures.Listen(addr)
	if err != nil {
		return err
	}

	srv := &http.Server{Handler: fixtures.NewHandler(cat), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("fixture PhotoPrism listening on http://%s (dummy token %q)", ln.Addr(), fixtures.Token)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
