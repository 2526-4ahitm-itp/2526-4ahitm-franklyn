# Continuation: server-go websocket hub / handler cleanup

## Decided pattern
- Hub mirrors `http.Server.Shutdown`: waits for handlers via WaitGroup, returns `ctx.Err()` on timeout, no force close. `<-h.stop` stays internal. Reference: coder/coder `coderd.go` `API.Close` + `WebsocketWaitGroup`/mutex.
- Handlers are ctx-aware (ctx from server gctx) and clean up on `ctx.Done()`.

## Open
1. Registration fallthrough: if ctx is done while a message is buffered, the loop's `select` may still call `handle` for an unregistered connection.
2. Manual `c.Close` calls are scattered through the handler; a cancel during registration surfaces as 4401/4404 instead of GoingAway.
3. `handle` gets plain `ctx`, not the auth ctx; `RegisterClient` sets only `CtxWithJwtUser` (no `CtxWithUser`) and doesn't return it.
4. Question for user: a reconnecting sentinel is rejected with 4409 until the old conn's ping fails (~25s). Intended?

## Prompt to proceed with (user's own words; its "2." = Open 1, "3." = Open 2)
> so 2. and 3.
>
> 2. i originally had no return and let the next select cover it and also check gctx and have the code reused, that would be my preferred way.
>
> 3. such cases should best be handled by some general cleanup function that can be invoked anywhere and just cleans up what is to clean up and also detects if gctx is done, no manua c.Close invocations are called anymore and the handler does all, like wrapErr etc.
