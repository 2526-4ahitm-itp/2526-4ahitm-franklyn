package service

import (
	"context"
	"time"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	"github.com/google/uuid"
)

func UpsertExamSession(ctx context.Context, q *db.Queries, studentId *uuid.UUID, examId *uuid.UUID, t *time.Time) (*db.FrExamSession, error) {
	examSession, err := q.UpsertExamSession(ctx, db.UpsertExamSessionParams{
		StudentID: *studentId,
		ExamID:    *examId,
		JoinedAt:  *t,
	})

	return examSession, err
}
