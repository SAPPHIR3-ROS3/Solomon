package widgets

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	maxEndpoints    = 20
	maxIntentLength = 300
)

// Endpoint is an address that an HTML widget may read, with the reason shown to
// the user. A URL ending in /* covers every path below it.
type Endpoint struct {
	URL    string `json:"url"`
	Intent string `json:"intent"`
}

// Details describe a widget apart from its contents.
type Details struct {
	Title   string
	Intent  string
	Network []Endpoint
}

func (d Details) clean() (Details, error) {
	d.Title = strings.TrimSpace(d.Title)
	var err error
	if d.Intent, err = cleanIntent(d.Intent); err != nil {
		return Details{}, fmt.Errorf("the widget %w", err)
	}
	if len(d.Network) > maxEndpoints {
		return Details{}, fmt.Errorf("at most %d network endpoints are allowed", maxEndpoints)
	}
	var endpoints []Endpoint
	for _, endpoint := range d.Network {
		address, err := parseEndpoint(endpoint.URL)
		if err != nil {
			return Details{}, fmt.Errorf("network endpoint %q %w", endpoint.URL, err)
		}
		intent, err := cleanIntent(endpoint.Intent)
		if err != nil {
			return Details{}, fmt.Errorf("network endpoint %q %w", endpoint.URL, err)
		}
		endpoints = append(endpoints, Endpoint{URL: address.String(), Intent: intent})
	}
	d.Network = endpoints
	return d, nil
}

func cleanIntent(raw string) (string, error) {
	intent := strings.Join(strings.Fields(raw), " ")
	if intent == "" {
		return "", errors.New("needs an intent")
	}
	if len([]rune(intent)) > maxIntentLength {
		return "", fmt.Errorf("intent is longer than %d characters", maxIntentLength)
	}
	return intent, nil
}

func parseEndpoint(raw string) (*url.URL, error) {
	address, err := url.Parse(strings.TrimSpace(raw))
	switch {
	case err != nil || (address.Scheme != "https" && address.Scheme != "http") || address.Hostname() == "" || address.User != nil:
		return nil, errors.New("must be an http or https URL without credentials")
	case address.RawQuery != "" || address.ForceQuery || address.Fragment != "":
		return nil, errors.New("must not have a query or a fragment: any query is allowed on the declared path")
	case strings.Contains(address.Host, "*") || strings.Contains(strings.TrimSuffix(address.Path, "/*"), "*"):
		return nil, errors.New("can use * only as its last path segment")
	case !plainPath(address.Path):
		return nil, errors.New("has an ambiguous path")
	}
	address.Host = strings.ToLower(address.Host)
	if address.Path == "" {
		address.Path = "/"
	}
	return address, nil
}

// EndpointFor returns the declared endpoint that covers target.
func (w Widget) EndpointFor(target *url.URL) (Endpoint, bool) {
	if target.User != nil || !plainPath(target.Path) {
		return Endpoint{}, false
	}
	path := target.EscapedPath()
	if path == "" {
		path = "/"
	}
	for _, endpoint := range w.Network {
		declared, err := parseEndpoint(endpoint.URL)
		if err != nil || declared.Scheme != target.Scheme || !strings.EqualFold(declared.Hostname(), target.Hostname()) || port(declared) != port(target) {
			continue
		}
		base, isTree := strings.CutSuffix(declared.EscapedPath(), "*")
		if path == base || (isTree && strings.HasPrefix(path, base)) {
			return endpoint, true
		}
	}
	return Endpoint{}, false
}

func plainPath(path string) bool {
	if strings.Contains(path, "\\") {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func port(address *url.URL) string {
	if value := address.Port(); value != "" {
		return value
	}
	if address.Scheme == "https" {
		return "443"
	}
	return "80"
}
