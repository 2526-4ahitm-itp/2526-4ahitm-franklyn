package handlers

import (
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/common/v1"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
	"github.com/google/uuid"
)

func BuildSentinelSessions(examId *uuid.UUID) []*wsv1.Session {
	var sessions []*wsv1.Session

	for _, s := range Hub.examSentinels[*examId] {
		user, err := mapDbUserToProtoUser(s.user)
		if err != nil {
			continue
		}
		sessions = append(sessions, &wsv1.Session{
			SessionId: &commonv1.UUID{Id: s.sessionId.String()},
			User:      user,
		})
	}
	return sessions
}
