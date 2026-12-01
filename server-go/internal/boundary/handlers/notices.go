package handlers

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/common/v1"
	noticev1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/notice/v1"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/util"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type NoticeService struct {
	logger *slog.Logger
	q      *db.Queries
	pool   *pgxpool.Pool
	cfg    *config.Config
}

func NewNoticeService(logger *slog.Logger, q *db.Queries, pool *pgxpool.Pool, cfg *config.Config) *NoticeService {
	return &NoticeService{logger, q, pool, cfg}
}

// The id is not mapped, only the fields: content, type, start_time and end_time
func mapProtoNoticeToDbNotice(protoNotice *commonv1.Notice) (*db.FrNotice, error) {

	var dbType db.FrNoticeType
	switch protoNotice.GetType() {
	case commonv1.NoticeType_NOTICE_TYPE_ALERT:
		dbType = db.FrNoticeTypeAlert
	case commonv1.NoticeType_NOTICE_TYPE_SINGLE:
		dbType = db.FrNoticeTypeSingle
	case commonv1.NoticeType_NOTICE_TYPE_TIMED:
		dbType = db.FrNoticeTypeTimed
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request")
	}

	var startTime *time.Time
	var endTime *time.Time

	if protoNotice.GetStartTime() != nil {
		st := protoNotice.GetStartTime().AsTime()
		startTime = &st
	}
	if protoNotice.GetEndTime() != nil {
		et := protoNotice.GetEndTime().AsTime()
		endTime = &et
	}

	return &db.FrNotice{
		Content:   protoNotice.GetContent(),
		Type:      dbType,
		StartTime: startTime,
		EndTime:   endTime,
	}, nil

}

func mapDbNoticeToProtoNotice(dbNotice *db.FrNotice) *commonv1.Notice {
	var noticeType commonv1.NoticeType
	switch dbNotice.Type {
	case db.FrNoticeTypeAlert:
		noticeType = commonv1.NoticeType_NOTICE_TYPE_ALERT
	case db.FrNoticeTypeSingle:
		noticeType = commonv1.NoticeType_NOTICE_TYPE_SINGLE
	case db.FrNoticeTypeTimed:
		noticeType = commonv1.NoticeType_NOTICE_TYPE_TIMED
	default:
		noticeType = commonv1.NoticeType_NOTICE_TYPE_UNSPECIFIED
	}

	var startTime *timestamppb.Timestamp
	var endTime *timestamppb.Timestamp

	if dbNotice.StartTime != nil {
		startTime = timestamppb.New(*dbNotice.StartTime)
	}
	if dbNotice.EndTime != nil {
		endTime = timestamppb.New(*dbNotice.EndTime)
	}

	return &commonv1.Notice{
		Id: &commonv1.UUID{
			Id: dbNotice.ID.String(),
		},
		Type:      noticeType,
		Content:   dbNotice.Content,
		StartTime: startTime,
		EndTime:   endTime,
	}

}

func wrapNoticeErr(e error, log *slog.Logger) error {
	if errors.Is(e, sql.ErrNoRows) {
		return connect.NewError(connect.CodeNotFound, "notice not found")
	}

	return wrapErr(e, log)
}

func validateNoticeFields(
	p *util.Problems,
	content string,
	noticeType commonv1.NoticeType,
	start_time *timestamppb.Timestamp,
	end_time *timestamppb.Timestamp,
) {
	p.Require(content != "", "content", "must not be empty")

	p.Require(
		noticeType == commonv1.NoticeType_NOTICE_TYPE_ALERT ||
			noticeType == commonv1.NoticeType_NOTICE_TYPE_SINGLE ||
			noticeType == commonv1.NoticeType_NOTICE_TYPE_TIMED,
		"type",
		"must be one of `NOTICE_TYPE_ALERT`, `NOTICE_TYPE_SINGLE` or `NOTICE_TYPE_TIMED`",
	)

	if noticeType == commonv1.NoticeType_NOTICE_TYPE_TIMED {

		p.Require(start_time != nil, "start_time", "must not be null if type is `timed`")
		p.Require(end_time != nil, "end_time", "must not be null if type is `timed`")
		if start_time != nil {
			err := start_time.CheckValid()
			if err != nil {
				p.Require(false, "start_time", err.Error())
			}
		}
		if end_time != nil {
			err := end_time.CheckValid()
			if err != nil {
				p.Require(false, "end_time", err.Error())
			}
		}

		if start_time != nil && end_time != nil {
			p.Require(
				start_time.AsTime().Before(end_time.AsTime()),
				"end_time",
				"must be after start_time",
			)
		}
	}
}

