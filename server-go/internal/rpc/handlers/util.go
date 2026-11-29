package handlers

import (
	"database/sql"
	"errors"
	"log/slog"

	"connectrpc.com/connect/v2"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/rpc/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/service"
)

func wrapErr(e error, log *slog.Logger) error {
	if errors.Is(e, sql.ErrNoRows) {
		return connect.NewError(connect.CodeNotFound, "not found")
	}

	if errNotFound, ok := errors.AsType[*service.ErrEntityNotFound](e); ok {
		return connect.NewError(connect.CodeNotFound, errNotFound.Error())
	}

	if errors.Is(e, middleware.ErrMissingRoles) {
		return connect.NewError(connect.CodePermissionDenied, "missing roles")
	}

	if errors.Is(e, middleware.ErrUserMismatchError) {
		return connect.NewError(connect.CodePermissionDenied, "unauthorized user")
	}

	if errors.Is(e, middleware.ErrJwtUserNotInContext) {
		log.Error("internal: jwt user not in context")
	}

	if errors.Is(e, middleware.ErrUserNotInContext) {
		log.Error("internal: user not in context")
	}

	return connect.NewError(connect.CodeInternal, "internal server error")
}
