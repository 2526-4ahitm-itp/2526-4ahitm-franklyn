package handlers

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"connectrpc.com/connect/v2"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/common/v1"
	exam_sessionv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/exam_session/v1"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type ExamSessionService struct {
	logger *slog.Logger
	pool   *pgxpool.Pool
	cfg    *config.Config
}

func NewExamSessionService(logger *slog.Logger, pool *pgxpool.Pool, cfg *config.Config) *ExamSessionService {
	return &ExamSessionService{logger, pool, cfg}
}

func mapDbExamSessionToProtoExam(dbExamSession *db.FrExamSession) *commonv1.ExamSession {

	return &commonv1.ExamSession{
		Id:        &commonv1.UUID{Id: dbExamSession.ID.String()},
		StudentId: &commonv1.UUID{Id: dbExamSession.StudentID.String()},
		ExamId:    &commonv1.UUID{Id: dbExamSession.ExamID.String()},

		JoinedAt: timestamppb.New(dbExamSession.JoinedAt),
		LastSeen: timestamppb.New(dbExamSession.LastSeen),
	}
}

func wrapExamSessionErr(e error, log *slog.Logger) error {
	if errors.Is(e, sql.ErrNoRows) {
		return connect.NewError(connect.CodeNotFound, "exam_session not found")
	}

	return wrapErr(e, log)
}

func (s *ExamSessionService) FindExamSessionsByExam(ctx context.Context, req *exam_sessionv1.FindExamSessionsByExamRequest) (*exam_sessionv1.FindExamSessionsByExamResponse, error) {
	if req == nil || req.ExamId == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request")
	}

	user, err := middleware.User(ctx)

	if err != nil {
		return nil, wrapExamSessionErr(err, s.logger)
	}

	if err = middleware.RequireUserType(user, db.FrUserTypeTEACHER); err != nil {
		return nil, wrapExamSessionErr(err, s.logger)
	}

	examSessions, err := db.InTxV(ctx, s.pool, func(q *db.Queries) ([]*db.FrExamSession, error) {
		var ok bool
		var err error
		if ok, err = q.ExamExists(ctx, uuid.MustParse(req.GetExamId().GetId())); err != nil {
			return nil, err
		}
		if !ok {
			// TODO: this allows a user to know if an exam they do not own exists.
			// this has to be refactored anyway to make admin queries possible,
			// the db will not distinguish if the request is by a teacher or admin,
			// perms will only be checked in code.
			// short: code will fetch exam, then check if request_user.id == exam.teacher_id
			// then will return 404 when the exam is not their exam
			return nil, connect.NewError(connect.CodeNotFound, "exam does not exist")
		}

		return q.FindExamSessionsByExam(ctx, uuid.MustParse(req.GetExamId().GetId()))
	})

	if err != nil {
		return nil, wrapExamSessionErr(err, s.logger)
	}

	var protoExamSessions []*commonv1.ExamSession

	for _, e := range examSessions {
		protoExamSessions = append(protoExamSessions, mapDbExamSessionToProtoExam(e))
	}

	return &exam_sessionv1.FindExamSessionsByExamResponse{
		ExamSessions: protoExamSessions,
	}, nil
}

func (s *ExamSessionService) FindExamSessionById(ctx context.Context, req *exam_sessionv1.FindExamSessionByIdRequest) (*exam_sessionv1.FindExamSessionByIdResponse, error) {
	if req == nil || req.Id == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request")
	}

	user, err := middleware.User(ctx)

	if err != nil {
		return nil, wrapExamSessionErr(err, s.logger)
	}

	if err = middleware.RequireUserType(user, db.FrUserTypeTEACHER); err != nil {
		return nil, wrapExamSessionErr(err, s.logger)
	}

	examSession, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrExamSession, error) {
		return q.FindExamSessionById(ctx, uuid.MustParse(req.GetId().GetId()))
	})

	if err != nil {
		return nil, wrapExamSessionErr(err, s.logger)
	}

	return &exam_sessionv1.FindExamSessionByIdResponse{
		ExamSession: mapDbExamSessionToProtoExam(examSession),
	}, nil
}
