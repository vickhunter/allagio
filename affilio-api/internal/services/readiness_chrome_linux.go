package services

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	renderResourceLimit = 64
	renderResourceBytes = 4 * 1024 * 1024
	renderBytesLimit    = 8 * 1024 * 1024
)

var renderSlots = make(chan struct{}, 2)

type readinessChrome struct {
	binary string
	probe  ReadinessEngine
}

func NewReadinessChrome(binary string) ReadinessRenderer {
	if !filepath.IsAbs(binary) {
		return nil
	}
	return &readinessChrome{binary: binary}
}

func (r *readinessChrome) Render(parent context.Context, rawURL string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, readinessRenderTimeout)
	defer cancel()
	select {
	case renderSlots <- struct{}{}:
		defer func() { <-renderSlots }()
	default:
		return "", errors.New("readiness renderer is busy")
	}
	if err := r.probe.hostAllowed(ctx, rawURL); err != nil {
		return "", err
	}
	profile, err := os.MkdirTemp("", "allagio-readiness-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(profile)
	chromeInput, send, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer chromeInput.Close()
	defer send.Close()
	receive, chromeOutput, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer receive.Close()
	defer chromeOutput.Close()
	cmd := exec.CommandContext(ctx, r.binary,
		"--headless", "--remote-debugging-pipe", "--user-data-dir="+profile,
		"--no-first-run", "--disable-background-networking", "--disable-extensions",
		"--disable-component-update", "--disable-sync", "--disable-dev-shm-usage",
		"--no-proxy-server", "about:blank")
	cmd.Env = []string{"HOME=" + profile, "PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	cmd.ExtraFiles = []*os.File{chromeInput, chromeOutput}
	// Chromium never gets a routable network interface, including in workers.
	// Only intercepted requests use the parent process's public-only transport.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true, Cloneflags: syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET | syscall.CLONE_NEWPID,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: os.Getuid(), HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: os.Getgid(), HostID: os.Getgid(), Size: 1}},
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	if err := cmd.Start(); err != nil {
		return "", err
	}
	defer func() {
		_ = cmd.Cancel()
		_ = cmd.Wait()
	}()
	_ = chromeInput.Close()
	_ = chromeOutput.Close()
	reader := bufio.NewScanner(receive)
	reader.Buffer(make([]byte, 4096), 4*readinessBodyLimit)
	reader.Split(splitChromeMessage)
	client := r.probe.httpClient()
	defer client.CloseIdleConnections()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	p := chromePipe{input: send, output: reader, ctx: ctx, probe: &r.probe, client: client}
	if err := p.call("Browser.setDownloadBehavior", kv{"behavior": "deny"}, nil); err != nil {
		return "", err
	}
	var target struct{ TargetID string }
	if err := p.call("Target.createTarget", kv{"url": "about:blank"}, &target); err != nil {
		return "", err
	}
	var attached struct{ SessionID string }
	if err := p.call("Target.attachToTarget", kv{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return "", err
	}
	p.session = attached.SessionID
	if err := p.call("Network.setBypassServiceWorker", kv{"bypass": true}, nil); err != nil {
		return "", err
	}
	if err := p.call("Fetch.enable", kv{}, nil); err != nil {
		return "", err
	}
	var navigated struct{ ErrorText string }
	if err := p.call("Page.navigate", kv{"url": rawURL}, &navigated); err != nil {
		return "", err
	}
	if navigated.ErrorText != "" {
		return "", errors.New("readiness browser navigation failed")
	}
	var previous string
	for {
		var evaluated struct {
			Result struct {
				Value string
			}
		}
		expression := `(() => {
			const status = performance.getEntriesByType("navigation")[0]?.responseStatus;
			return document.readyState === "complete" && /^https?:$/.test(location.protocol) &&
			status >= 200 && status < 300 &&
			document.documentElement && document.documentElement.outerHTML.length <= 524288
			? document.documentElement.outerHTML : "";
		})()`
		if err := p.call("Runtime.evaluate", kv{"expression": expression, "returnByValue": true}, &evaluated); err != nil {
			return "", err
		}
		body := evaluated.Result.Value
		if len(body) <= readinessBodyLimit && body != "" && body == previous &&
			(!looksLikeAppShell(fetchedPage{OK: true, Body: body}) || pageHasCheckoutAction(body)) {
			return body, nil
		}
		previous = body
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
}

func splitChromeMessage(data []byte, _ bool) (int, []byte, error) {
	for i, b := range data {
		if b == 0 {
			return i + 1, data[:i], nil
		}
	}
	return 0, nil, nil
}

type kv map[string]any

type chromePipe struct {
	input    *os.File
	output   *bufio.Scanner
	ctx      context.Context
	probe    *ReadinessEngine
	client   *http.Client
	session  string
	id       int
	requests int
	bytes    int
}

func (p *chromePipe) send(method string, params kv) (int, error) {
	p.id++
	message := kv{"id": p.id, "method": method, "params": params}
	if p.session != "" {
		message["sessionId"] = p.session
	}
	data, err := json.Marshal(message)
	if err == nil {
		_, err = p.input.Write(append(data, 0))
	}
	return p.id, err
}

func (p *chromePipe) call(method string, params kv, result any) error {
	id, err := p.send(method, params)
	if err != nil {
		return err
	}
	for p.output.Scan() {
		var msg struct {
			ID     int
			Method string
			Result json.RawMessage
			Error  json.RawMessage
			Params json.RawMessage
		}
		if err := json.Unmarshal(p.output.Bytes(), &msg); err != nil {
			return err
		}
		if msg.Method == "Fetch.requestPaused" {
			if err := p.intercept(msg.Params); err != nil {
				return err
			}
		}
		if msg.ID == id {
			if len(msg.Error) != 0 {
				return errors.New("readiness browser rejected " + method)
			}
			if result != nil {
				return json.Unmarshal(msg.Result, result)
			}
			return nil
		}
	}
	if err := p.ctx.Err(); err != nil {
		return err
	}
	return errors.New("readiness browser closed its debugging pipe")
}

func (p *chromePipe) intercept(params json.RawMessage) error {
	var event struct {
		RequestID string
		Request   struct {
			URL     string
			Method  string
			Headers map[string]string
		}
	}
	if err := json.Unmarshal(params, &event); err != nil {
		return err
	}
	p.requests++
	result, ok := p.fetch(event.Request.URL, event.Request.Method, event.Request.Headers)
	if !ok {
		_, err := p.send("Fetch.failRequest", kv{"requestId": event.RequestID, "errorReason": "BlockedByClient"})
		return err
	}
	result["requestId"] = event.RequestID
	_, err := p.send("Fetch.fulfillRequest", result)
	return err
}

func (p *chromePipe) fetch(rawURL, method string, headers map[string]string) (kv, bool) {
	if p.requests > renderResourceLimit || p.bytes >= renderBytesLimit ||
		(method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions) {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(p.ctx, 2*time.Second)
	defer cancel()
	if !p.allowedURL(ctx, rawURL) {
		return nil, false
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, false
	}
	for name, value := range headers {
		switch strings.ToLower(name) {
		case "accept", "accept-language", "access-control-request-headers", "access-control-request-method",
			"apikey", "authorization", "origin", "referer", "user-agent":
			req.Header.Set(name, value)
		}
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		next, err := resp.Location()
		if err != nil || !p.allowedURL(ctx, next.String()) {
			return nil, false
		}
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Disposition")), "attachment") {
		return nil, false
	}
	limit := min(renderResourceBytes, renderBytesLimit-p.bytes)
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	p.bytes += len(body)
	if err != nil || len(body) > limit {
		return nil, false
	}
	responseHeaders := []kv{}
	for name, values := range resp.Header {
		switch strings.ToLower(name) {
		case "content-length", "transfer-encoding", "connection", "upgrade":
			continue
		}
		for _, value := range values {
			responseHeaders = append(responseHeaders, kv{"name": name, "value": value})
		}
	}
	return kv{"responseCode": resp.StatusCode, "responseHeaders": responseHeaders, "body": base64.StdEncoding.EncodeToString(body)}, true
}

func (p *chromePipe) allowedURL(ctx context.Context, rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && (u.Port() == "" || u.Port() == "80" || u.Port() == "443") &&
		p.probe.hostAllowed(ctx, rawURL) == nil
}
