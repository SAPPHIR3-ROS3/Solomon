# Data layout

Solomon stores user data outside the repository under `~/.solomon`. Set `SOLOMON_HOME` to use another data root. Project-scoped data is keyed by the canonical working directory and grouped under a stable project id ([`project.Resolve`](../../internal/project/project.go)).

```mermaid
flowchart LR
  home["~/.solomon/<br/><small>Solomon user data root</small>"]

  dataDB["data.db<br/><small>projects, chats, subagents,<br/>research records, ACP sessions,<br/>global instruction backup</small>"]
  memoryDB["memory.db<br/><small>memories from earlier chats,<br/>reading progress, search vectors</small>"]
  logDB["logs.db<br/><small>application and process logs</small>"]
  config["config.toml<br/><small>providers, model, user name,<br/>reasoning, language, logging,<br/>token caps, compaction,<br/>[tools] legacy XML</small>"]
  mcpConfig["mcp.json<br/><small>optional MCP servers</small>"]
  cloakDir["cloakbrowser/<br/><small>official npm wrapper + browser cache</small>"]
  speechDir["speech/<br/><small>downloaded speech model</small>"]
  embeddingDir["embedding/<br/><small>downloaded model for the memory<br/>search by meaning</small>"]
  vmsDir["vms/<br/><small>QEMU virtual machines and their disks</small>"]
  webUsage["websearch-usage.json<br/><small>monthly Exa/Parallel balance</small>"]
  projectMap["projectsId.json<br/><small>legacy project-map import</small>"]
  logs["logs/<br/><small>support files and legacy logs</small>"]
  exported["exported/<br/><small>/export markdown by date</small>"]
  exportFile["YYYY-MM-DD/*.md"]
  globalSkillsDir["skills/<br/><small>global skill files</small>"]
  globalAgents["AGENTS.md<br/><small>global agent instructions</small>"]
  globalRules["rules/<br/><small>rule_NN.txt custom rules</small>"]
  promptTemplates["prompts/templates/<br/><small>*.tmpl system prompts</small>"]
  subagents["subagents/<br/><small>legacy transcripts + active registry</small>"]
  scheduledSubagent["<subchat-id>.json (legacy)"]
  activeSubagents["activeSubagents.json"]
  skillsRegistry["skills.json<br/><small>global + per-project registry</small>"]

  projects["projects/<br/><small>per-project partitions</small>"]
  projectNode["&lt;project-id&gt;/"]
  chats["chats/<br/><small>media and legacy session JSON</small>"]
  chatFile["*.json (legacy)"]
  research["research/<br/><small>deep research HTML reports</small>"]
  researchJob["&lt;slug&gt;.json (legacy)"]
  researchReport["&lt;slug&gt;.html"]
  subchats["subchats/"]
  subchatFile["*.json (legacy)"]
  plans["plans/<br/><small>plan markdown</small>"]
  planFile["*.md"]
  temp["temp/<br/><small>tool output spill</small>"]
  projectSkills["skills/"]
  projectRules["rules/<br/><small>project rule_NN.txt</small>"]

  repoAgents["&lt;workspace&gt;/AGENTS.md<br/><small>repo instructions (optional)</small>"]
  repoSubAgents["&lt;workspace&gt;/.../AGENTS.md<br/><small>subdir instructions (on activation)</small>"]

  workspaceRoot["&lt;workspace&gt;/.solomon/"]
  workspaceSkills["skills/"]
  localMirror["skills.json"]
  localFiles["..."]

  home --> dataDB
  home --> memoryDB
  home --> logDB
  home --> config
  home --> mcpConfig
  home --> cloakDir
  home --> speechDir
  home --> embeddingDir
  home --> vmsDir
  home --> webUsage
  home --> projectMap
  home --> logs
  home --> exported
  exported --> exportFile
  home --> globalSkillsDir
  home --> globalAgents
  home --> globalRules
  home --> promptTemplates
  home --> subagents
  subagents --> scheduledSubagent
  subagents --> activeSubagents
  home --> skillsRegistry
  home --> projects
  projects --> projectNode
  projectNode --> chats
  chats --> chatFile
  chats --> subchats
  subchats --> subchatFile
  projectNode --> research
  research --> researchJob
  research --> researchReport
  projectNode --> plans
  plans --> planFile
  projectNode --> temp
  projectNode --> projectSkills
  projectNode --> projectRules

  workspaceRoot --> workspaceSkills
  workspaceSkills --> localMirror
  workspaceSkills --> localFiles

  classDef folder fill:#eef6ff,stroke:#5b8def,color:#102a43
  classDef file fill:#fff7e6,stroke:#d9822b,color:#3d2b1f
  class home,logs,exported,cloakDir,speechDir,embeddingDir,vmsDir,globalSkillsDir,globalRules,promptTemplates,subagents,projects,projectNode,chats,research,subchats,plans,temp,projectSkills,projectRules,workspaceRoot,workspaceSkills folder
  class dataDB,memoryDB,logDB,config,mcpConfig,webUsage,projectMap,skillsRegistry,chatFile,researchJob,researchReport,subchatFile,scheduledSubagent,activeSubagents,planFile,exportFile,localMirror,localFiles,globalAgents,repoAgents,repoSubAgents file
```

## Session files

Chat sessions are stored in `~/.solomon/data.db`, keyed by project and chat id. Records hold session id, title, timestamps, messages, tool calls, checkpoint fields, token usage, image references, and `activated_instruction_dirs` (subdirectory instruction paths active for that chat). Old `projects/<project-id>/chats/*.json` files are imported when read; new saves go to the database. Legacy tool settings are **not** stored per session — they live in global `config.toml` under `[tools]`. Old session JSON may still contain a deprecated `legacy_tools` field; it is ignored on load. See [Sessions and storage](../architecture/sessions-and-storage.md).

