package webbridge

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const socketEnv = "SOLOMON_WEB_SOCKET"
const DarwinProxyEnv = "SOLOMON_DARWIN_PROXY"

func StartBrowser(policy func() context.Context) (string, string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", nil, err
	}
	token := rand.Text()
	close := serve(listener, policy, token)
	return "http://" + listener.Addr().String() + "/request", token, close, nil
}

func AttachBrowser(cmd *exec.Cmd, policy func() context.Context) ([]string, func(), error) {
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		socket, close, err := startIsolated(cmd, policy, namespaceBrowser)
		if err != nil {
			return nil, nil, err
		}
		return []string{"SOLOMON_BROWSER_WEB_SOCKET=" + socket}, close, nil
	}
	endpoint, token, close, err := StartBrowser(policy)
	if err != nil {
		return nil, nil, err
	}
	return []string{"SOLOMON_BROWSER_WEB_GATEWAY=" + endpoint, "SOLOMON_BROWSER_WEB_TOKEN=" + token}, close, nil
}

func serve(listener net.Listener, policy func() context.Context, token string) func() {
	lifetime, cancel := context.WithCancel(context.Background())
	server := &http.Server{Handler: handler(lifetime, policy, token), MaxHeaderBytes: 32 << 10}
	go func() { _ = server.Serve(listener) }()
	return func() { cancel(); _ = server.Close(); _ = listener.Close() }
}

func startUnix(policy func() context.Context) (string, func(), error) {
	dir, err := os.MkdirTemp("", "sw-*")
	if err != nil {
		return "", nil, err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	dir = resolved
	socket := filepath.Join(dir, "request.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	close := serve(listener, policy, "")
	return socket, func() { close(); _ = os.RemoveAll(dir) }, nil
}

func RunRequest(ctx context.Context, args []string, out io.Writer) error {
	options := flag.NewFlagSet("web-request", flag.ContinueOnError)
	options.SetOutput(io.Discard)
	method := options.String("method", http.MethodGet, "HTTP method")
	bodyPath := options.String("data-file", "", "request body file")
	outputPath := options.String("output", "", "stream a GET response to a file")
	if err := options.Parse(args); err != nil {
		return err
	}
	if options.NArg() != 1 {
		return fmt.Errorf("usage: solomon web-request [-method METHOD] [-data-file FILE] [-output FILE] <HTTP(S) URL>")
	}
	target := options.Arg(0)
	if err := validateURL(target); err != nil {
		return err
	}
	socket := os.Getenv(socketEnv)
	if socket == "" {
		return fmt.Errorf("web-request requires a Solomon-managed process")
	}
	input := Request{Request: webaccess.Request{URL: target, Method: *method}, Follow: true}
	if *bodyPath != "" {
		file, err := os.Open(*bodyPath)
		if err != nil {
			return err
		}
		defer file.Close()
		input.Body, err = io.ReadAll(io.LimitReader(file, maxBody+1))
		if err != nil {
			return err
		}
		if len(input.Body) > maxBody {
			return fmt.Errorf("Web request body exceeds %d bytes", maxBody)
		}
	}
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	endpoint := "http://unix/request"
	if *outputPath != "" {
		if *method != http.MethodGet || *bodyPath != "" {
			return fmt.Errorf("-output requires GET without -data-file")
		}
		endpoint = "http://unix/download"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if *outputPath != "" {
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
			return fmt.Errorf("download failed (HTTP %d): %s", response.StatusCode, strings.TrimSpace(string(body)))
		}
		return saveDownload(*outputPath, response.Body)
	}
	var result Response
	if err := json.NewDecoder(io.LimitReader(response.Body, 2*maxBody)).Decode(&result); err != nil {
		return err
	}
	if result.Error != "" {
		return fmt.Errorf("%s", strings.TrimSpace(result.Error))
	}
	if result.Status < 200 || result.Status >= 300 {
		return fmt.Errorf("HTTP %d", result.Status)
	}
	_, err = out.Write(result.Body)
	return err
}

func Gateway(ctx context.Context) (string, func(), error) {
	if !webaccess.Managed(ctx) {
		return "", func() {}, nil
	}
	return startUnix(func() context.Context { return ctx })
}

func saveDownload(destination string, body io.Reader) error {
	file, err := os.CreateTemp(filepath.Dir(destination), ".solomon-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, copyErr := io.Copy(file, body)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), destination)
}
