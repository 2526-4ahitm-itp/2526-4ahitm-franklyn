package boundary

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/grpcreflect/v2"
	"connectrpc.com/validate"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/handlers"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/service"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/exam/v1/examv1connect"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/exam_session/v1/exam_sessionv1connect"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/notice/v1/noticev1connect"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/server/v1/serverv1connect"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/settings/v1/settingsv1connect"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/user/v1/userv1connect"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	*slog.Logger
	*db.Queries
	*pgxpool.Pool
	*service.OIDC
}

func NewServer(
	ctx context.Context,
	logger *slog.Logger,
	cfg *config.Config,
	q *db.Queries,
	pool *pgxpool.Pool,
	oidc *service.OIDC,
	tasksWaitGroup *sync.WaitGroup,
) (http.Handler, *http.Protocols) {

	server := connect.NewServer(
		validate.NewServerInterceptor(),
		middleware.NewAuthInterceptor(cfg, logger, oidc),
	)

	go handlers.StartWebsocketHub(ctx, tasksWaitGroup, pool, logger.WithGroup("hub"))

	examv1connect.RegisterExamServiceHandler(server, handlers.NewExamService(logger, pool, cfg))
	settingsv1connect.RegisterSettingsServiceHandler(server, handlers.NewSettingsService(logger, pool, cfg))
	userv1connect.RegisterUserServiceHandler(server, handlers.NewUserService(logger, pool, cfg))
	noticev1connect.RegisterNoticeServiceHandler(server, handlers.NewNoticeService(logger, pool, cfg))
	exam_sessionv1connect.RegisterExamSessionServiceHandler(server, handlers.NewExamSessionService(logger, pool, cfg))
	serverv1connect.RegisterServerInformationServiceHandler(server, handlers.NewServerInformationService(logger, pool, cfg))

	if cfg.Dev {
		grpcreflect.Register(server)
	}

	mux := http.NewServeMux()

	connecthttp.Mount(mux, server)

	mux.HandleFunc("/api/ws/sentinel", handlers.HandleWebsocket(
		ctx,
		tasksWaitGroup,
		cfg,
		logger.WithGroup("ws").WithGroup("sentinel"),
		pool,
		oidc,
		handlers.HandleSentinelMessage,
		func(ctx context.Context, fu *db.FrUser) bool {
			return true
		},
	))

	mux.HandleFunc("/api/ws/proctor", handlers.HandleWebsocket(
		ctx,
		tasksWaitGroup,
		cfg,
		logger.WithGroup("ws").WithGroup("proctor"),
		pool,
		oidc,
		handlers.HandleProctorMessage,
		func(ctx context.Context, user *db.FrUser) bool {
			err := middleware.RequireUserType(user, db.FrUserTypeTEACHER)
			return err == nil
		},
	))

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		err := pool.Ping(r.Context())

		enc := json.NewEncoder(w)

		w.Header().Set("Content-Type", "application/health+json")
		if err != nil {
			logger.Error("Healthcheck database ping failed", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			_ = enc.Encode(map[string]string{
				"status": "fail",
			})
		} else {
			w.WriteHeader(http.StatusOK)
			_ = enc.Encode(map[string]string{
				"status": "pass",
			})
		}
	})

	p := new(http.Protocols)
	p.SetHTTP1(true)
	p.SetUnencryptedHTTP2(true)
	return mux, p
}
