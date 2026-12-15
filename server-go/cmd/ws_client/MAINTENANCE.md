# ws_client: maintenance

## Headless mode (scripts, agents)

`-role sentinel|proctor` skips the TUI: it connects, sends stdin lines, prints stdout lines.

```sh
cd server-go/cmd/ws_client
printf '%s\n' '{"register":{"jwt":"$JWT","pin":1234}}' '!sleep 1s' \
  | go run . -role sentinel -as student
```

Input, one per line:
- protojson of the role's client->server envelope (`SentinelToServer` / `ProctorToServer`), sent as one binary frame
- `$JWT` is replaced with the token of `-as <dev user>` (`teacher`, `student`, `franklyn-admin`)
- `!sleep <go duration>`, `!close` (close frame), `!drop` (no close frame), `!freeze` (stop answering pings)
- blank lines and `# comments` are ignored

Output, one per line, prefix + text:
- `->` sent message, `<-` received message (compact protojson, jwt cut to 20 chars)
- `--` connect/disconnect/status, `!!` local error

After stdin ends it keeps reading for `-wait` (default 2s), then closes. Exits early if the server disconnects.
Exit code 1 only if the token fetch or dial fails.
Code: `headless.go`. Reuses `roles` (envelopes via `incoming`/`outgoing`) and `tokens` from `main.go`.

## TUI

Interactive dev/test TUI for the server websocket (`/api/ws/sentinel`, `/api/ws/proctor`).
Pick a role, connect, then build client->server messages field by field and send them.
Server messages are decoded with protojson and printed above the prompt.
It sends one binary protobuf per frame.

- Run: `cd server-go/cmd/ws_client && go run . -url ws://localhost:8080 -kc http://localhost:7070/realms/franklyn`
- `Register as` gets the jwt from the dev realm (`server-go/docker/keycloak/franklyn-realm.json`)
  via the password grant, with the role's client id (`sentinel`, `proctor`).
  Its user list (`devUsers`) must match the realm's users and passwords.
- Nested Go module (own `go.mod`), so its UI deps stay out of the server module.
  It imports the generated types from `server-go/proto` via `replace => ../..`.
- Libraries: `charm.land/huh/v2` forms embedded in `charm.land/bubbletea/v2`
  (pattern: huh `examples/bubbletea`), `charm.land/lipgloss/v2` (colors), `github.com/coder/websocket`, `protojson`.

## How to maintain

1. `git diff <synced-at> -- protobuf/franklyn/ws/v1/messages.proto`
2. For each changed client->server oneof case: add/fix its `builder` in `main.go`
   and its row below. Server->client messages need no code, because they are decoded generically.
   A builder exists only once it is an entry in its role's `builders` list in `roles`.
   Field/build funcs alone still compile (Go allows unused funcs), so a passing build proves nothing.
3. Check that every `done` row below has an entry in `roles`: `grep -n '^\t\t\t{"' main.go` lists them.
4. Update `synced-at` to the commit you synced against.

## Rules for this file

- It is maintenance state, not a journal. Do not log decisions, history, or reasoning.
- Hard limit: 100 lines of written prose. The state tables below do not count towards it.
- If something does not help the next person sync the client with the proto, leave it out.
- UI text: this is a dev tool. Use short, direct labels, with no explanations in brackets.
  If a label needs an explanation it is a bad label, use a better one.

## State

synced-at: `10cc031`

Client -> server (each case needs a builder):

| envelope         | case                     | builder | fields                              |
|------------------|--------------------------|---------|-------------------------------------|
| SentinelToServer | register                 | done    | jwt, pin                            |
| SentinelToServer | register                 | done    | user, pin (Register as)             |
| SentinelToServer | error                    | done    | code, message                       |
| SentinelToServer | thumbnail                | done    | session_id, index, create_at, data  |
| ProctorToServer  | register                 | done    | jwt, pin                            |
| ProctorToServer  | register                 | done    | user, pin (Register as)             |
| ProctorToServer  | error                    | done    | code, message                       |
| ProctorToServer  | subscribe_to_session     | done    | session_id (Subscribe)              |
| ProctorToServer  | unsubscribe_from_session | done    | session_id (Unsubscribe)            |

Thumbnail: `create_at` is RFC3339, empty = now; `data` is the typed text as bytes.

Server -> client (generic decode, no code needed):

| envelope         | cases                                                    |
|------------------|----------------------------------------------------------|
| ServerToSentinel | error, register_approve_sentinel                         |
| ServerToProctor  | error, register_approve_proctor, update_sessions, thumbnail |
