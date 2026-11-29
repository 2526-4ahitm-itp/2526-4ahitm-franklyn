package rpc

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/common/v1"
	examv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/exam/v1"
	userv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/user/v1"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/user/v1/userv1connect"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/itest/util"
	"github.com/stretchr/testify/assert"
)

func newUserClient(tcc *util.TestContextContainer, token string) userv1connect.UserServiceClient {
	auth := func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			if info, ok := connect.CallInfoForClientContext(ctx); ok && token != "" {
				info.RequestHeader().Set("Authorization", "Bearer "+token)
			}
			return next(ctx, spec)
		}
	}

	return userv1connect.NewUserServiceClient(
		connect.NewClient(connecthttp.NewTransport(http.DefaultClient, tcc.BaseURL), auth),
	)
}

func TestAuth(t *testing.T, tcc *util.TestContextContainer) {
	t.Cleanup(func() { util.TruncateAll(t, tcc) })

	cases := []struct {
		name     string
		token    string
		username string
		role     commonv1.UserType
	}{
		{"student", tcc.KcStudentToken, "it123456",
			commonv1.UserType_USER_TYPE_STUDENT},
		{"teacher", tcc.KcTeacherToken, "e.musterfrau",
			commonv1.UserType_USER_TYPE_TEACHER},
		{"student admin", tcc.KcStudentAdminToken, "if123456",
			commonv1.UserType_USER_TYPE_STUDENT},
		{"teacher admin", tcc.KcTeacherAdminToken, "l.born",
			commonv1.UserType_USER_TYPE_TEACHER},
	}

	for _, c := range cases {
		t.Run(c.name+" token authenticates", func(t *testing.T) {

			client := newUserClient(tcc, c.token)

			res, err := client.GetMe(t.Context(), &userv1.GetMeRequest{})

			assert.NoError(t, err)

			assert.Equal(t, c.username, res.GetUser().GetPreferredUsername())
			assert.Equal(t, c.role, res.GetUser().GetType())
			assert.NotEmpty(t, res.GetUser().GetId())
		})
	}

	t.Run("student token on a teacher only endpoint is forbidden", func(t *testing.T) {

		client := newExamClient(tcc, tcc.KcStudentToken)

		_, err := client.FindMyExams(t.Context(), &examv1.FindMyExamsRequest{})

		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	})

	t.Run("no token is rejected", func(t *testing.T) {

		client := newUserClient(tcc, "")

		_, err := client.GetMe(t.Context(), &userv1.GetMeRequest{})

		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	})
}
