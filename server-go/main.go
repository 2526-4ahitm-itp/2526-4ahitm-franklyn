package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	charmlog "charm.land/log/v2"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/handlers"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

// //go:embed banner-red-nologo.txt
// var bannerRedNoLogo string
//
// //go:embed banner-neutral.txt
// var bannerNeutral string
//
// //go:embed banner-neutral-nologo.txt
// var bannerNeutralNoLogo string

//go:embed banner-red.txt
var bannerRed string

// //go:embed banner-green.txt
// var bannerGreen string
//
// //go:embed banner-magenta.txt
// var bannerMagenta string

func run(ctx context.Context, w io.Writer, args []string, cfg *config.Config) (code int) {
	code = 0

	fmt.Println(bannerRed)

	var options charmlog.Options

	if cfg.LogLevel == slog.LevelDebug {
		options = charmlog.Options{
			ReportTimestamp: true,
			ReportCaller:    true,
		}
	} else {
		options = charmlog.Options{
			ReportTimestamp: true,
		}
	}

	charm := charmlog.NewWithOptions(os.Stderr, options)

	log := slog.New(charm)

	log.Info(fmt.Sprintf("Franklyn (%s) is starting...", config.Version))
	if cfg.Dev {
		log.Warn("FRANKLYN IS IN DEVELOPMENT MODE! DO NOT HOST FRANKLYN IN DEV MODE!")
		log.Warn("FRANKLYN IS IN DEVELOPMENT MODE! DO NOT HOST FRANKLYN IN DEV MODE!")
		log.Warn("FRANKLYN IS IN DEVELOPMENT MODE! DO NOT HOST FRANKLYN IN DEV MODE!")
	}

	g, gctx := errgroup.WithContext(ctx)
	var pool *pgxpool.Pool
	var oidc *service.OIDC

	log.Info("Starting to acquire resources...")

	g.Go(func() (err error) {
		pool, err = createResourceWithBackoff(
			gctx,
			"postgres",
			fmt.Sprintf("%s:%d", cfg.DBHost, cfg.DBPort),
			log.WithGroup("db"),
			120,
			10,
			func(ctx context.Context) (*pgxpool.Pool, error) {
				return db.CreatePool(ctx, log.WithGroup("db"), cfg)
			},
		)
		return
	})

	g.Go(func() (err error) {
		oidc, err = createResourceWithBackoff(
			gctx,
			"keycloak",
			cfg.KCProviderURL,
			log.WithGroup("oidc"),
			120,
			10,
			func(ctx context.Context) (*service.OIDC, error) {
				return service.CreateOIDC(cfg, ctx)
			},
		)
		return
	})

	if err := g.Wait(); err != nil {
		if pool != nil {
			pool.Close()
		}

		log.Error(
			"Failed to acquire one of the resources",
			"Database", pool != nil,
			"Keycloak", oidc != nil,
		)

		return 1
	}

	defer pool.Close()

	log.Info("All resources acquired. Now starting...")

	queries := db.New(pool)

	var httpLog = slog.NewLogLogger(
		log.WithGroup("serve").Handler(),
		slog.LevelInfo,
	)

	httpSrv, p := boundary.NewServer(ctx, log.WithGroup("boundary"), cfg,
		queries, pool, oidc)

	httpServer := &http.Server{
		Addr:      net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:   httpSrv,
		ErrorLog:  httpLog,
		Protocols: p,
	}

	srvErr := make(chan error, 1)
	go func() {
		httpLog.Print("Listening on " + httpServer.Addr)
		srvErr <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-srvErr:
		log.Error("http server failed", "error", err)
		return 1
	case <-ctx.Done():
		log.Info("[SHUTDOWN] Shutdown signal received! Shutting down...")
		httpShutdownContext, httpCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer httpCancel()
		log.Info("[SHUTDOWN] Waiting for http server to shut down...")
		httpErr := httpServer.Shutdown(httpShutdownContext)
		if httpErr != nil {
			log.Error("[SHUTDOWN] Failed to properly shutdown the http server", "error", httpErr)
		}

		wsShutdownCtx, wsCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer wsCancel()
		log.Info("[SHUTDOWN] Waiting for websocket connections...")
		wsErr := handlers.Hub.Wait(wsShutdownCtx)

		if wsErr != nil {
			log.Error("[SHUTDOWN] Failed to properly shutdown the websocket hub", "error", wsErr)
		}

		if httpErr != nil || wsErr != nil {
			log.Error("[SHUTDOWN] Failed to shut down Franklyn Server gracefully",
				"http error", httpErr, "websocket error", wsErr)
			return 1
		}
		log.Info("[SHUTDOWN] successfully shut down Franklyn Server. Bye!")
		return
	}
}

func createResourceWithBackoff[T any](
	ctx context.Context,
	resourceName string,
	address string,
	logger *slog.Logger,
	maxSeconds float64,
	maxTries int,
	constructor func(ctx context.Context) (T, error),
) (T, error) {

	logger = logger.WithGroup("resource")
	logger.InfoContext(
		ctx,
		fmt.Sprintf("connecting to %s...", resourceName),
		"address",
		address,
	)

	var err error
	var resource T

	backoff := 2.0

	for tries := 1; tries <= maxTries; tries++ {
		resource, err = constructor(ctx)
		rand := rand.Float64()/20.0 + 0.9

		retryIn := time.Duration(math.Round(backoff*rand*10)) * time.Second / 10

		if err != nil {
			backoff = math.Min(backoff*1.6, maxSeconds)

			if tries > 1 {
				level := slog.LevelInfo
				if tries > 4 {
					level = slog.LevelWarn
				}

				lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
				lastLine := strings.TrimSpace(lines[len(lines)-1])

				logger.Log(ctx,
					level,
					fmt.Sprintf("connecting to %s...\t", resourceName),
					"tries", tries,
					"retry_in", retryIn,
					"error", lastLine,
				)
			}

			select {
			case <-time.After(retryIn):
			case <-ctx.Done():
				return resource, ctx.Err()
			}

		} else {
			return resource, err
		}
	}

	return resource, fmt.Errorf(
		"failed to acquire %s: failed all %d tries",
		resourceName,
		maxTries,
	)
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	charmlog.Info("Loading config...")
	cfg, err := config.LoadConfig()
	if err != nil {
		charmlog.Fatalf(
			"Loading configuration failed:\n%s\n\n"+
				"If you have issues configuring Franklyn then check out the docs at "+
				"https://franklyn.htl-leonding.ac.at/en/guide/self-host/environment-variables/"+
				"\nExiting now...",
			strings.ReplaceAll(err.Error(), ";", "\n"),
		)
	}
	defer cancel()
	code := run(ctx, os.Stdout, os.Args, &cfg)
	os.Exit(code)
}
