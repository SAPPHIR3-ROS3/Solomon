package profiling

import (
	"bytes"
	"net/http"
	"net/http/pprof"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	KindHeader = "X-Solomon-Profile"

	minimumMutexCoverage = 0.8
)

type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedResponse) Header() http.Header { return b.header }

func (b *bufferedResponse) WriteHeader(status int) { b.status = status }

func (b *bufferedResponse) Write(data []byte) (int, error) { return b.body.Write(data) }

func serveLocks(w http.ResponseWriter, r *http.Request) {
	defer enableBlock()()
	defer enableMutex()()
	waited, held := lockDelay(runtime.BlockProfile), lockDelay(runtime.MutexProfile)
	responses := map[string]*bufferedResponse{}
	var captures sync.WaitGroup
	for _, kind := range []string{"mutex", "block"} {
		response := &bufferedResponse{header: http.Header{}, status: http.StatusOK}
		responses[kind] = response
		request := r.Clone(r.Context())
		captures.Go(func() { pprof.Handler(kind).ServeHTTP(response, request) })
	}
	captures.Wait()
	waited, held = lockDelay(runtime.BlockProfile)-waited, lockDelay(runtime.MutexProfile)-held
	kind := "mutex"
	if float64(held) < float64(waited)*minimumMutexCoverage {
		kind = "block"
	}
	chosen := responses[kind]
	for name, values := range chosen.header {
		w.Header()[name] = values
	}
	w.Header().Set(KindHeader, kind)
	w.WriteHeader(chosen.status)
	_, _ = w.Write(chosen.body.Bytes())
}

func enableBlock() func() {
	runtime.SetBlockProfileRate(blockRateNanoseconds)
	ensureBaseline(runtime.BlockProfile)
	return func() { runtime.SetBlockProfileRate(0) }
}

func enableMutex() func() {
	previous := runtime.SetMutexProfileFraction(mutexFraction)
	ensureBaseline(runtime.MutexProfile)
	return func() { runtime.SetMutexProfileFraction(previous) }
}

func ensureBaseline(read func([]runtime.BlockProfileRecord) (int, bool)) {
	for count, _ := read(nil); count == 0; count, _ = read(nil) {
		contendBriefly()
	}
}

func contendBriefly() {
	var lock sync.Mutex
	var waiter sync.WaitGroup
	lock.Lock()
	waiter.Go(func() {
		lock.Lock()
		defer lock.Unlock()
	})
	time.Sleep(time.Millisecond)
	lock.Unlock()
	waiter.Wait()
}

func lockDelay(read func([]runtime.BlockProfileRecord) (int, bool)) int64 {
	count, _ := read(nil)
	var records []runtime.BlockProfileRecord
	for complete := false; !complete; {
		records = make([]runtime.BlockProfileRecord, count+64)
		count, complete = read(records)
	}
	var total int64
	for _, record := range records[:count] {
		if isLockStack(record.Stack()) {
			total += record.Cycles
		}
	}
	return total
}

func isLockStack(stack []uintptr) bool {
	frames := runtime.CallersFrames(stack)
	for {
		frame, more := frames.Next()
		name := strings.TrimPrefix(frame.Function, "internal/")
		if strings.HasPrefix(name, "sync.(*Mutex).") || strings.HasPrefix(name, "sync.(*RWMutex).") {
			return true
		}
		if !more || !strings.HasPrefix(name, "sync.") && !strings.HasPrefix(name, "runtime.") {
			return false
		}
	}
}
