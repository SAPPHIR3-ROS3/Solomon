package chatquery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type StatsOptions struct {
	Filter
	Report  string
	GroupBy []string
	Limit   int
}

type Stats struct {
	Report  string   `json:"report"`
	GroupBy []string `json:"groupBy,omitempty"`
	*Rows
}

var Reports = []string{"usage", "tools", "cache", "content"}

var Groups = []string{"model", "provider", "effort", "project", "chat", "hour", "weekday", "day", "week", "month"}

var groupColumns = map[string]string{
	"model": "model", "provider": "provider", "effort": "reasoning_effort",
	"project": "coalesce((SELECT project_root FROM chats c WHERE c.project_id = m.project_id LIMIT 1), project_id)",
	"chat":    "chat_id",
	"hour":    "strftime('%H', created_at, 'localtime')",
	"weekday": "strftime('%u', created_at, 'localtime')",
	"day":     "date(created_at, 'localtime')",
	"week":    "strftime('%G-W%V', created_at, 'localtime')",
	"month":   "strftime('%Y-%m', created_at, 'localtime')",
}

const usageReport = `WITH m AS (
  SELECT project_id, chat_id, role, hidden, created_at, provider, model, reasoning_effort, prompt_tokens, cached_prompt_tokens,
    reasoning_tokens, response_tokens, ttft_secs, output_tps, wall_secs, substr(ltrim(content), 1, 12) = 'tool_result(' AS legacy_tool
  FROM messages WHERE role IN ({roles}){filter} GROUP BY project_id, message_id)
SELECT {groups}, {title}count(DISTINCT chat_id) AS chats,
  {user}count(*) FILTER (WHERE role = 'assistant') AS requests,
  count(*) FILTER (WHERE role = 'assistant' AND prompt_tokens IS NULL) AS requests_without_usage,
  sum(prompt_tokens) AS prompt_tokens, sum(cached_prompt_tokens) AS cached_tokens,
  round(100.0 * sum(cached_prompt_tokens) / sum(prompt_tokens) FILTER (WHERE cached_prompt_tokens IS NOT NULL), 1) AS cache_hit_percent,
  sum(reasoning_tokens) AS reasoning_tokens, sum(response_tokens) AS response_tokens,
  round(median(nullif(ttft_secs, 0)), 2) AS median_ttft_secs, round(median(nullif(output_tps, 0)), 1) AS median_output_tps,
  round(sum(wall_secs)) AS model_secs
FROM m GROUP BY {positions} ORDER BY {order}`

const toolsReport = `WITH t AS (
  SELECT project_id, chat_id, parent_tool, name, error, created_at,
    length(CASE WHEN name = 'orchestrate' AND json_valid(result) THEN json_extract(result, '$.output') ELSE result END) AS size
  FROM tool_calls WHERE 1{filter} GROUP BY project_id, message_id, tool_call_id)
SELECT name AS tool, CASE WHEN parent_tool IS NULL THEN 'model' ELSE parent_tool END AS called_by, count(*) AS calls,
  count(error) AS errors, round(100.0 * count(error) / count(*), 1) AS error_percent, count(DISTINCT chat_id) AS chats,
  sum(size) AS output_chars, round(avg(size)) AS avg_output_chars, round(median(size)) AS median_output_chars, max(size) AS max_output_chars, max(created_at) AS last_used
FROM t GROUP BY 1, 2 ORDER BY calls DESC, tool`

const cacheReport = `WITH r AS (
  SELECT provider, model, prompt_tokens, cached_prompt_tokens, lag(model) OVER w AS previous_model, lag(provider) OVER w AS previous_provider,
    unixepoch(created_at) - unixepoch(lag(created_at) OVER w) AS pause
  FROM messages WHERE role = 'assistant' AND prompt_tokens > 0{filter}
  WINDOW w AS (PARTITION BY project_id, chat_id, stream ORDER BY position)),
b AS (SELECT provider, model, prompt_tokens, cached_prompt_tokens, 1.0 * cached_prompt_tokens / prompt_tokens AS share,
    CASE WHEN pause < 60 THEN 0 WHEN pause < 300 THEN 1 WHEN pause < 600 THEN 2 WHEN pause < 1800 THEN 3 WHEN pause < 3600 THEN 4
      WHEN pause < 10800 THEN 5 WHEN pause < 86400 THEN 6 ELSE 7 END AS bucket
  FROM r WHERE pause >= 0 AND cached_prompt_tokens IS NOT NULL AND model IS previous_model AND provider IS previous_provider)
SELECT provider, model, CASE bucket WHEN 0 THEN '<1m' WHEN 1 THEN '1-5m' WHEN 2 THEN '5-10m' WHEN 3 THEN '10-30m' WHEN 4 THEN '30-60m'
    WHEN 5 THEN '1-3h' WHEN 6 THEN '3-24h' ELSE '>24h' END AS pause,
  count(*) AS requests, count(*) FILTER (WHERE share >= 0.8) AS hits, count(*) FILTER (WHERE share >= 0.3 AND share < 0.8) AS partial,
  count(*) FILTER (WHERE share < 0.3) AS misses, round(100.0 * sum(cached_prompt_tokens) / sum(prompt_tokens), 1) AS cache_hit_percent
FROM b GROUP BY provider, model, bucket ORDER BY provider, model, bucket`

