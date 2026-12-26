# Example

Minimal start for a host and a client. Both need rights to create a TUN interface.

## Quick start

Host:

```go
eng := lanbridge.New(lanbridge.NewOptions(
    lanbridge.WithDataDir("./data-host"),
    lanbridge.WithAddress("10.77.0.1/16"),
))

if err := eng.Start(context.Background()); err != nil {
    log.Fatal(err)
}
defer eng.Stop()
```

Client:

```go
eng := lanbridge.New(lanbridge.NewOptions(
    lanbridge.WithDataDir("./data-client"),
    lanbridge.WithAddress("10.77.0.2/16"),
    lanbridge.WithPeer("HOST_IP:51877"),
))

if err := eng.Start(context.Background()); err != nil {
    log.Fatal(err)
}
defer eng.Stop()
```

After both are up:

```bash
ping 10.77.0.1    # from the client
ping 10.77.0.2    # from the host
```

A third machine is the same as the client, with another address, for example `10.77.0.3/16`.

## What to call

Create the engine with options, then `Start`. `DataDir` and `Address` are required. `Peer` is empty on the host and set on the client.

Useful defaults:

- interface: `lanbridge0`
- MTU: `1380`
- UDP port: `51877`

Override them with `WithInterface`, `WithMTU`, `WithListenPort` if needed.

Watch the runtime:

```go
events, cancel := eng.Subscribe()
defer cancel()

go func() {
    for ev := range events {
        log.Printf("%s %s: %v", ev.Source, ev.Msg, ev.Err)
    }
}()

st := eng.Status()
for _, p := range st.Peers {
    log.Printf("%s vip=%s alive=%v", p.Endpoint, p.VirtualIP, p.Alive)
}
```

`Done()` closes when the engine stops. `Wait()` returns the fatal runtime error, if there was one. `Start` and `Stop` still return their own errors.

Cancel the context passed to `Start`, or call `Stop()`. Both shut the engine down.

## Notes

- Give every machine a unique address in the same subnet.
- Point clients at the host address that is actually reachable: LAN IP at home, public IP or forwarded port from another city.
- Open the host UDP port in the firewall.
- On Linux the process needs access to `/dev/net/tun`. On Windows you need Wintun and an elevated process. On macOS creating utun also needs elevated rights.
- The host UDP port must be reachable; the client port can stay behind NAT.
