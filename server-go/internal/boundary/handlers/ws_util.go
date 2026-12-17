package handlers

import (
	"context"

	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/common/v1"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
	"github.com/google/uuid"
)

func CollectAndBroadcastSentinelSessions(ctx context.Context, examId uuid.UUID) {
	// notify all listening proctors
	Hub.lock.RLock()
	var sessions []*wsv1.Session

	for _, s := range Hub.examSentinels[examId] {
		user, err := mapDbUserToProtoUser(s.user)
		if err != nil {
			continue
		}
		sessions = append(sessions, &wsv1.Session{
			SessionId: &commonv1.UUID{Id: s.sessionId.String()},
			User:      user,
		})
	}

	for e := range Hub.examProctors[examId] {
		go func() {
			select {
			case e.ch <- &UpdateSessionsMsg{sessions}:
			case <-ctx.Done():
			}
		}()
	}
	Hub.lock.RUnlock()
}
