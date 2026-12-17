// Command ws_client is an interactive dev/test client for the server's websocket endpoints.
// See MAINTENANCE.md next to this file.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/common/v1"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
)

// ---------------------------------------------------------------------------
// Message builders: one per client->server message. Keep in sync with MAINTENANCE.md.
// ---------------------------------------------------------------------------

// vals holds the raw string inputs of a builder form, keyed by field name.
type vals map[string]*string

func (v vals) str(k string) string { return *v[k] }

func (v vals) int32(k string) int32 {
	n, _ := strconv.ParseInt(*v[k], 10, 32) // already validated by validInt32
	return int32(n)
}

type builder struct {
	name   string
	fields func(v vals) []huh.Field
	build  func(v vals) proto.Message
	token  bool // fields set "user": fetch its token into "jwt" before build
}

func validInt32(s string) error {
	if s == "" {
		return nil
	}
	_, err := strconv.ParseInt(s, 10, 32)
	return err
}

func input(v vals, key string, validate func(string) error) *huh.Input {
	s := ""
	v[key] = &s
	in := huh.NewInput().Title(key).Value(&s)
	if validate != nil {
		in = in.Validate(validate)
	}
	return in
}

func registerFields(v vals) []huh.Field {
	return []huh.Field{input(v, "jwt", nil), input(v, "pin", validInt32)}
}

func buildRegister(v vals) *wsv1.Register {
	return &wsv1.Register{Jwt: v.str("jwt"), Pin: v.int32("pin")}
}

// devUsers are the users of the dev realm (server-go/docker/keycloak/franklyn-realm.json).
var devUsers = []struct{ name, password string }{
	{"teacher", "teacher"},
	{"student", "student"},
	{"franklyn-admin", "admin"},
}

func registerAsFields(v vals) []huh.Field {
	user, jwt := devUsers[0].name, ""
	v["user"], v["jwt"] = &user, &jwt
	opts := make([]huh.Option[string], len(devUsers))
	for i, u := range devUsers {
		opts[i] = huh.NewOption(u.name, u.name)
	}
	return []huh.Field{
		huh.NewSelect[string]().Title("user").Options(opts...).Value(&user),
		input(v, "pin", validInt32),
	}
}

// tokens fetches access tokens from the dev realm with the password grant and caches them.
type tokens struct {
	realmURL string
	mu       sync.Mutex
	cache    map[string]cachedToken // key: client + "/" + user
}

type cachedToken struct {
	jwt string
	exp time.Time
}

func (t *tokens) get(client, user string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := client + "/" + user
	if c, ok := t.cache[key]; ok && time.Now().Before(c.exp) {
		return c.jwt, nil
	}
	password := ""
	for _, u := range devUsers {
		if u.name == user {
			password = u.password
		}
	}
	hc := http.Client{Timeout: 10 * time.Second}
	resp, err := hc.PostForm(t.realmURL+"/protocol/openid-connect/token", url.Values{
		"client_id":  {client},
		"grant_type": {"password"},
		"username":   {user},
		"password":   {password},
	})
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("token response %s: %w", resp.Status, err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token response %s: %s %s", resp.Status, body.Error, body.Description)
	}
	exp := time.Now().Add(time.Duration(body.ExpiresIn)*time.Second - 30*time.Second)
	t.cache[key] = cachedToken{body.AccessToken, exp}
	return body.AccessToken, nil
}

func errorFields(v vals) []huh.Field {
	return []huh.Field{input(v, "code", validInt32), input(v, "message", nil)}
}

func buildError(v vals) *wsv1.Error {
	return &wsv1.Error{Code: v.int32("code"), Message: v.str("message")}
}

func validTime(s string) error {
	if s == "" {
		return nil
	}
	_, err := time.Parse(time.RFC3339, s)
	return err
}

func uuid(s string) *commonv1.UUID { return &commonv1.UUID{Id: s} }

func thumbnailFields(v vals) []huh.Field {
	return []huh.Field{
		input(v, "session_id", nil),
		input(v, "index", validInt32),
		input(v, "create_at", validTime).Placeholder("now"),
		input(v, "data", nil),
	}
}

func buildThumbnail(v vals) *wsv1.Thumbnail {
	at := time.Now()
	if s := v.str("create_at"); s != "" {
		at, _ = time.Parse(time.RFC3339, s) // already validated by validTime
	}
	return &wsv1.Thumbnail{
		SessionId: uuid(v.str("session_id")),
		Index:     v.int32("index"),
		CreateAt:  timestamppb.New(at),
		Data:      []byte(v.str("data")),
	}
}

func sessionIDFields(v vals) []huh.Field {
	return []huh.Field{input(v, "session_id", nil)}
}

