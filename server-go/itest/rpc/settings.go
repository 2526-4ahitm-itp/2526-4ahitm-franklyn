package rpc

//
// import (
// 	"context"
// 	"net/http"
//
// 	"connectrpc.com/connect/v2"
// 	"connectrpc.com/connect/v2/connecthttp"
// 	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/settings/v1/settingsv1connect"
// 	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/itest/util"
// )
//
// // newExamClient builds an ExamService client against the running test
// // server that sends token as a bearer token. An empty token sends no
// // Authorization header at all.
// func newSettingsClient(tcc *util.TestContextContainer, token string) settingsv1connect.SettingsServiceClient {
// 	auth := func(next connect.ClientFunc) connect.ClientFunc {
// 		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
// 			if info, ok := connect.CallInfoForClientContext(ctx); ok && token != "" {
// 				info.RequestHeader().Set("Authorization", "Bearer "+token)
// 			}
// 			return next(ctx, spec)
// 		}
// 	}
//
// 	return settingsv1connect.NewSettingsServiceClient(
// 		connect.NewClient(connecthttp.NewTransport(http.DefaultClient, tcc.BaseURL), auth),
// 	)
// }
