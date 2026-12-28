package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const (
	widgetFetchTimeout   = 30 * time.Second
	widgetFetchWindow    = time.Minute
	maxWidgetFetchBytes  = 5 << 20
	maxWidgetFetches     = 60
	maxWidgetFetchActive = 4
)

var widgetTransport = webaccess.RequestTimeout(networkhttp.NewPublicTransport(), widgetFetchTimeout)

type widgetResponse struct {
	Status int    `json:"status,omitempty"`
	Type   string `json:"type,omitempty"`
	Body   []byte `json:"body,omitempty"`
	Error  string `json:"error,omitempty"`
	Denied string `json:"denied,omitempty"`
}

type widgetTraffic struct {
	mu      sync.Mutex
	widgets map[string]*widgetUsage
}

type widgetUsage struct {
	active int
	starts []time.Time
}

func (t *widgetTraffic) begin(key string, now time.Time) (func(), error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for name, usage := range t.widgets {
		for len(usage.starts) > 0 && now.Sub(usage.starts[0]) >= widgetFetchWindow {
			usage.starts = usage.starts[1:]
		}
		if usage.active == 0 && len(usage.starts) == 0 {
			delete(t.widgets, name)
		}
	}
	usage := t.widgets[key]
	if usage == nil {
		usage = &widgetUsage{}
		if t.widgets == nil {
			t.widgets = make(map[string]*widgetUsage)
		}
		t.widgets[key] = usage
	}
	if usage.active >= maxWidgetFetchActive {
		return nil, fmt.Errorf("a widget can have at most %d requests in progress", maxWidgetFetchActive)
	}
	if len(usage.starts) >= maxWidgetFetches {
		return nil, fmt.Errorf("a widget can make at most %d requests a minute", maxWidgetFetches)
	}
	usage.active++
	usage.starts = append(usage.starts, now)
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		usage.active--
	}, nil
}

func (a *chatAPI) handleWidgetFetch(w http.ResponseWriter, r *http.Request, projectID, chatID string, widget widgets.Widget) {
	w.Header().Set("Cache-Control", "no-store")
	if !interfaceRequest(r) {
		writeAPIError(w, http.StatusForbidden, errors.New("widget requests require the Solomon interface"))
		return
	}
	var request struct {
		URL string `json:"url"`
	}
	if err := decodeJSONBody(w, r, &request, 64<<10); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	sess, err := chatstore.ReadSession(projectID, chatID)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, err)
		return
	}
	key := projectID + "\x00" + chatID
	done, err := a.widgetTraffic.begin(key+"\x00"+widget.ID, time.Now())
	if err != nil {
		writeJSON(w, http.StatusOK, widgetResponse{Error: err.Error()})
		return
	}
	defer done()
	_, level := agentpermissions.ChatAccess(agentpermissions.Active(), sess.FileAccess, sess.WebAccess)
	response, err := fetchForWidget(webaccess.WithPolicy(r.Context(), level, a.webAccess.Approver(key)), widget, request.URL)
	if err != nil {
		response.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, response)
}

func fetchForWidget(ctx context.Context, widget widgets.Widget, address string) (widgetResponse, error) {
	cfg, err := config.LoadOptional()
	if err != nil {
		return widgetResponse{}, err
	}
	denied := ""
	check := func(request *http.Request, via []*http.Request) error {
		if len(via) > config.EffectiveWebFetchMaxRedirects(cfg) {
			return errors.New("HTTP redirect limit reached")
		}
		if networkhttp.CarriesSecretPlaceholder(request) {
			return errors.New("widgets cannot use saved secrets")
		}
		endpoint, ok := widget.EndpointFor(request.URL)
		if !ok {
			return fmt.Errorf("%s is not among the network endpoints of this widget", withoutQuery(request.URL))
		}
		if blocked, rule := webaccess.DomainBlocked(request.URL.Hostname(), config.EffectiveWebFetchBlockedDomains(cfg)); blocked {
			return fmt.Errorf("domain blocked (%s): %s", rule, request.URL.Host)
		}
		approval := webaccess.ForRequest(request, via)
		approval.Intent = "Widget: " + endpoint.Intent
		if widget.Title != "" {
			approval.Intent = fmt.Sprintf("Widget %q: %s", widget.Title, endpoint.Intent)
		}
		err := webaccess.Check(ctx, approval)
		if errors.Is(err, webaccess.ErrDenied) {
			denied = endpoint.URL
		}
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return widgetResponse{}, errors.New("a valid URL is required")
	}
	request = webaccess.TrackRedirects(request)
	request.Header.Set("User-Agent", config.EffectiveWebFetchUserAgent(cfg))
	if err := check(request, nil); err != nil {
		return widgetResponse{Denied: denied}, err
	}
	client := http.Client{Transport: widgetTransport, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		next.Header.Del("Referer")
		return check(next, via)
	}}
	response, err := client.Do(request)
	if err != nil {
		var failure *url.Error
		if errors.As(err, &failure) {
			err = failure.Err
		}
		return widgetResponse{Denied: denied}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxWidgetFetchBytes+1))
	if err != nil {
		return widgetResponse{}, err
	}
	if len(body) > maxWidgetFetchBytes {
		return widgetResponse{}, fmt.Errorf("the response is larger than %d MiB", maxWidgetFetchBytes>>20)
	}
	return widgetResponse{Status: response.StatusCode, Type: response.Header.Get("Content-Type"), Body: body}, nil
}

func withoutQuery(address *url.URL) string {
	return address.Scheme + "://" + address.Host + address.EscapedPath()
}