// role describes one endpoint: what the client may send and what the server sends back.
type role struct {
	name     string
	path     string
	client   string // keycloak client id
	incoming func() proto.Message
	outgoing func() proto.Message
	builders []builder
}

var roles = []role{
	{
		name:     "Sentinel",
		path:     "/api/ws/sentinel",
		client:   "sentinel",
		incoming: func() proto.Message { return &wsv1.ServerToSentinel{} },
		outgoing: func() proto.Message { return &wsv1.SentinelToServer{} },
		builders: []builder{
			{"Register", registerFields, func(v vals) proto.Message {
				return &wsv1.SentinelToServer{PayloadOneof: &wsv1.SentinelToServer_Register{Register: buildRegister(v)}}
			}, false},
			{"Register as", registerAsFields, func(v vals) proto.Message {
				return &wsv1.SentinelToServer{PayloadOneof: &wsv1.SentinelToServer_Register{Register: buildRegister(v)}}
			}, true},
			{"Error", errorFields, func(v vals) proto.Message {
				return &wsv1.SentinelToServer{PayloadOneof: &wsv1.SentinelToServer_Error{Error: buildError(v)}}
			}, false},
			{"Thumbnail", thumbnailFields, func(v vals) proto.Message {
				return &wsv1.SentinelToServer{PayloadOneof: &wsv1.SentinelToServer_Thumbnail{Thumbnail: buildThumbnail(v)}}
			}, false},
		},
	},
	{
		name:     "Proctor",
		path:     "/api/ws/proctor",
		client:   "proctor",
		incoming: func() proto.Message { return &wsv1.ServerToProctor{} },
		outgoing: func() proto.Message { return &wsv1.ProctorToServer{} },
		builders: []builder{
			{"Register", registerFields, func(v vals) proto.Message {
				return &wsv1.ProctorToServer{PayloadOneof: &wsv1.ProctorToServer_Register{Register: buildRegister(v)}}
			}, false},
			{"Register as", registerAsFields, func(v vals) proto.Message {
				return &wsv1.ProctorToServer{PayloadOneof: &wsv1.ProctorToServer_Register{Register: buildRegister(v)}}
			}, true},
			{"Error", errorFields, func(v vals) proto.Message {
				return &wsv1.ProctorToServer{PayloadOneof: &wsv1.ProctorToServer_Error{Error: buildError(v)}}
			}, false},
			{"Subscribe", sessionIDFields, func(v vals) proto.Message {
				return &wsv1.ProctorToServer{PayloadOneof: &wsv1.ProctorToServer_SubscribeToSession{
					SubscribeToSession: &wsv1.SubscribeToSession{SessionId: uuid(v.str("session_id"))}}}
			}, false},
			{"Unsubscribe", sessionIDFields, func(v vals) proto.Message {
				return &wsv1.ProctorToServer{PayloadOneof: &wsv1.ProctorToServer_UnsubscribeFromSession{
					UnsubscribeFromSession: &wsv1.UnsubscribeFromSession{SessionId: uuid(v.str("session_id"))}}}
			}, false},
		},
	},
}

// ---------------------------------------------------------------------------
// TUI: a Bubble Tea model that runs one huh form at a time
// (pattern from huh's examples/bubbletea). Server messages are printed above
// the form with Program.Println.
// ---------------------------------------------------------------------------

// Soft 256-color tones for printed traffic.
var (
	inStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("110")) // soft blue: server -> client
	outStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("151")) // soft green: client -> server
	errStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("174")) // soft red: error messages, failures, disconnect
	ctlStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("244")) // grey: control frames
)

// format renders msg as JSON for display, with every "jwt" field cut to its first 20 chars.
func format(msg proto.Message) string {
	msg = proto.Clone(msg)
	shortenJWT(msg.ProtoReflect())
	return protojson.Format(msg)
}

func shortenJWT(m protoreflect.Message) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsList() || fd.IsMap():
		case fd.Message() != nil:
			shortenJWT(v.Message())
		case fd.Name() == "jwt" && fd.Kind() == protoreflect.StringKind && len(v.String()) > 20:
			m.Set(fd, protoreflect.ValueOfString(v.String()[:20]+"..."))
		}
		return true
	})
}

// describeDisconnect classifies why the connection ended.
func describeDisconnect(err error) string {
	var ce websocket.CloseError
	switch {
	case errors.As(err, &ce):
		return fmt.Sprintf("Closed by server: %d %s %q", ce.Code, ce.Code, ce.Reason)
	case errors.Is(err, io.EOF):
		return "Dropped by server: TCP closed without close frame"
	case errors.Is(err, syscall.ECONNRESET):
		return "Reset by server: TCP RST"
	case errors.Is(err, net.ErrClosed):
		return "Closed locally"
	}
	return "Disconnected: " + err.Error()
}

