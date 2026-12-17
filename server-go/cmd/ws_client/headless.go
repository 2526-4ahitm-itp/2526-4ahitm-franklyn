package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Headless mode: line-based stdin/stdout for scripts and agents. See MAINTENANCE.md.

var (
	outMu sync.Mutex
	// compact keeps every printed message on one line.
	compact = protojson.MarshalOptions{Multiline: false}
)

func emit(prefix, text string) {
	outMu.Lock()
	defer outMu.Unlock()
	fmt.Println(prefix + " " + text)
}

func emitMsg(prefix string, msg proto.Message) {
	msg = proto.Clone(msg)
	shortenJWT(msg.ProtoReflect())
	b, err := compact.Marshal(msg)
	if err != nil {
		emit("!!", "marshal: "+err.Error())
		return
	}
	emit(prefix, string(b))
}

func runHeadless(r *role, baseURL string, tok *tokens, as string, wait time.Duration) int {
	jwt := ""
	if as != "" {
		var err error
		if jwt, err = tok.get(r.client, as); err != nil {
			emit("!!", err.Error())
			return 1
		}
	}

	var frozen atomic.Bool
	url := baseURL + r.path
	conn, resp, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{
		OnPingReceived: func(context.Context, []byte) bool { return !frozen.Load() },
	})
	if err != nil {
		emit("!!", fmt.Sprintf("dial %s: %v", url, err))
		return 1
	}
	conn.SetReadLimit(-1)
	emit("--", fmt.Sprintf("connected %s (%s)", url, resp.Status))

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			typ, data, err := conn.Read(context.Background())
			if err != nil {
				emit("--", describeDisconnect(err))
				return
			}
			if typ != websocket.MessageBinary {
				emit("<-", "[non-binary frame] "+string(data))
				continue
			}
			msg := r.incoming()
			if err := proto.Unmarshal(data, msg); err != nil {
				emit("!!", fmt.Sprintf("undecodable %d bytes: %v", len(data), err))
				continue
			}
			emitMsg("<-", msg)
		}
	}()

	lines := make(chan string)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(os.Stdin)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()

read:
	for {
		var line string
		select {
		case <-done:
			return 0
		case l, ok := <-lines:
			if !ok {
				break read
			}
			line = strings.TrimSpace(l)
		}
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "!sleep "):
			d, err := time.ParseDuration(strings.TrimSpace(strings.TrimPrefix(line, "!sleep ")))
			if err != nil {
				emit("!!", "sleep: "+err.Error())
				continue
			}
			select {
			case <-time.After(d):
			case <-done:
				return 0
			}
			continue
		case line == "!close":
			_ = conn.Close(websocket.StatusNormalClosure, "")
			<-done
			return 0
		case line == "!drop":
			_ = conn.CloseNow()
			<-done
			return 0
		case line == "!freeze":
			frozen.Store(true)
			emit("--", "frozen")
			continue
		case strings.HasPrefix(line, "!"):
			emit("!!", "unknown command: "+line)
			continue
		}

		msg := r.outgoing()
		if err := protojson.Unmarshal([]byte(strings.ReplaceAll(line, "$JWT", jwt)), msg); err != nil {
			emit("!!", "parse: "+err.Error())
			continue
		}
		data, err := proto.Marshal(msg)
		if err != nil {
			emit("!!", "marshal: "+err.Error())
			continue
		}
		emitMsg("->", msg)
		if err := conn.Write(context.Background(), websocket.MessageBinary, data); err != nil {
			emit("!!", "send: "+err.Error())
		}
	}

	// stdin ended: collect replies for a while, then close.
	select {
	case <-done:
		return 0
	case <-time.After(wait):
	}
	if frozen.Load() {
		_ = conn.CloseNow()
	} else {
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}
	<-done
	return 0
}
