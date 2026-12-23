package profiling

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/pprof"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	RoutePrefix = "/__solomon/pprof/"

	DefaultDuration = 30 * time.Second
	MaxDuration     = 5 * time.Minute

	blockRateNanoseconds = 10_000
	mutexFraction        = 1
)

var (
	timedKinds    = []string{"cpu", "locks", "block", "mutex"}
	snapshotKinds = []string{"heap", "allocs", "goroutine"}
	captureLock   sync.Mutex
)

func Kinds() []string { return slices.Concat(timedKinds, snapshotKinds) }

func Timed(kind string) bool { return slices.Contains(timedKinds, kind) }

func ValidateDuration(duration time.Duration) error {
	if duration < time.Second || duration > MaxDuration || duration%time.Second != 0 {
		return fmt.Errorf("profile duration must be a whole number of seconds from 1s to %s", MaxDuration)
	}
	return nil
}

func Serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	kind := r.PathValue("kind")
	if !slices.Contains(Kinds(), kind) {
		writeError(w, http.StatusNotFound, "unknown profile, expected one of: "+strings.Join(Kinds(), ", "))
		return
	}
	requested := r.URL.Query().Get("seconds")
	if !Timed(kind) {
		if requested != "" {
			writeError(w, http.StatusBadRequest, kind+" is a snapshot and does not accept seconds")
			return
		}
		query := url.Values{}
		if kind == "heap" {
			query.Set("gc", "1")
		}
		pprof.Handler(kind).ServeHTTP(w, withQuery(r, query))
		return
	}
	duration := DefaultDuration
	if requested != "" {
		seconds, err := strconv.ParseInt(requested, 10, 32)
		if err != nil {
			writeError(w, http.StatusBadRequest, "seconds must be a whole number")
			return
		}
		duration = time.Duration(seconds) * time.Second
	}
	if err := ValidateDuration(duration); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !captureLock.TryLock() {
		writeError(w, http.StatusConflict, "another timed profile is being captured, retry when it ends")
		return
	}
	defer captureLock.Unlock()
	timed := withQuery(r, url.Values{"seconds": {strconv.Itoa(int(duration.Seconds()))}})
	switch kind {
	case "cpu":
		pprof.Profile(w, timed)
	case "block":
		defer enableBlock()()
		pprof.Handler(kind).ServeHTTP(w, timed)
	case "mutex":
		defer enableMutex()()
		pprof.Handler(kind).ServeHTTP(w, timed)
	case "locks":
		serveLocks(w, timed)
	}
}

func withQuery(r *http.Request, query url.Values) *http.Request {
	clone := r.Clone(r.Context())
	clone.URL.RawQuery = query.Encode()
	clone.Form = nil
	return clone
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
