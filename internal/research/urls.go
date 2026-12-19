package research

import (
	"net/url"
	"regexp"
	"strings"
)

const (
	maxURLsPerGroupPerRound = 2
	maxURLsPerGroupPerJob   = 5
)

var (
	arxivIDRe     = regexp.MustCompile(`(\d{4}\.\d{4,5})(v\d+)?`)
	repoSubpages  = map[string]bool{"tree": true, "commits": true, "commit": true, "discussions": true, "activity": true, "branches": true, "tags": true, "releases": true, "issues": true, "pulls": true}
	repoFileViews = map[string]bool{"blob": true, "resolve": true, "raw": true}
	hfRepoKinds   = map[string]bool{"datasets": true, "spaces": true}
	hfReserved    = map[string]bool{"blog": true, "docs": true, "papers": true, "collections": true, "models": true, "learn": true, "posts": true, "organizations": true, "settings": true, "join": true, "login": true, "pricing": true, "tasks": true}
	trackingParam = map[string]bool{"fbclid": true, "gclid": true, "ref": true, "ref_src": true, "mc_cid": true, "mc_eid": true, "igshid": true}
)

type urlInfo struct {
	fetch  string
	key    string
	group  string
	origin string
}

// describeURL returns the URL to fetch, an identity key shared by duplicates and mirrors,
// the group that limits repeated reads of one site section or repository owner, and the
// origin that counts as one independent source when cross-checking claims.
func describeURL(raw string) urlInfo {
	info := describeURLParts(raw)
	if info.origin == "" {
		info.origin = info.group
	}
	return info
}

func describeURLParts(raw string) urlInfo {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return urlInfo{fetch: raw, key: strings.ToLower(raw), group: strings.ToLower(raw), origin: strings.ToLower(raw)}
	}
	u.Fragment = ""
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if port := u.Port(); port != "" {
		u.Host = host + ":" + port
	} else {
		u.Host = host
	}
	segs := pathSegments(u.Path)
	switch host {
	case "huggingface.co", "hf.co":
		return describeHub(u, "huggingface.co", segs, true)
	case "modelscope.cn":
		if len(segs) >= 3 && segs[0] == "models" {
			return describeRepo(u, "hub:", "", segs[1], segs[2], segs[3:])
		}
		if len(segs) >= 3 && segs[0] == "datasets" {
			return describeRepo(u, "hub:", "datasets/", segs[1], segs[2], segs[3:])
		}
	case "raw.githubusercontent.com":
		if len(segs) >= 4 {
			return describeRepo(u, "github.com:", "", segs[0], segs[1], append([]string{"raw"}, segs[2:]...))
		}
	case "github.com", "gitlab.com":
		if len(segs) >= 5 && strings.EqualFold(segs[0], "huggingface") && strings.EqualFold(segs[1], "blog") && segs[2] == "blob" {
			slug := strings.TrimSuffix(segs[len(segs)-1], ".md")
			return urlInfo{fetch: cleanQuery(u, false), key: "huggingface.co/blog/" + strings.ToLower(slug), group: "huggingface.co/blog"}
		}
		if len(segs) >= 2 {
			return describeRepo(u, host+":", "", segs[0], segs[1], segs[2:])
		}
	case "arxiv.org":
		if m := arxivIDRe.FindStringSubmatch(u.Path); m != nil {
			return urlInfo{fetch: cleanQuery(u, false), key: "arxiv:" + m[1], group: "arxiv:" + m[1]}
		}
	}
	fetch := cleanQuery(u, false)
	key := host + strings.TrimSuffix(strings.ToLower(u.EscapedPath()), "/")
	if cleaned, err := url.Parse(fetch); err == nil && cleaned.RawQuery != "" {
		key += "?" + cleaned.RawQuery
	}
	group := host
	if len(segs) > 0 {
		group += "/" + strings.ToLower(segs[0])
	}
	return urlInfo{fetch: fetch, key: key, group: group, origin: host}
}

func describeHub(u *url.URL, host string, segs []string, dropQuery bool) urlInfo {
	if len(segs) >= 2 && segs[0] == "papers" {
		if m := arxivIDRe.FindStringSubmatch(segs[1]); m != nil {
			return urlInfo{fetch: cleanQuery(u, true), key: "arxiv:" + m[1], group: "arxiv:" + m[1]}
		}
	}
	if len(segs) >= 3 && hfRepoKinds[segs[0]] {
		return describeRepo(u, "hub:", segs[0]+"/", segs[1], segs[2], segs[3:])
	}
	if len(segs) >= 2 && !hfReserved[segs[0]] {
		return describeRepo(u, "hub:", "", segs[0], segs[1], segs[2:])
	}
	group := host
	if len(segs) > 0 {
		group += "/" + segs[0]
	}
	key := host + "/" + strings.ToLower(strings.Join(segs, "/"))
	return urlInfo{fetch: cleanQuery(u, dropQuery), key: strings.TrimSuffix(key, "/"), group: group}
}

func describeRepo(u *url.URL, namespace, kind, org, repo string, rest []string) urlInfo {
	org, repo = strings.ToLower(org), strings.ToLower(repo)
	key := namespace + kind + org + "/" + repo
	if len(rest) > 0 && repoSubpages[rest[0]] {
		root := *u
		root.Path = "/" + strings.Join(pathSegments(u.Path)[:len(pathSegments(u.Path))-len(rest)], "/")
		return urlInfo{fetch: cleanQuery(&root, true), key: key, group: "hub:" + org}
	}
	if len(rest) >= 3 && repoFileViews[rest[0]] {
		if file := strings.ToLower(strings.Join(rest[2:], "/")); file != "readme.md" {
			key += "/file/" + file
		}
	} else if len(rest) > 0 {
		key += "/" + strings.ToLower(strings.Join(rest, "/"))
	}
	return urlInfo{fetch: cleanQuery(u, true), key: key, group: "hub:" + org}
}

func cleanQuery(u *url.URL, dropAll bool) string {
	out := *u
	if dropAll {
		out.RawQuery = ""
		return strings.TrimSuffix(out.String(), "?")
	}
	q := out.Query()
	for name := range q {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "utm_") || trackingParam[lower] {
			q.Del(name)
		}
	}
	out.RawQuery = q.Encode()
	return out.String()
}

func pathSegments(path string) []string {
	var segs []string
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			segs = append(segs, s)
		}
	}
	return segs
}

// sourceGroup is the independence unit for cross-checking: two sources in the same group are one source.
func sourceGroup(raw string) string {
	return describeURL(raw).origin
}

func (e *Engine) rememberURL(raw string) urlInfo {
	info := describeURL(raw)
	if _, ok := e.urlKeys[info.key]; !ok {
		e.urlKeys[info.key] = struct{}{}
		e.groupUse[info.group]++
	}
	return info
}

func (e *Engine) knownURL(raw string) bool {
	_, ok := e.urlKeys[describeURL(raw).key]
	return ok
}