## Deep research files

Deep research records live in `data.db`, keyed by project id and slug. They contain status, phase, checkpoints, findings, URL-attempt metadata, provider statistics, and (when available) the HTML path. Completed jobs write `projects/<project-id>/research/<slug>.html`. Old `<slug>.json` records are imported when read. The terminal and GUI use the same store; there is no separate GUI copy. See [Deep research](../architecture/research.md).

The internal Exa/Parallel router stores its cross-process monthly scheduler
state in `~/.solomon/websearch-usage.json` with mode `0600`; a sibling lock
file coordinates concurrent Solomon processes. Counts reset automatically at
the next UTC month.

## Local server runtime

The detached local server writes lifecycle state to `~/.solomon/run/server/state.json` and its stdout/stderr log to `~/.solomon/logs/server/server.log`. The state file contains process metadata (including the dev-mode Vite process-group leader PID) and the server URLs advertised for loopback, local-network and Tailscale interfaces; it contains no configuration or user content and is removed after a graceful `solomon server stop`. See [Local server](../architecture/server.md).

## Subagent files

Widgets created by the agent live under `projects/<project-id>/chats/<chat-id>/widgets/`: `widgets.json` holds their metadata and `files/` holds copies of their media named by SHA-256. They are moved when a new chat gets its final id and deleted with the chat. See [Widgets](../architecture/sessions-and-storage.md#widgets).

Images and videos the agent generates, and images it crops, live in `projects/<project-id>/chats/<chat-id>/media/` and follow the chat in the same way, so ask the agent to export the ones you want to keep as files. By default they go to the project folder; other places need Files access `user` (home directory) or `system` (anywhere). See [Chat media](../architecture/sessions-and-storage.md#chat-media).

Project and scheduled subagent transcripts live in `data.db`. They contain nested messages and lifecycle metadata such as title, parent linkage, status, selected role, and reasoning effort. Old `projects/<project-id>/chats/subchats/<subchat-id>.json` and `~/.solomon/subagents/<subchat-id>.json` files remain migration inputs. `~/.solomon/subagents/activeSubagents.json` is a small active-run registry used for background cancellation and startup reconciliation; it does not contain the transcript. See [Subagent persistence and lifecycle](../architecture/sessions-and-storage.md#subagent-persistence-and-lifecycle).

## Exported chats (`/export`)

Markdown exports from `/export` live under `~/.solomon/exported/{YYYY-MM-DD}/{basename}.md` by default, or under `[export].path` with the same date subdirectory layout. Files are self-contained transcripts (metadata header, readable message body, optional `## Images` appendix with base64 data URIs). Re-exporting the same chat on the same day creates `{basename}-1.md`, `{basename}-2.md`, … Solomon does not maintain a separate export index — “already exported today” checks scan for matching basenames in that date folder. Details: [Usage and commands — `/export`](usage-and-commands.md#export-chat-transcript).

## Project instructions and custom rules

| What | Where |
|------|--------|
| Global instructions | `~/.solomon/AGENTS.md` |
| Global custom rules | `~/.solomon/rules/rule_NN.txt` |
| Project custom rules | `~/.solomon/projects/<project-id>/rules/rule_NN.txt` |
| Repository instructions | `<workspace>/AGENTS.md` (or `CLAUDE.md` / `GEMINI.md` fallback in the same directory) |
| Subdirectory instructions | `<workspace>/<subdir>/AGENTS.md` (loaded into the prompt only after tool-driven activation in that session) |

Rules vs architectural instruction files: [Project instructions](project-instructions.md).

## Plans

Plan documents created through plan-mode tools are stored under `projects/<project-id>/plans/*.md`.

## Tool output spill (`temp/`)

When a tool result exceeds `[tool_output]` limits (defaults in config), Solomon writes the full payload under `projects/<project-id>/temp/` and returns a `---TRUNCATED---` block with `full output at <path>` in the tool result. Files in `temp/` survive restarts, belong to the chat that produced them, and are deleted only with that chat. The originals of [compressed results](../features.md#tool-output-compression) are kept here too; JSON is indented so it can be read by line range. See [Agent turn pipeline](../architecture/agent-turn-pipeline.md#tool-output-limits).

## Skills

- Global (`/add ... global` or default): `~/.solomon/skills/` + `skills.json`
- Per project (`/add ... project`): `projects/<project-id>/skills/`
- Per workspace (`/add ... local`): `<workspace>/.solomon/skills/` with local `skills.json` mirror

npm `skills add` stages under `~/.agents/skills/`; Solomon copies into the scope above and removes npm cwd side-effects (`.agents/`, `skills-lock.json`) after a successful install.

Registry and install paths: [Skills and slash](../architecture/skills-and-slash.md). User guide: [Installing skills](usage-and-commands.md#installing-skills).

## Prompt templates

System prompt templates are installed under `~/.solomon/prompts/templates/` (`*.tmpl`). Accepted edits are tracked by SHA256 in `config.toml` under `[prompt_templates]`. See [Configuration — prompt_templates](configuration.md#prompt_templates-system-prompt-templates).

## See also

- [Configuration](configuration.md)
- [Project instructions](project-instructions.md)
- [Sessions and storage](../architecture/sessions-and-storage.md)
- [Checkpoints](../architecture/checkpoints.md)
