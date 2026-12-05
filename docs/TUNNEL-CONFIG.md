# Tunnel configuration notes

For a first tunnel, follow the [installation guide](INSTALL.md) and
[config generator guide](AWG-CONFIG-GEN.md). For direct interface configuration,
see the [administration reference](ADMIN-INTERFACE.md).

## Protocol version

`Version` in `[Interface]` is an OpenBSD `awg-quick` selector: `legacy` uses
classic parameters, while `3.1` adds extended headers, padding and timing
options. If `Version` is absent, `awg-quick` selects 3.1 when a 3.1-only
parameter is present. `awgctl up` instead defaults to legacy and rejects
versionless 3.1 profiles. Use `awg-quick` for generated profiles;
`awgctl show` is useful for inspecting the active interface. Do not add
`Version` to configs you intend to import into the official client.

See [generator profiles](AWG-CONFIG-GEN.md) for parameter choices and
[architecture](ARCHITECTURE.md) for the driver and ioctl details.

## Endpoint routes

If `AllowedIPs` includes the peer's outer endpoint, routing the handshake
through the tunnel creates a loop. `awg-quick` checks where the endpoint would
route after adding the tunnel routes and installs a more specific host route
via the original gateway when needed.

## MTU and TCP MSS

If the handshake and ping work but large transfers stall, check the tunnel
MTU and TCP MSS. AmneziaWG 3.1 data padding consumes additional space on the
outer path. Use the [generator's derived MTU](AWG-CONFIG-GEN.md) for your
profile rather than copying an MTU or MSS from a different network or profile.
For an IPv4/TCP baseline with no options, TCP MSS is the inner MTU minus 40
bytes; account for the header sizes relevant to your deployment. `awg-quick`
does not clamp TCP MSS. By default the installer prints the optional PF rule
instead of editing `/etc/pf.conf`. See the [test matrix](TESTING.md) for the
limits of the MTU evidence.

## Config files are trusted input

Only load configs you trust. `awg-quick` config hooks run as root. Keep private
keys out of logs and restrict config file access as described in the
[installation guide](INSTALL.md).
