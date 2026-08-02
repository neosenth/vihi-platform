package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

const shutdownGrace = 9 * time.Second

var logMu sync.Mutex

func logf(proc, format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	fmt.Fprintf(os.Stdout, "["+proc+"] "+format+"\n", args...)
}

type child struct {
	proc Proc
	cmd  *exec.Cmd
	done chan struct{} // closed after Wait() returns
}

type exitEvent struct {
	name string
	err  error
}

type manager struct {
	mu       sync.Mutex
	children []*child
	exits    chan exitEvent
}

func (m *manager) start(p Proc) bool {
	if _, err := exec.LookPath(p.Cmd[0]); err != nil {
		if p.Optional {
			logf("supervisor", "WARN skipping optional process %s: %v", p.Name, err)
			return false
		}
		logf("supervisor", "FATAL process %s unavailable: %v", p.Name, err)
		m.exits <- exitEvent{p.Name, err}
		return false
	}
	c, err := m.launch(p)
	if err != nil {
		logf("supervisor", "FATAL failed to start %s: %v", p.Name, err)
		m.exits <- exitEvent{p.Name, err}
		return false
	}
	logf("supervisor", "started %s (pid %d)", p.Name, c.cmd.Process.Pid)
	return true
}

func (m *manager) launch(p Proc) (*child, error) {
	argv := make([]string, len(p.Cmd))
	for i, a := range p.Cmd {
		argv[i] = expand(a)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = p.Dir
	cmd.Env = buildEnv(p)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	var pumps sync.WaitGroup
	pumps.Add(2)
	go func() { defer pumps.Done(); pump(p.Name, stdout) }()
	go func() { defer pumps.Done(); pump(p.Name, stderr) }()

	c := &child{proc: p, cmd: cmd, done: make(chan struct{})}
	m.mu.Lock()
	m.children = append(m.children, c)
	m.mu.Unlock()

	go func() {
		pumps.Wait()
		err := cmd.Wait()
		close(c.done)
		m.exits <- exitEvent{p.Name, err}
	}()
	return c, nil
}

// stopAll SIGTERMs every child process group, waits up to shutdownGrace, then
// SIGKILLs whatever is left.
func (m *manager) stopAll() {
	m.mu.Lock()
	list := append([]*child(nil), m.children...)
	m.mu.Unlock()

	for _, c := range list {
		if c.cmd.Process == nil {
			continue
		}
		select {
		case <-c.done:
			continue
		default:
		}
		if err := syscall.Kill(-c.cmd.Process.Pid, syscall.SIGTERM); err != nil {
			_ = c.cmd.Process.Signal(syscall.SIGTERM)
		}
	}

	deadline := time.After(shutdownGrace)
	allDone := make(chan struct{})
	go func() {
		for _, c := range list {
			<-c.done
		}
		close(allDone)
	}()
	select {
	case <-allDone:
		logf("supervisor", "all children exited")
	case <-deadline:
		logf("supervisor", "grace period elapsed; SIGKILL")
		for _, c := range list {
			if c.cmd.Process == nil {
				continue
			}
			select {
			case <-c.done:
			default:
				_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
			}
		}
	}
}

func runServe() int {
	logf("supervisor", "MODE=serve pid=%d", os.Getpid())

	procs := Processes()
	m := &manager{exits: make(chan exitEvent, len(procs)+4)}

	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)

	// --- infra stage: nats + valkey ---------------------------------------
	var waits []string
	for _, p := range procs {
		if p.Stage != stageInfra {
			continue
		}
		if m.start(p) && p.ReadyTCP != "" {
			waits = append(waits, p.ReadyTCP)
		}
	}
	for _, addr := range waits {
		if err := waitTCP(addr, 30*time.Second); err != nil {
			logf("supervisor", "FATAL infra not ready: %v", err)
			m.stopAll()
			return 1
		}
		logf("supervisor", "infra ready: %s", addr)
	}

	// NATS stream/consumer bootstrap (generated separately into /app/nats).
	if code := runNatsBootstrap(); code != 0 {
		m.stopAll()
		return code
	}

	// --- app stage ---------------------------------------------------------
	for _, p := range procs {
		if p.Stage == stageApp {
			m.start(p)
		}
	}

	// --- internal http (tick) ---------------------------------------------
	go serveInternal()

	// --- edge stage: caddy -------------------------------------------------
	for _, p := range procs {
		if p.Stage == stageEdge {
			m.start(p)
		}
	}

	select {
	case sig := <-sigs:
		logf("supervisor", "received %s; shutting down", sig)
		m.stopAll()
		return 0
	case ev := <-m.exits:
		if ev.err != nil {
			logf("supervisor", "process %s exited: %v — recycling instance", ev.name, ev.err)
		} else {
			logf("supervisor", "process %s exited cleanly — recycling instance", ev.name)
		}
		m.stopAll()
		return 1
	}
}

func pump(name string, r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		logMu.Lock()
		fmt.Fprintf(os.Stdout, "[%s] %s\n", name, sc.Text())
		logMu.Unlock()
	}
}

func waitTCP(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s", addr)
}

// runNatsBootstrap executes /app/nats/bootstrap.sh once nats-server is up.
// The script is generated from the service catalog (10 streams, ~37 durables).
// Failure is fatal only when NATS_BOOTSTRAP_REQUIRED=true.
func runNatsBootstrap() int {
	const script = "/app/nats/bootstrap.sh"
	if _, err := os.Stat(script); err != nil {
		logf("nats-bootstrap", "WARN %s not present; skipping stream bootstrap", script)
		return 0
	}
	cmd := exec.Command("/bin/sh", script)
	cmd.Dir = "/app/nats"
	cmd.Env = buildEnv(Proc{Name: "nats-bootstrap", Env: map[string]string{
		"NATS_URL":        "${NATS_URL:-nats://127.0.0.1:4222}",
		"NATS_AUTH_TOKEN": "${NATS_AUTH_TOKEN}",
		"NATS_BIN":        "/usr/local/bin/nats",
	}})
	out, err := cmd.CombinedOutput()
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		logf("nats-bootstrap", "%s", sc.Text())
	}
	if err != nil {
		logf("nats-bootstrap", "ERROR bootstrap failed: %v", err)
		if os.Getenv("NATS_BOOTSTRAP_REQUIRED") == "true" {
			return 1
		}
	} else {
		logf("nats-bootstrap", "streams/consumers ready")
	}
	return 0
}

// serveInternal exposes the Cloud Scheduler tick endpoint (and a tiny status
// page) on 127.0.0.1:8099; caddy proxies /internal/tick here.
//
// Cloud Run bills request-based CPU: holding this request open for ~20s gives
// the in-container NATS consumers, outbox drains and hold-expiry sweeps a CPU
// window on every scheduler interval. See SERVERLESS_MIGRATION_PLAN Phase 3.3.
func serveInternal() {
	holdSec := 20
	if v := os.Getenv("TICK_HOLD_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 240 {
			holdSec = n
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/internal/tick", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		select {
		case <-time.After(time.Duration(holdSec) * time.Second):
		case <-r.Context().Done():
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "tick held %s\n", time.Since(start).Round(time.Millisecond))
	})
	mux.HandleFunc("/internal/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		for _, p := range Processes() {
			fmt.Fprintf(w, "%s\t%s\t%v\n", p.Name, p.Stage, p.Cmd)
		}
	})
	srv := &http.Server{Addr: "127.0.0.1:8099", Handler: mux}
	if err := srv.ListenAndServe(); err != nil {
		logf("supervisor", "internal http server stopped: %v", err)
	}
}
