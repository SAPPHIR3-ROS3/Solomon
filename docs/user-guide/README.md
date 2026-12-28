# Portal: Using Solomon

Practical guides for running Solomon, configuring providers, and understanding where data lives on disk.

## Articles

| Article | Summary |
|---------|---------|
| [troubleshooting.md](troubleshooting.md) | Startup, GUI, authentication, MCP, updates and safe diagnostics |
| [installation.md](installation.md) | Install script, `go install`, `make build`, PATH setup |
| [configuration.md](configuration.md) | `~/.solomon/config.toml`, web search engines, logs, `[tools]` legacy XML |
| [usage-and-commands.md](usage-and-commands.md) | CLI modes, features, slash commands (incl. `/research`, `/export`, `/legacytools`, `/cursortools`) |
| [phone-and-remote-access.md](phone-and-remote-access.md) | HTTPS, reverse proxies, Tailscale, blank screens and reload diagnostics on phones |
| [interface-and-terminal.md](interface-and-terminal.md) | Features available in the GUI, terminal, or both |
| [acp.md](acp.md) | Connect ACP clients to Solomon over stdio |
| [image-previews.md](image-previews.md) | Visual media artifacts, fractional previews, color settings and video posters |
| [terminal-setup.md](terminal-setup.md) | Monospace font, ligatures, colors, pipes |
| [data-layout.md](data-layout.md) | `~/.solomon` and workspace `.solomon` trees |
| [project-instructions.md](project-instructions.md) | `AGENTS.md`, custom rules, system prompt injection |

## Suggested order

Read **configuration** first if you are setting up a provider or web search. Then **usage and commands** for REPL, CLI modes, and `/research`. Use **project instructions** if you rely on `AGENTS.md` or custom rules. Use **terminal setup** if output looks misaligned or you need plain/colorless logs. Finish with **data layout** when you need to find chats, plans, skills, research reports, or rules on disk.

## See also

- [Main documentation index](../README.md)
- [Architecture overview](../architecture/overview.md)
- [MCP integration](../architecture/mcp-integration.md)
