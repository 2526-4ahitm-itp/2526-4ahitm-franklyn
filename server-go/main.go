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

	"charm.land/log/v2"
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

func run(ctx context.Context, w io.Writer, args []string, cfg *config.Config) error {

	fmt.Println(bannerRed)

	var options log.Options

	if cfg.LogLevel == slog.LevelDebug {
		options = log.Options{
			ReportTimestamp: true,
			ReportCaller:    true,
		}
	} else {
		options = log.Options{
			ReportTimestamp: true,
		}
	}

	charm := log.NewWithOptions(os.Stderr, options)

	logger := slog.New(charm)

	logger.Info(fmt.Sprintf("Franklyn (%s) is starting...", config.Version))
	if cfg.Dev {
		logger.Warn("FRANKLYN IS IN DEVELOPMENT MODE! DO NOT HOST FRANKLYN IN DEV MODE!")
		logger.Warn("FRANKLYN IS IN DEVELOPMENT MODE! DO NOT HOST FRANKLYN IN DEV MODE!")
		logger.Warn("FRANKLYN IS IN DEVELOPMENT MODE! DO NOT HOST FRANKLYN IN DEV MODE!")
	}

	g, gctx := errgroup.WithContext(ctx)
	var pool *pgxpool.Pool
	var oidc *service.OIDC

	logger.Info("Starting to acquire resources...")

	g.Go(func() (err error) {
		pool, err = createResourceWithBackoff(
			gctx,
			"postgres",
			fmt.Sprintf("%s:%d", cfg.DBHost, cfg.DBPort),
			logger.WithGroup("db"),
			120,
			10,
			func(ctx context.Context) (*pgxpool.Pool, error) {
				return db.CreatePool(ctx, logger.WithGroup("db"), cfg)
			},
		)
		return
	})

	g.Go(func() (err error) {
		oidc, err = createResourceWithBackoff(
			gctx,
			"keycloak",
			cfg.KCProviderURL,
			logger.WithGroup("oidc"),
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

		logger.Error(
			"Failed to acquire one of the resources",
			"Database", pool != nil,
			"keycloak", oidc != nil,
		)

		return err
	}

	defer pool.Close()

	logger.Info("All resources acquired. Now starting...")

	queries := db.New(pool)

	var httpLog = slog.NewLogLogger(
		logger.WithGroup("serve").Handler(),
		slog.LevelInfo,
	)

	wsHub := handlers.NewHub()

	wsErr := make(chan error, 1)
	go func() {
		wsErr <- wsHub.StartWebsocketHub(logger.WithGroup("ws_hub"))
	}()

	httpSrv, p := boundary.NewServer(ctx, logger.WithGroup("boundary"), cfg,
		queries, pool, oidc, wsHub)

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
		return err // bind failed or server died
	case err := <-wsErr:
		return err
	case <-ctx.Done():
		httpShutdownContext, httpCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer httpCancel()
		httpErr := httpServer.Shutdown(httpShutdownContext)
		if httpErr != nil {
			logger.Error("failed to properly shutdown the http server", "error", httpErr)
		}

		wsShutdownCtx, wsCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer wsCancel()
		wsErr := wsHub.Shutdown(wsShutdownCtx)
		if wsErr != nil {
			logger.Error("failed to properly shutdown the websocket hub", "error", wsErr)
		}

		if httpErr != nil || wsErr != nil {
			return fmt.Errorf(
				"http error: %w\n---\nwebsocket hub error: %w",
				httpErr,
				wsErr,
			)
		}
		return nil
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
	log.Info("Loading config...")
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf(
			"Loading configuration failed:\n%s\n\n"+
				"If you have issues configuring Franklyn then check out the docs at "+
				"https://franklyn.htl-leonding.ac.at/en/guide/self-host/environment-variables/"+
				"\nExiting now...",
			strings.ReplaceAll(err.Error(), ";", "\n"),
		)
	}
	defer cancel()
	if err := run(ctx, os.Stdout, os.Args, &cfg); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}
