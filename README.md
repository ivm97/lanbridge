# LanBridge

LanBridge builds a virtual LAN between machines. Each side gets a TUN interface and an address from the same subnet; packets then travel over UDP as if the machines were on one local network.

This repo is the engine. Your app, GUI, or service sits on top and drives `New` / `Start` / `Stop`. Linux, Windows, and macOS are supported.

Quick start: [EXAMPLE.md](EXAMPLE.md)

## How it works

One node is the host. Everyone else connects to it. The host learns peers from incoming traffic and forwards packets by virtual IP. Broadcast and multicast are copied to the rest of the room.

```
          TUN                         TUN
           |                           |
        client                      client
           |                           |
           +-------- UDP host ---------+
                       |
                      TUN
                    local net
```

On a client, packets from TUN go to the host. On the host:

- destined to the host itself -> local TUN
- destined to another peer -> that peer over UDP
- broadcast / multicast -> local TUN and every other peer

Keepalive keeps the mapping alive and tells you who is still there. `Status()` is the current snapshot. `Subscribe()` is the event stream for logs and UI.

If the host is reachable over UDP, the same setup works across cities. Clients do not need a public address.

## Tests

```bash
go test ./...
```

This skips TUN tests when the process has no admin rights.

Full run:

```bash
./scripts/test.sh          # Linux / macOS
```

```bat
scripts\test.cmd           # Windows, elevated prompt
```
