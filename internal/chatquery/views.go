package chatquery

import (
	"strings"

	"github.com/ncruces/go-sqlite3"
)

const Schema = `chats(project_id, project_root, chat_id, kind, parent_chat_id, title, created_at, last_activity, message_count, models); ` +
	`messages(project_id, chat_id, kind, stream, position, message_id, role, content, created_at, hidden, provider, model, reasoning_effort, prompt_tokens, cached_prompt_tokens, reasoning_tokens, response_tokens, ttft_secs, output_tps, wall_secs); ` +
	`tool_calls(project_id, chat_id, kind, stream, position, message_id, tool_call_id, parent_tool, name, arguments, intent, created_at, result, error)`

const views = `
CREATE TEMP VIEW {g}chats AS
SELECT c.project_id AS project_id, {root:c} AS project_root, c.chat_id AS chat_id, 'chat' AS kind, NULL AS parent_chat_id,
  c.title AS title, {time:c.epoch_ns} AS created_at, substr(c.last_activity, 1, 19) || 'Z' AS last_activity,
  (SELECT count(*) FROM chat_membership b WHERE b.session_id = c.sha256 AND b.stream = 'main') AS message_count,
  (SELECT group_concat(DISTINCT json_extract(m.metadata, '$.message.model')) FROM chat_message m WHERE m.session_id = c.sha256 AND m.role = 'assistant') AS models
FROM chat_session c WHERE {scope:c}
UNION ALL
SELECT a.project_id, {root:a}, a.agent_id, 'subagent', a.parent_chat_id,
  json_extract(a.metadata, '$.title'), {time:a.epoch_ns}, {iso:json_extract(a.metadata, '$.last_message_at')},
  (SELECT count(*) FROM agent_message p WHERE p.session_id = a.sha256),
  (SELECT group_concat(DISTINCT json_extract(p.message, '$.message.model')) FROM agent_message p WHERE p.session_id = a.sha256)
FROM agent_session a WHERE {scope:a};

CREATE TEMP VIEW {g}messages AS
SELECT c.project_id AS project_id, c.chat_id AS chat_id, 'chat' AS kind, b.stream AS stream, b.position AS position,
  m.sha256 AS message_id, m.role AS role, m.content AS content, {time:{chatTime}} AS created_at,
  {fields:m.metadata}
FROM chat_session c JOIN chat_membership b ON b.session_id = c.sha256 JOIN chat_message m ON m.sha256 = b.message_id
WHERE {scope:c}
UNION ALL
SELECT a.project_id, a.agent_id, 'subagent', 'main', p.position, a.sha256 || '/' || p.position,
  json_extract(p.message, '$.message.role'), json_extract(p.message, '$.message.content'), {agentTime},
  {fields:p.message}
FROM agent_session a JOIN agent_message p ON p.session_id = a.sha256
WHERE {scope:a};

CREATE TEMP VIEW {g}native_calls AS
SELECT c.project_id AS project_id, c.chat_id AS chat_id, 'chat' AS kind, b.stream AS stream, b.position AS position,
  m.sha256 AS message_id, json_extract(j.value, '$.id') AS tool_call_id, json_extract(j.value, '$.name') AS name,
  json_extract(j.value, '$.arguments') AS arguments, {time:m.epoch_ns} AS created_at,
  (SELECT t.content FROM chat_membership r JOIN chat_message t ON t.sha256 = r.message_id
   WHERE r.session_id = b.session_id AND r.stream = b.stream AND r.position > b.position
     AND r.position <= b.position + json_array_length(m.metadata, '$.message.tool_calls')
     AND t.role = 'tool' AND json_extract(t.metadata, '$.message.tool_call_id') = json_extract(j.value, '$.id') LIMIT 1) AS result
FROM chat_session c JOIN chat_membership b ON b.session_id = c.sha256 JOIN chat_message m ON m.sha256 = b.message_id
  JOIN json_each(m.metadata, '$.message.tool_calls') j
WHERE {scope:c} AND m.role = 'assistant'
UNION ALL
SELECT a.project_id, a.agent_id, 'subagent', 'main', p.position, a.sha256 || '/' || p.position,
  json_extract(j.value, '$.id'), json_extract(j.value, '$.name'), json_extract(j.value, '$.arguments'),
  {iso:json_extract(p.message, '$.message.created_at')},
  (SELECT json_extract(t.message, '$.message.content') FROM agent_message t
   WHERE t.session_id = p.session_id AND t.position > p.position
     AND t.position <= p.position + json_array_length(p.message, '$.message.tool_calls')
     AND json_extract(t.message, '$.message.tool_call_id') = json_extract(j.value, '$.id') LIMIT 1)
FROM agent_session a JOIN agent_message p ON p.session_id = a.sha256
  JOIN json_each(p.message, '$.message.tool_calls') j
WHERE {scope:a};

CREATE TEMP VIEW {g}tool_calls AS
SELECT project_id, chat_id, kind, stream, position, message_id, tool_call_id, NULL AS parent_tool, name, arguments,
  CASE WHEN json_valid(arguments) THEN json_extract(arguments, '$.intent') END AS intent, created_at, result,
  CASE WHEN json_valid(result) AND json_type(result) = 'object' THEN json_extract(result, '$.error') END AS error
FROM {g}native_calls
UNION ALL
SELECT s.project_id, s.chat_id, s.kind, s.stream, s.position, s.message_id, json_extract(j.value, '$.id'), 'orchestrate',
  json_extract(j.value, '$.name'), json_extract(j.value, '$.arguments'), json_extract(j.value, '$.arguments.intent'),
  s.created_at, json_extract(j.value, '$.result'),
  CASE WHEN json_type(j.value, '$.result') = 'object' THEN json_extract(j.value, '$.result.error') END
FROM {g}messages s JOIN json_each(CASE WHEN s.role = 'tool' AND json_valid(s.content) THEN s.content END, '$.sdk_tool_calls') j
WHERE s.role = 'tool';

CREATE TEMP VIEW chats AS SELECT * FROM {g}chats;
CREATE TEMP VIEW messages AS SELECT * FROM {g}messages;
CREATE TEMP VIEW tool_calls AS SELECT * FROM {g}tool_calls;
`

