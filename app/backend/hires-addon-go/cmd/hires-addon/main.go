package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
	"github.com/syrrnight/daze/hires-addon/server"
	"github.com/syrrnight/daze/hires-addon/stats"
)

func main() {
	settings, err := config.Load()
	if err != nil { log.Fatalf("load config: %v", err) }
	traffic := stats.New(settings.DataDir + string(os.PathSeparator) + "stats.json")
	handler := server.NewHandler(settings, traffic)
	httpServer := &http.Server{
		Addr: ":8080",
		Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout: 60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	handler.StartBackground(ctx)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("HTTP shutdown: %v", err)
		}
		_ = traffic.Save(true)
	}()

	log.Printf("starting %s %s on %s", settings.AddonName, settings.AddonVersion, httpServer.Addr)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("HTTP server: %v", err)
	}
}