// styleFor returns errStyle if any oneof of msg is set to a field named "error", else def.
func styleFor(msg proto.Message, def lipgloss.Style) lipgloss.Style {
	m := msg.ProtoReflect()
	oneofs := m.Descriptor().Oneofs()
	for i := 0; i < oneofs.Len(); i++ {
		if fd := m.WhichOneof(oneofs.Get(i)); fd != nil && fd.Name() == "error" {
			return errStyle
		}
	}
	return def
}

type (
	connectedMsg struct {
		conn   *websocket.Conn
		status string
	}
	disconnectedMsg struct{ err error }
	builtMsg        struct{ msg proto.Message }
	buildFailedMsg  struct{ err error }
)

type model struct {
	baseURL string
	prog    *tea.Program
	tokens  *tokens

	form    *huh.Form
	onDone  func() tea.Cmd // runs when form completes
	onAbort func() tea.Cmd // runs when huh aborts the form
	status  string         // shown when no form is active

	role   *role
	conn   *websocket.Conn
	frozen atomic.Bool // Freeze: keep socket open, withhold pongs
	quiet  atomic.Bool // ctrl+l: hide ping lines
}

// onPing is called synchronously by the websocket read loop; returning false withholds the pong.
func (m *model) onPing(_ context.Context, _ []byte) bool {
	frozen := m.frozen.Load()
	if m.quiet.Load() {
		return !frozen
	}
	line := "<- ping"
	if frozen {
		line += ", no pong"
	}
	go m.prog.Println(ctlStyle.Render(line))
	return !frozen
}

func (m *model) show(f *huh.Form, onDone, onAbort func() tea.Cmd) tea.Cmd {
	m.form, m.onDone, m.onAbort = f.WithShowHelp(true), onDone, onAbort
	return m.form.Init()
}

func (m *model) Init() tea.Cmd { return m.askRole() }

func (m *model) askRole() tea.Cmd {
	var idx int
	opts := make([]huh.Option[int], len(roles))
	for i, r := range roles {
		opts[i] = huh.NewOption(r.name, i)
	}
	f := huh.NewForm(huh.NewGroup(huh.NewSelect[int]().Title("Connect as").Options(opts...).Value(&idx)))
	return m.show(f, func() tea.Cmd {
		m.role = &roles[idx]
		m.form, m.status = nil, "connecting to "+m.baseURL+m.role.path+" ..."
		return m.dial()
	}, func() tea.Cmd { return tea.Quit })
}

func (m *model) dial() tea.Cmd {
	url := m.baseURL + m.role.path
	return func() tea.Msg {
		conn, resp, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{OnPingReceived: m.onPing})
		if err != nil {
			return disconnectedMsg{fmt.Errorf("dial %s: %w", url, err)}
		}
		conn.SetReadLimit(-1)
		return connectedMsg{conn, fmt.Sprintf("%s (%s)", url, resp.Status)}
	}
}

func (m *model) readLoop() {
	for {
		typ, data, err := m.conn.Read(context.Background())
		if err != nil {
			m.prog.Send(disconnectedMsg{err})
			return
		}
		if typ != websocket.MessageBinary {
			m.prog.Println(inStyle.Render("<- [non-binary frame] " + string(data)))
			continue
		}
		msg := m.role.incoming()
		if err := proto.Unmarshal(data, msg); err != nil {
			m.prog.Println(errStyle.Render(fmt.Sprintf("<- [undecodable %d bytes] %v", len(data), err)))
			continue
		}
		m.prog.Println(styleFor(msg, inStyle).Render("<- " + format(msg)))
	}
}

func (m *model) askAction() tea.Cmd {
	var action string
	f := huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Action").
		Options(
			huh.NewOption("Send", "send"),
			huh.NewOption("Close", "close"),
			huh.NewOption("Drop", "drop"),
			huh.NewOption("Freeze", "freeze"),
		).Value(&action)))
	return m.show(f, func() tea.Cmd {
		switch action {
		case "close":
			_ = m.conn.Close(websocket.StatusNormalClosure, "")
			return tea.Quit
		case "drop":
			_ = m.conn.CloseNow()
			return tea.Quit
		case "freeze":
			m.frozen.Store(true)
			m.form, m.status = nil, "frozen, ctrl+c to drop"
			return nil
		}
		return m.askMessage()
	}, m.askAction)
}

func (m *model) askMessage() tea.Cmd {
	var idx int
	opts := make([]huh.Option[int], len(m.role.builders))
	for i, b := range m.role.builders {
		opts[i] = huh.NewOption(b.name, i)
	}
	f := huh.NewForm(huh.NewGroup(huh.NewSelect[int]().Title("Send message").Options(opts...).Value(&idx)))
	return m.show(f, func() tea.Cmd { return m.buildMessage(m.role.builders[idx]) }, m.askAction)
}

