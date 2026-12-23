package profiling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
)

var ErrUnsupported = errors.New("the running Solomon daemon does not support profiling")

func Fetch(ctx context.Context, daemonURL, kind string, duration time.Duration) ([]byte, string, error) {
	address := strings.TrimRight(daemonURL, "/") + RoutePrefix + kind
	if Timed(kind) {
		address += "?seconds=" + strconv.Itoa(int(duration.Seconds()))
	}
	ctx, cancel := context.WithTimeout(ctx, duration+time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", err
	}
	client := &http.Client{Transport: networkhttp.NewDefaultTransport(), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, "", fmt.Errorf("read %s profile: %w", kind, err)
	}
	if response.StatusCode == http.StatusNotFound {
		return nil, "", ErrUnsupported
	}
	if response.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &failure) != nil || failure.Error == "" {
			failure.Error = strings.TrimSpace(string(data))
		}
		return nil, "", fmt.Errorf("capture %s profile: %s: %s", kind, response.Status, failure.Error)
	}
	if len(data) < 2 || data[0] != 0x1f || data[1] != 0x8b {
		return nil, "", fmt.Errorf("capture %s profile: the daemon returned an incomplete profile", kind)
	}
	if captured := response.Header.Get(KindHeader); captured != "" {
		kind = captured
	}
	return data, kind, nil
}
