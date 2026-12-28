# Phone and remote access

How to use the Solomon GUI from a phone or another device, keep it reachable only by trusted clients, and diagnose blank screens or unexpected reloads.

## Use HTTPS

Browsers enable some APIs only in a secure context: HTTPS, or `localhost`. Over plain `http://<host>:64000` the GUI still works, but features such as the asynchronous clipboard are unavailable, and installed home-screen apps behave less predictably. Prefer one of these:

- **Reverse proxy with your own domain** (Traefik, Caddy, nginx) that is reachable only through your VPN. See the checklist below.
- **Tailscale Serve**: `tailscale serve --bg --https=<port> http://127.0.0.1:<server_port>`. The certificate comes from Tailscale and the URL is `https://<machine>.<tailnet>.ts.net:<port>`. Port 443 may already be used by Funnel; any other port works for tailnet-only access. Enable HTTPS in the tailnet's DNS settings first.

Each Tailscale profile on a machine keeps its own Serve configuration and advertised routes. When you switch the machine to another tailnet, repeat the setup once on that profile.

## Reverse proxy checklist

1. **Forward everything** to `http://<host-ip>:<server_port>`: keep the original `Host` header and WebSocket upgrades (events, terminal and Vite hot reload use them).
2. **Authorize the proxy in Solomon.** Except for loopback connections, the daemon accepts a connection only when it arrives on an enabled interface from an allowed IPv4 device. Allow the proxy's address with `solomon access <interface> <proxy-ip> on`. A proxy running in Docker should connect to a host address on an enabled interface, for example a VPN interface. Docker bridges are hidden from the interface list. Give the proxy container a fixed IP so the permission stays valid. Then allow the proxy's own domain with `solomon access host <domain> on`: the daemon rejects host names it does not know. Tailscale names (`*.ts.net`) need no permission.
3. **Restrict who reaches the proxy.** Solomon has no login: anyone who reaches the proxy reaches the GUI, the API and the terminals. Bind the proxy to VPN addresses only, or put forward authentication (for example Authelia or an OIDC provider) in front of it.
4. **Development mode only: allow the hostname in Vite.** Vite rejects unknown `Host` headers. The daemon automatically passes the machine hostname and its active MagicDNS name to Vite (`SOLOMON_VITE_ALLOWED_HOSTS`). Add any other name, such as a reverse-proxy domain, to `gui/allowed-hosts.local`: one hostname per line, `#` starts a comment. Git ignores this file, so machine-specific names stay out of the repository. Vite reads it at startup: save `gui/vite.config.ts` or restart the daemon after editing it.
5. **Reaching a proxy on a non-Tailscale address from a tailnet.** Advertise a route to that address from the host (`tailscale set --advertise-routes=<ip>/32`), approve it in the tailnet's admin console, and publish a DNS record that resolves the name to that address.

Keep the proxy healthy: if its container loses its network, certificate renewal stops silently. A periodic check that recreates the container and warns you is enough.

## Install on the phone

Open the HTTPS URL and use **Add to Home Screen**. A different URL is a different app: settings stored by the browser, such as panel widths and drafts, are not moved over.

## Blank screen

If a rendering error stops the interface, Solomon shows **Solomon stopped responding** with **Try again** and **Reload Solomon** instead of an empty page. If the page stays empty before the interface ever appears, a startup check reloads once after ten seconds and then shows **Reload Solomon**. Errors are recorded in the daemon log as `GUI error observed` with the error class and source file, never the message text.

## Unexpected reloads

Every page load is recorded in the daemon log as `GUI page load`. Search for it in `solomon server logs`. The fields are:

| Field | Meaning |
|-------|---------|
| `navigation` | `navigate` for a fresh open, `reload` for a reload; also `back_forward`, `prerender` or `unknown` |
| `reason` | Which component reloaded the page; empty when nothing inside Solomon did |
| `hidden_ms` | Time since the page was last hidden, `-1` if it was visible |
| `new_session` | `true` when the browser started a new session, for example after the system closed the app |
| `standalone` | `true` when running as an installed home-screen app |
| `client` | `iphone`, `ipad`, `android` or `desktop` |

| `reason` | Cause | Expected? |
|----------|-------|-----------|
| `daemon-restart` | The daemon was rebuilt or its frontend changed | Yes, once after each rebuild |
| `vite-reconnect` | Vite restarted while the page was visible | Yes, development mode only |
| `vite-update` | A source change could not be hot-applied | Yes, development mode only |
| `startup-retry` | The interface did not render within ten seconds | Investigate network or startup errors |
| `error-boundary` | You pressed **Reload Solomon** after an error | Investigate the preceding `GUI error observed` |
| empty, with `new_session: true` and a large `hidden_ms` | The operating system discarded the page in the background, common on iOS under memory pressure | Reduce memory: normal mode uses much less than development mode |

Leaving the app closes Vite's hot-reload connection in development mode. Solomon keeps the loaded page instead of reloading it; hot reload resumes after the next reload.

## See also

- [Troubleshooting](troubleshooting.md)
- [Local server](../architecture/server.md)
- [Diagnostic logging](../development/logging.md)