func validateCreateNoticeRequest(req *noticev1.CreateNoticeRequest) (bool, *connect.ErrorDetail, error) {

	p := util.Problems{}

	if req == nil {
		details, err := p.ToBadRequestViolations()
		return false, details, err
	}

	validateNoticeFields(
		&p,
		req.Content,
		req.Type,
		req.StartTime,
		req.EndTime,
	)

	details, err := p.ToBadRequestViolations()

	return len(p) == 0, details, err
}

func validateUpdateNoticeReqest(req *noticev1.UpdateNoticeRequest) (bool, *connect.ErrorDetail, error) {

	p := util.Problems{}

	if req == nil {
		details, err := p.ToBadRequestViolations()
		return false, details, err
	}

	validateNoticeFields(
		&p,
		req.Content,
		req.Type,
		req.StartTime,
		req.EndTime,
	)

	details, err := p.ToBadRequestViolations()

	return len(p) == 0, details, err
}

func (s *NoticeService) GetNoticeById(ctx context.Context, req *noticev1.GetNoticeByIdRequest) (*noticev1.GetNoticeByIdResponse, error) {
	if req.GetId() == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request")
	}

	notice, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrNotice, error) {
		return q.GetNoticeById(ctx, uuid.MustParse(req.GetId().GetId()))
	})

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	return &noticev1.GetNoticeByIdResponse{
		Notice: mapDbNoticeToProtoNotice(notice),
	}, nil
}

func (s *NoticeService) GetNotices(ctx context.Context, req *noticev1.GetNoticesRequest) (*noticev1.GetNoticesResponse, error) {
	notices, err := db.InTxV(ctx, s.pool, func(q *db.Queries) ([]*db.FrNotice, error) {
		return q.GetNotices(ctx)
	})

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	protoNotices := []*commonv1.Notice{}

	for _, notice := range notices {
		protoNotices = append(protoNotices, mapDbNoticeToProtoNotice(notice))
	}

	return &noticev1.GetNoticesResponse{
		Notices: protoNotices,
	}, nil
}

func (s *NoticeService) CreateNotice(ctx context.Context, req *noticev1.CreateNoticeRequest) (*noticev1.CreateNoticeResponse, error) {
	err := middleware.RequireRole(ctx, []string{"franklyn-admin"})

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	ok, errDetails, err := validateCreateNoticeRequest(req)

	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request").
			WithDetail(errDetails)
	}

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	newNotice, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrNotice, error) {

		dbNotice, err := mapProtoNoticeToDbNotice(&commonv1.Notice{
			Content:   req.GetContent(),
			Type:      req.GetType(),
			StartTime: req.GetStartTime(),
			EndTime:   req.GetEndTime(),
		})

		if err != nil {
			return nil, err
		}

		return q.CreateNotice(ctx, db.CreateNoticeParams{
			Type:      dbNotice.Type,
			Content:   dbNotice.Content,
			StartTime: dbNotice.StartTime,
			EndTime:   dbNotice.EndTime,
		})
	})

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	return &noticev1.CreateNoticeResponse{
		Notice: mapDbNoticeToProtoNotice(newNotice),
	}, nil
}

func (s *NoticeService) UpdateNotice(ctx context.Context, req *noticev1.UpdateNoticeRequest) (*noticev1.UpdateNoticeResponse, error) {

	err := middleware.RequireRole(ctx, []string{"franklyn-admin"})

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	ok, errDetails, err := validateUpdateNoticeReqest(req)

	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request").
			WithDetail(errDetails)
	}

	if req.GetId() == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request")
	}

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	newUpdatedNotice, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrNotice, error) {
		dbNotice, err := mapProtoNoticeToDbNotice(&commonv1.Notice{
			Content:   req.GetContent(),
			Type:      req.GetType(),
			StartTime: req.GetStartTime(),
			EndTime:   req.GetEndTime(),
		})

		if err != nil {
			return nil, err
		}

		return q.UpdateNotice(ctx, db.UpdateNoticeParams{
			ID:        uuid.MustParse(req.GetId().GetId()),
			Content:   dbNotice.Content,
			Type:      dbNotice.Type,
			StartTime: dbNotice.StartTime,
			EndTime:   dbNotice.EndTime,
		})
	})

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	return &noticev1.UpdateNoticeResponse{
		Notice: mapDbNoticeToProtoNotice(newUpdatedNotice),
	}, nil
}

func (s *NoticeService) DeleteNotice(ctx context.Context, req *noticev1.DeleteNoticeRequest) (*noticev1.DeleteNoticeResponse, error) {

	err := middleware.RequireRole(ctx, []string{"franklyn-admin"})

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	if req.GetId() == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request")
	}

	err = db.InTx(ctx, s.pool, func(q *db.Queries) error {
		return q.DeleteNotice(ctx, uuid.MustParse(req.GetId().GetId()))
	})

	if err != nil {
		return nil, wrapNoticeErr(err, s.logger)
	}

	return &noticev1.DeleteNoticeResponse{}, nil
}
