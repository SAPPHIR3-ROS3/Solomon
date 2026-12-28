package delivery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhealth"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
)

const endpoint = "https://solomon-reports.sapphir3ros3.workers.dev/reports"

var destination = endpoint

const attemptTime = 15 * time.Second

var client = &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: attemptTime}
var clientWithoutPolicy = &http.Client{Timeout: attemptTime}
var repair = func(ctx context.Context, failure error) {
	networkhealth.SystemChecks().Diagnose(ctx, failure, "", true)
}

type Outcome struct {
	Saved  bool
	Reason error
}

type rejection string

func (r rejection) Error() string { return "report was rejected: " + string(r) }

func SetDestinationForTest(target string) func() {
	previous := destination
	destination = target
	return func() { destination = previous }
}

func Deliver(ctx context.Context, payload []byte) (Outcome, error) {
	path, saveErr := save(payload)
	err := post(ctx, payload)
	if err != nil && ctx.Err() == nil {
		var rejected rejection
		if !errors.As(err, &rejected) {
			repair(ctx, err)
			client.CloseIdleConnections()
		}
		err = post(ctx, payload)
	}
	if err == nil {
		discard(path)
		others, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		Flush(others)
		return Outcome{}, nil
	}
	if saveErr != nil {
		return Outcome{}, fmt.Errorf("%w; it could not be saved for later either: %v", err, saveErr)
	}
	return Outcome{Saved: true, Reason: err}, nil
}

func post(ctx context.Context, payload []byte) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, destination, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	sender := client
	if _, err := networkpolicy.Read(); err != nil {
		sender = clientWithoutPolicy
	}
	response, err := sender.Do(request)
	if err != nil {
		return fmt.Errorf("unable to send report: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return rejection(response.Status)
	}
	return nil
}