const contentReport = `WITH parts AS (
  SELECT CASE WHEN role = 'assistant' THEN 'assistant text' WHEN hidden OR substr(ltrim(content), 1, 12) = 'tool_result(' THEN 'automatic user messages'
    ELSE 'user text' END AS content, NULL AS tool, length(content) AS size
  FROM (SELECT role, hidden, content FROM messages WHERE role IN ('user', 'assistant'){filter} GROUP BY project_id, message_id) WHERE content <> ''
  UNION ALL
  SELECT 'tool arguments', name, arguments_size FROM calls
  UNION ALL
  SELECT 'tool output', name, result_size FROM calls),
calls AS (
  SELECT name, length(arguments) AS arguments_size,
    length(CASE WHEN name = 'orchestrate' AND json_valid(result) THEN json_extract(result, '$.output') ELSE result END) AS result_size
  FROM tool_calls WHERE parent_tool IS NULL{filter} GROUP BY project_id, message_id, tool_call_id)
SELECT content, tool, count(size) AS items, sum(size) AS chars, round(100.0 * sum(size) / sum(sum(size)) OVER (), 2) AS percent
FROM parts GROUP BY 1, 2 HAVING sum(size) > 0 ORDER BY chars DESC`

func Statistics(ctx context.Context, scope Scope, options StatsOptions) (*Stats, error) {
	query, groups, err := reportSQL(options)
	if err != nil {
		return nil, err
	}
	conditions, arguments, err := options.conditions("created_at")
	if err != nil {
		return nil, err
	}
	rows, err := read(ctx, scope, func(r *reader) (*Rows, error) {
		return r.rows(strings.ReplaceAll(query, "{filter}", conditions), arguments, clamp(options.Limit, defaultRows, maximumRows))
	})
	if err != nil {
		return nil, err
	}
	return &Stats{Report: options.Report, GroupBy: groups, Rows: rows}, nil
}

func reportSQL(options StatsOptions) (query string, groups []string, err error) {
	if options.Report != "usage" && len(options.GroupBy) > 0 {
		return "", nil, errors.New("groupBy is supported only by the usage report")
	}
	switch options.Report {
	case "tools":
		return toolsReport, nil, nil
	case "cache":
		return cacheReport, nil, nil
	case "content":
		return contentReport, nil, nil
	case "usage":
		return usageSQL(options.GroupBy)
	default:
		return "", nil, fmt.Errorf("unknown report %q; use one of %s", options.Report, strings.Join(Reports, ", "))
	}
}

func usageSQL(groups []string) (string, []string, error) {
	if len(groups) == 0 {
		groups = []string{"model"}
	}
	roles, order := "'user', 'assistant'", "requests DESC"
	user, title := "count(*) FILTER (WHERE role = 'user' AND NOT hidden AND NOT legacy_tool) AS user_messages, ", ""
	var columns, positions []string
	for index, group := range groups {
		column, ok := groupColumns[group]
		if !ok {
			return "", nil, fmt.Errorf("unknown groupBy %q; use %s", group, strings.Join(Groups, ", "))
		}
		if slices.Contains(groups[:index], group) {
			return "", nil, fmt.Errorf("groupBy repeats %q", group)
		}
		columns = append(columns, column+" AS "+group+"_key")
		positions = append(positions, strconv.Itoa(index+1))
		switch group {
		case "model", "provider", "effort":
			roles, user = "'assistant'", ""
		case "chat":
			title = "(SELECT title FROM chats c WHERE c.project_id = m.project_id AND c.chat_id = m.chat_id LIMIT 1) AS title, "
		case "hour", "weekday":
			order = positions[index]
		case "day", "week", "month":
			order = positions[index] + " DESC"
		}
	}
	keys := strings.Join(positions, ", ")
	query := strings.NewReplacer("{groups}", strings.Join(columns, ", "), "{positions}", keys, "{roles}", roles, "{user}", user, "{title}", title, "{order}", order+", "+keys).Replace(usageReport)
	return query, groups, nil
}
