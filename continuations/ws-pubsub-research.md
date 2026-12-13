# WS pub/sub research (saved chat, 2026-12-12)

## Prompt

look at the existing ws hub, i now want to make a small system where a client can subscribe to other clients directly or in a more structured way is fine too.

The goal is that hub only arranges the state and sending messages etc. works completely without the hub as it only wires up. now is the question how i should design the system where sentinels and proctors communicate, proctors and sentinels fan out themselves etc. and subs go probably through channels, the concept that only the sender closes the channel is important so sentinel shouldn't send proctor a channel where proctor sends its commands on. this would issue a panic. I could also see the hub managing subscriptions and instead of setting up the maps so you can fastly go trhough all the clients that there is a submap per client which is permission gated by the hub? I also have heard of the concept of one shot channels where you send a channel on a channel and use a foreign channel only once so there is no complexity for you to possibly send on a closed channel.

So as you can read i have a rough concept of the details but no concept at all of the flow etc. I alreay fixed the hub and want to do pub sub next. it is important that data does not go through the hub and fanouts are done by the clients or separate go routines. throttling is for later but i do not want to exclude it completely.

My existing pattern follows the Hub of mattermost and the handler style of coder/coder. i recreated the http server like handling where the server itself is context agnostic but my own written handlers use ctx.

research for either those two projects or other reputable projects using go with such a pub sub hub pattern and very very briefly introduce me to those and which pattern fits me best with pros and cons.

rather than giving me code just link the source code directly either on github or other sources.
research heavily and form your response very very briefly.

## Answer

**Use coder's pubsub pattern** (what your handlers already copy). The registry is a map behind a mutex and does nothing but subscribe and unsubscribe. The publisher's own goroutine does the fan-out, and each subscriber owns its own bounded queue. Your hub becomes the permission gate on `Subscribe`.

| Project | How fan-out works | Pros | Cons |
|---|---|---|---|
| **Mattermost** [`Hub.Start`](https://github.com/mattermost/mattermost/blob/c3461452f080f08429f95ffe4347d9c518747f4b/server/channels/app/platform/web_hub.go#L877) | The hub goroutine reads `broadcast` and writes into every `conn.send` itself | Your current model; no locks | All data goes through the hub, which is what you want to avoid |
| **coder pubsub** [`MemoryPubsub`](https://github.com/coder/coder/blob/e4dcd234dafb5e9b1e93648be68798b22e340b43/coderd/database/pubsub/pubsub_memory.go#L30-L86), [`MsgQueue`](https://github.com/coder/coder/blob/e4dcd234dafb5e9b1e93648be68798b22e340b43/coderd/database/pubsub/pubsub.go#L70-L196) | `map[event]map[id]listener` under an RWMutex. `Subscribe` returns `cancel()`. The publisher runs the fan-out. Each subscriber's `MsgQueue` is a 2048-slot ring buffer that drops instead of blocking and reports it as `ErrDroppedMessages` | The hub only wires things up; no channel changes hands, so nobody can send on a closed one; drop-on-full is your later throttling hook; the same interface runs on Postgres LISTEN/NOTIFY | No permission concept, so you add it in `Subscribe`; the in-memory `Publish` waits for every listener (the PG version uses `MsgQueue`) |
| **coder tailnet** [`coordinator`](https://github.com/coder/coder/blob/e4dcd234dafb5e9b1e93648be68798b22e340b43/tailnet/coordinator.go#L144-L204), [auth](https://github.com/coder/coder/blob/e4dcd234dafb5e9b1e93648be68798b22e340b43/tailnet/coordinator.go#L263) | Peers open permission-checked "tunnels" to other peers. `Coordinate` returns `(chan<- req, <-chan resp)`, and the core alone [closes `resps`](https://github.com/coder/coder/blob/e4dcd234dafb5e9b1e93648be68798b22e340b43/tailnet/coordinator.go#L510-L532) | Closest to "a client subscribes to a client, gated by the hub"; shows the sender-closes rule done properly | Updates go through the core under a single mutex |
| **Centrifuge** [`subShard`](https://github.com/centrifugal/centrifuge/blob/c4babad6877fe51aed514c1e5ee238e1bedb8967/hub.go#L818), [`broadcastPublication`](https://github.com/centrifugal/centrifuge/blob/c4babad6877fe51aed514c1e5ee238e1bedb8967/hub.go#L1238-L1330) | The publisher takes the read lock, looks up the subscribers and puts the message into each client's own write queue | Fast, sharded, built for production websockets | Much larger than you need |

**How this maps to Franklyn:** use topics such as `session:<id>` (sentinel frames) and `exam:<id>` (proctor commands). The hub actor checks the exam's teacher or admin role on subscribe and stores the listener. A sentinel publishes to its topic from its own goroutine, and every proctor drains its own queue. Your `regReq.errc` is already the one-shot reply pattern; coder has helpers for it ([`SendCtx`/`RecvCtx`](https://github.com/coder/coder/blob/e4dcd234dafb5e9b1e93648be68798b22e340b43/tailnet/coordinator.go#L674-L693)).

**On closing channels:** Go is garbage-collected, so a channel nobody holds anymore is simply freed. You never need to close a channel to clean up, only to signal "done". That is why coder passes callbacks and queues instead of raw channels. Removing a subscriber from the hub's map does not invalidate copies that publishers still hold, so the queue's `Close()`, not the map, has to be what stops delivery.