const chatTime = `coalesce(CASE WHEN m.epoch_ns > 0 THEN m.epoch_ns END,
  (SELECT q.epoch_ns FROM chat_membership r JOIN chat_message q ON q.sha256 = r.message_id
   WHERE r.session_id = b.session_id AND r.stream = b.stream AND r.position < b.position AND q.epoch_ns > 0
   ORDER BY r.position DESC LIMIT 1))`

const agentTime = `coalesce({iso:json_extract(p.message, '$.message.created_at')},
  (SELECT {iso:json_extract(q.message, '$.message.created_at')} FROM agent_message q
   WHERE q.session_id = p.session_id AND q.position < p.position
     AND json_extract(q.message, '$.message.created_at') > '0002' ORDER BY q.position DESC LIMIT 1))`

const messageFields = `coalesce(json_extract(@, '$.message.gui_hidden'), 0) AS hidden,
  json_extract(@, '$.message.provider') AS provider, json_extract(@, '$.message.model') AS model,
  json_extract(@, '$.message.reasoning_effort') AS reasoning_effort,
  nullif(json_extract(@, '$.message.prompt_tokens'), 0) AS prompt_tokens,
  CASE WHEN json_extract(@, '$.message.cached_prompt_tokens') > 0 THEN json_extract(@, '$.message.cached_prompt_tokens')
    WHEN json_extract(@, '$.message.cached_prompt_tokens') < 0 THEN NULL
    WHEN json_extract(@, '$.message.cache_usage_tracked') THEN 0 END AS cached_prompt_tokens,
  json_extract(@, '$.message.reasoning_tokens') AS reasoning_tokens,
  json_extract(@, '$.message.response_tokens') AS response_tokens,
  json_extract(@, '$.message.ttft_secs') AS ttft_secs, json_extract(@, '$.message.output_tps') AS output_tps,
  json_extract(@, '$.message.turn_wall_secs') AS wall_secs`

func viewsSQL(guard string, scope Scope) string {
	projectFilter := "1"
	if !scope.AllProjects {
		projectFilter = "@.project_id = " + sqlite3.Quote(scope.Project)
	}
	query := strings.NewReplacer("{chatTime}", chatTime, "{agentTime}", agentTime).Replace(views)
	query = expand(query, "{iso:", `CASE WHEN @ > '0002' THEN strftime('%Y-%m-%dT%H:%M:%SZ', @) END`)
	query = expand(query, "{time:", `CASE WHEN (@) > 0 THEN strftime('%Y-%m-%dT%H:%M:%SZ', (@) / 1000000000, 'unixepoch') END`)
	query = expand(query, "{fields:", messageFields)
	query = expand(query, "{root:", "(SELECT min(r.root_path) FROM project_registration r WHERE r.project_id = @.project_id)")
	query = expand(query, "{scope:", projectFilter)
	return strings.ReplaceAll(query, "{g}", guard)
}

func expand(query, marker, replacement string) string {
	var result strings.Builder
	for {
		before, after, found := strings.Cut(query, marker)
		result.WriteString(before)
		if !found {
			return result.String()
		}
		argument, rest, _ := strings.Cut(after, "}")
		result.WriteString(strings.ReplaceAll(replacement, "@", argument))
		query = rest
	}
}