func (m *model) buildMessage(b builder) tea.Cmd {
	v := vals{}
	fields := b.fields(v)
	f := huh.NewForm(huh.NewGroup(fields...).Title("Build message " + b.name))
	return m.show(f, func() tea.Cmd {
		if !b.token {
			return m.confirm(b.build(v))
		}
		// Network call: run it in a Cmd, not in Update.
		m.status = "fetching token for " + v.str("user") + " ..."
		client, user := m.role.client, v.str("user")
		return func() tea.Msg {
			jwt, err := m.tokens.get(client, user)
			if err != nil {
				return buildFailedMsg{err}
			}
			*v["jwt"] = jwt
			return builtMsg{b.build(v)}
		}
	}, m.askAction)
}

func (m *model) confirm(msg proto.Message) tea.Cmd {
	send := true
	f := huh.NewForm(huh.NewGroup(
		huh.NewNote().Title("Send message").Description(format(msg)),
		huh.NewConfirm().Affirmative("Yes").Negative("No").Value(&send),
	))
	return m.show(f, func() tea.Cmd {
		if !send {
			return m.askAction()
		}
		// Runs in a Cmd goroutine: print the outgoing message *before* writing it, so
		// it always appears above the server's reply (Println blocks until it is queued,
		// so it must not be called from Update itself).
		write := func() tea.Msg {
			data, err := proto.Marshal(msg)
			if err != nil {
				m.prog.Println(errStyle.Render("!! marshal failed: " + err.Error()))
				return nil
			}
			m.prog.Println(styleFor(msg, outStyle).Render("-> " + format(msg)))
			if err := m.conn.Write(context.Background(), websocket.MessageBinary, data); err != nil {
				m.prog.Println(errStyle.Render("!! send failed: " + err.Error()))
			}
			return nil
		}
		return tea.Sequence(write, m.askAction())
	}, m.askAction)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		// ctrl+c exits from anywhere (huh examples/bubbletea convention). Intercepted
		// before the form, otherwise huh would only abort the current form.
		if msg.String() == "ctrl+c" {
			switch {
			case m.conn == nil:
			case m.frozen.Load():
				_ = m.conn.CloseNow()
			default:
				_ = m.conn.Close(websocket.StatusNormalClosure, "")
			}
			return m, tea.Interrupt
		}
		if msg.String() == "ctrl+l" {
			m.quiet.Store(!m.quiet.Load())
			return m, nil
		}
	case connectedMsg:
		m.conn = msg.conn
		go m.readLoop()
		return m, tea.Sequence(tea.Println("Connected: "+msg.status), m.askAction())
	case builtMsg:
		return m, m.confirm(msg.msg)
	case buildFailedMsg:
		return m, tea.Sequence(tea.Println(errStyle.Render("!! "+msg.err.Error())), m.askAction())
	case disconnectedMsg:
		m.form = nil
		m.status = ""
		return m, tea.Sequence(tea.Println(errStyle.Render(describeDisconnect(msg.err))), tea.Quit)
	}

	if m.form == nil {
		return m, nil
	}
	form, cmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}
	switch m.form.State {
	case huh.StateCompleted:
		m.form = nil
		return m, tea.Batch(cmd, m.onDone())
	case huh.StateAborted:
		m.form = nil
		return m, tea.Batch(cmd, m.onAbort())
	}
	return m, cmd
}

func (m *model) View() tea.View {
	body := m.status
	if m.form != nil {
		body = m.form.View()
	}
	pings := "shown"
	if m.quiet.Load() {
		pings = "hidden"
	}
	return tea.NewView(body + "\n" + ctlStyle.Render("ctrl+l pings: "+pings))
}

func main() {
	baseURL := flag.String("url", "ws://localhost:8080", "server base url (ws:// or wss://)")
	realmURL := flag.String("kc", "http://localhost:7070/realms/franklyn", "keycloak realm url for Register as")
	roleName := flag.String("role", "", "sentinel or proctor: run headless, reading stdin lines (see MAINTENANCE.md)")
	as := flag.String("as", "", "headless: dev user whose token replaces $JWT in input lines")
	wait := flag.Duration("wait", 2*time.Second, "headless: how long to keep reading after stdin ends")
	flag.Parse()

	tok := &tokens{realmURL: *realmURL, cache: map[string]cachedToken{}}
	if *roleName != "" {
		for i := range roles {
			if strings.EqualFold(roles[i].name, *roleName) {
				os.Exit(runHeadless(&roles[i], *baseURL, tok, *as, *wait))
			}
		}
		fmt.Fprintln(os.Stderr, "unknown role:", *roleName)
		os.Exit(2)
	}

	m := &model{baseURL: *baseURL, tokens: tok}
	m.quiet.Store(true)
	m.prog = tea.NewProgram(m)
	if _, err := m.prog.Run(); err != nil && !errors.Is(err, tea.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
