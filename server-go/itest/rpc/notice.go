package rpc

import (
	"context"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/common/v1"
	noticev1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/notice/v1"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/notice/v1/noticev1connect"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/itest/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	aUUID = "74e25761-873a-49a5-a6ae-2274ad8c77fd"
)

var (
	noticeStartTime = timestamppb.New(time.Date(9999, time.November, 20, 8, 0, 0, 0, time.UTC))
	noticeEndTime   = timestamppb.New(time.Date(9999, time.November, 20, 9, 30, 0, 0, time.UTC))
)

func newNoticeClient(tcc *util.TestContextContainer, token string) noticev1connect.NoticeServiceClient {
	auth := func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			if info, ok := connect.CallInfoForClientContext(ctx); ok && token != "" {
				info.RequestHeader().Set("Authorization", "Bearer "+token)
			}
			return next(ctx, spec)
		}
	}

	return noticev1connect.NewNoticeServiceClient(
		connect.NewClient(connecthttp.NewTransport(http.DefaultClient, tcc.BaseURL), auth),
	)
}

func TestNotices(t *testing.T, tcc *util.TestContextContainer) {
	t.Cleanup(func() { util.TruncateAll(t, tcc) })

	t.Run("create single notice", func(t *testing.T) {

		c := newNoticeClient(tcc, tcc.KcTeacherAdminToken)

		notice := &commonv1.Notice{
			Content: "hello world, this is my notice!",
			Type:    commonv1.NoticeType_NOTICE_TYPE_SINGLE,
		}

		res, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Content: notice.Content,
			Type:    notice.Type,
		})

		assert.NoError(t, err)

		assert.Equal(t, notice.GetType(), res.GetNotice().GetType())
		assert.Equal(t, notice.GetContent(), res.GetNotice().GetContent())
		assert.NotEmpty(t, res.GetNotice().GetId().GetId())
	})

	t.Run("get single notice is equal", func(t *testing.T) {

		c := newNoticeClient(tcc, tcc.KcTeacherAdminToken)

		notice := &commonv1.Notice{
			Content: "hello world, this is my notice!",
			Type:    commonv1.NoticeType_NOTICE_TYPE_SINGLE,
		}

		res, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Content: notice.Content,
			Type:    notice.Type,
		})

		require.NoError(t, err)

		resNotice, err := c.GetNoticeById(t.Context(), &noticev1.GetNoticeByIdRequest{
			Id: res.Notice.GetId(),
		})

		assert.NoError(t, err)

		assert.Equal(t, notice.GetType(), resNotice.GetNotice().GetType())
		assert.Equal(t, notice.GetContent(), resNotice.GetNotice().GetContent())
		assert.NotEmpty(t, res.GetNotice().GetId().GetId())
	})

	t.Run("create timed notice without start/end with 2 problems", func(t *testing.T) {
		c := newNoticeClient(tcc, tcc.KcTeacherAdminToken)

		notice := &commonv1.Notice{
			Content: "hello world, this is my notice!",
			Type:    commonv1.NoticeType_NOTICE_TYPE_TIMED,
		}

		_, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Content: notice.Content,
			Type:    notice.Type,
		})

		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	})

	t.Run("create notice with invalid type fails", func(t *testing.T) {
		c := newNoticeClient(tcc, tcc.KcTeacherAdminToken)

		notice := &commonv1.Notice{
			Content: "hello world, this is my notice!",
			Type:    commonv1.NoticeType_NOTICE_TYPE_UNSPECIFIED,
		}

		_, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Content: notice.Content,
			Type:    notice.Type,
		})

		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	})

	t.Run("update a notice", func(t *testing.T) {

		c := newNoticeClient(tcc, tcc.KcTeacherAdminToken)

		notice1 := &commonv1.Notice{
			Content: "hello world, this is my notice!",
			Type:    commonv1.NoticeType_NOTICE_TYPE_SINGLE,
		}

		res, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Content: notice1.Content,
			Type:    notice1.Type,
		})

		require.NoError(t, err)

		notice2 := &commonv1.Notice{
			Id:        res.GetNotice().GetId(),
			Content:   "hello, this is the second updated notice!",
			Type:      commonv1.NoticeType_NOTICE_TYPE_TIMED,
			StartTime: noticeStartTime,
			EndTime:   noticeEndTime,
		}

		resNotice, err := c.UpdateNotice(t.Context(), &noticev1.UpdateNoticeRequest{
			Id:        notice2.GetId(),
			Type:      notice2.GetType(),
			Content:   notice2.GetContent(),
			StartTime: notice2.GetStartTime(),
			EndTime:   notice2.GetEndTime(),
		})

		assert.NoError(t, err)

		assert.Equal(t, notice2.GetContent(), resNotice.GetNotice().GetContent())
		assert.Equal(t, notice2.GetId().GetId(), resNotice.GetNotice().GetId().GetId())
		assert.Equal(t, notice2.GetStartTime().GetSeconds(),
			resNotice.GetNotice().GetStartTime().GetSeconds())
		assert.Equal(t, notice2.GetEndTime().GetSeconds(),
			resNotice.GetNotice().GetEndTime().GetSeconds())
		assert.Equal(t, notice2.GetType(), resNotice.GetNotice().GetType())
	})

	t.Run("delete notice then notice is gone", func(t *testing.T) {

		c := newNoticeClient(tcc, tcc.KcTeacherAdminToken)

		notice := &commonv1.Notice{
			Content: "hello world, this is my notice!",
			Type:    commonv1.NoticeType_NOTICE_TYPE_SINGLE,
		}

		res, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Content: notice.Content,
			Type:    notice.Type,
		})

		id := res.Notice.GetId()

		require.NoError(t, err)

		_, err = c.DeleteNotice(t.Context(), &noticev1.DeleteNoticeRequest{
			Id: id,
		})

		require.NoError(t, err)

		_, err = c.GetNoticeById(t.Context(), &noticev1.GetNoticeByIdRequest{
			Id: id,
		})

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	})

	t.Run("create multiple notices then multiple notices", func(t *testing.T) {
		util.TruncateAll(t, tcc)

		notice1 := &commonv1.Notice{
			Content: "this is the first notice",
			Type:    commonv1.NoticeType_NOTICE_TYPE_SINGLE,
		}

		notice2 := &commonv1.Notice{
			Content: "hello, this is the 2nd notice",
			Type:    commonv1.NoticeType_NOTICE_TYPE_ALERT,
		}

		notice3 := &commonv1.Notice{
			Content:   "moin, this is a third timed notice",
			Type:      commonv1.NoticeType_NOTICE_TYPE_TIMED,
			StartTime: noticeStartTime,
			EndTime:   noticeEndTime,
		}

		noticesArr := []*commonv1.Notice{
			notice1, notice2, notice3,
		}

		c := newNoticeClient(tcc, tcc.KcTeacherAdminToken)

		n1, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Type:    notice1.GetType(),
			Content: notice1.GetContent(),
		})
		require.NoError(t, err)
		notice1.Id = n1.GetNotice().GetId()

		n2, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Type:    notice2.GetType(),
			Content: notice2.GetContent(),
		})
		require.NoError(t, err)
		notice2.Id = n2.GetNotice().GetId()

		n3, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Type:      notice3.GetType(),
			Content:   notice3.GetContent(),
			StartTime: notice3.StartTime,
			EndTime:   notice3.EndTime,
		})
		require.NoError(t, err)
		notice3.Id = n3.GetNotice().GetId()

		res, err := c.GetNotices(t.Context(), &noticev1.GetNoticesRequest{})

		assert.NoError(t, err)

		assert.Len(t, res.GetNotices(), len(noticesArr))

		count := 0

		for _, e := range res.GetNotices() {
			switch e.GetId().GetId() {
			case notice1.GetId().GetId():
				count = count + 1
				assert.Equal(t, notice1.GetContent(), e.GetContent())
				assert.Equal(t, notice1.GetType(), e.GetType())
			case notice2.GetId().GetId():
				assert.Equal(t, notice2.GetContent(), e.GetContent())
				assert.Equal(t, notice2.GetType(), e.GetType())
				count = count + 1
			case notice3.GetId().GetId():
				assert.Equal(t, notice3.GetContent(), e.GetContent())
				assert.Equal(t, notice3.GetType(), e.GetType())
				assert.Equal(
					t,
					notice3.GetStartTime().GetSeconds(),
					e.GetStartTime().GetSeconds(),
				)
				assert.Equal(
					t,
					notice3.GetEndTime().GetSeconds(),
					e.GetEndTime().GetSeconds(),
				)
				count = count + 1
			}

		}

		assert.Equal(t, 3, count, "not all created notices where found in the response")
	})

	t.Run("notices are only mutable by admins", func(t *testing.T) {
		c := newNoticeClient(tcc, tcc.KcTeacherToken)

		_, err := c.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Content: "hello world",
			Type:    commonv1.NoticeType_NOTICE_TYPE_ALERT,
		})

		assert.Equal(t, connect.CodePermissionDenied,
			connect.CodeOf(err), "non admins should not be able to create notices")

		_, err = c.UpdateNotice(t.Context(), &noticev1.UpdateNoticeRequest{
			Id: &commonv1.UUID{
				Id: aUUID,
			},
			Content: "hello world",
			Type:    commonv1.NoticeType_NOTICE_TYPE_ALERT,
		})

		assert.Equal(t, connect.CodePermissionDenied,
			connect.CodeOf(err), "non admins should not be able to update notices")

		_, err = c.DeleteNotice(t.Context(), &noticev1.DeleteNoticeRequest{
			Id: &commonv1.UUID{
				Id: aUUID,
			},
		})

		assert.Equal(t, connect.CodePermissionDenied,
			connect.CodeOf(err), "non admins should not be able to delete notices")
	})

	t.Run("notices can be read by non admins", func(t *testing.T) {

		cAdmin := newNoticeClient(tcc, tcc.KcTeacherAdminToken)

		res, err := cAdmin.CreateNotice(t.Context(), &noticev1.CreateNoticeRequest{
			Type:    commonv1.NoticeType_NOTICE_TYPE_ALERT,
			Content: "this is a notice everybody should be able to read",
		})

		require.NoError(t, err)

		cNonAdmin := newNoticeClient(tcc, tcc.KcTeacherToken)

		_, err = cNonAdmin.GetNotices(t.Context(), &noticev1.GetNoticesRequest{})

		assert.NoError(t, err, "everybody should be able to read notices")

		_, err = cNonAdmin.GetNoticeById(t.Context(), &noticev1.GetNoticeByIdRequest{
			Id: res.GetNotice().GetId(),
		})

		assert.NoError(t, err, "everybody should be able to read notices by id")
	})
}
