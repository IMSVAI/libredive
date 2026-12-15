// Package vncserver runs UltraVNC's winvnc.exe as a user application that
// accepts connections from this computer only, with a password made fresh
// for each start.
package vncserver

import (
	"context"
	"crypto/des"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Info is how a client reaches the running server. It is written to
// vnc.json in the state directory for the MCP process to read.
type Info struct {
	Addr     string `json:"addr"`
	Password string `json:"password"`
	PID      int    `json:"pid"`
}

// Server is a running winvnc.exe.
type Server struct {
	Info
	process *os.Process
	dir     string
}

// Start writes ultravnc.ini into stateDir and starts winvncPath with it.
// The server listens on 127.0.0.1 only (LoopbackOnly) on a free port.
func Start(ctx context.Context, winvncPath, stateDir string) (*Server, error) {
	return StartWith(ctx, winvncPath, stateDir, func(path string, args ...string) (*os.Process, error) {
		cmd := exec.Command(path, args...)
		cmd.Dir = filepath.Dir(path)
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return cmd.Process, nil
	})
}

// StartWith lets the GUI place winvnc in its job before it starts running.
func StartWith(ctx context.Context, winvncPath, stateDir string, launch func(string, ...string) (*os.Process, error)) (*Server, error) {
	stateDir, err := filepath.Abs(stateDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, err
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	password, err := randomPassword()
	if err != nil {
		return nil, err
	}
	ini := filepath.Join(stateDir, "ultravnc.ini")
	if err := os.WriteFile(ini, []byte(iniFile(port, password)), 0o600); err != nil {
		return nil, err
	}
	process, err := launch(winvncPath, "-config", ini, "-run")
	if err != nil {
		return nil, fmt.Errorf("start winvnc: %w", err)
	}
	s := &Server{Info: Info{Addr: fmt.Sprintf("127.0.0.1:%d", port), Password: password, PID: process.Pid}, process: process, dir: stateDir}
	exited := make(chan error, 1)
	go func() { _, err := process.Wait(); exited <- err }()

	deadline := time.Now().Add(15 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", s.Addr, 300*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		select {
		case err := <-exited:
			return nil, fmt.Errorf("winvnc exited before listening: %v", err)
		case <-ctx.Done():
			s.Stop()
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			s.Stop()
			return nil, errors.New("winvnc did not start listening within 15s")
		}
	}
	if err := WriteInfo(stateDir, s.Info); err != nil {
		s.Stop()
		return nil, err
	}
	return s, nil
}

// Stop ends winvnc and removes the connection file.
func (s *Server) Stop() {
	os.Remove(filepath.Join(s.dir, "vnc.json"))
	if s.process != nil {
		s.process.Kill()
	}
}

// WriteInfo saves the connection details for other libredive processes.
func WriteInfo(stateDir string, info Info) error {
	b, err := json.Marshal(info)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(stateDir, "vnc.json"), b, 0o600)
}

// ReadInfo loads what WriteInfo saved.
func ReadInfo(stateDir string) (Info, error) {
	var info Info
	b, err := os.ReadFile(filepath.Join(stateDir, "vnc.json"))
	if err != nil {
		return info, fmt.Errorf("VNC server is not running (no vnc.json): %w", err)
	}
	return info, json.Unmarshal(b, &info)
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// randomPassword is 8 characters: VNC authentication uses only the first 8.
func randomPassword() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}

// obfuscate stores a password the way UltraVNC's ini expects: DES with the
// fixed VNC key, written by WritePrivateProfileStruct (hex bytes followed by
// a one-byte additive checksum).
func obfuscate(password string) string {
	fixed := []byte{23, 82, 107, 6, 35, 78, 88, 7}
	key := make([]byte, 8)
	for i, b := range fixed {
		key[i] = reverseBits(b)
	}
	block, _ := des.NewCipher(key)
	plain := make([]byte, 8)
	copy(plain, password)
	enc := make([]byte, 8)
	block.Encrypt(enc, plain)
	var sum byte
	for _, b := range enc {
		sum += b
	}
	return strings.ToUpper(hex.EncodeToString(append(enc, sum)))
}

func reverseBits(b byte) byte {
	var r byte
	for i := 0; i < 8; i++ {
		r = r<<1 | b&1
		b >>= 1
	}
	return r
}

// debugLines turns on winvnc's log file in LIBREDIVE_VNC_DEBUG (a directory).
func debugLines() string {
	dir := os.Getenv("LIBREDIVE_VNC_DEBUG")
	if dir == "" {
		return "DebugMode=0"
	}
	return "DebugMode=2\r\nDebugLevel=10\r\npath=" + dir
}

func iniFile(port int, password string) string {
	lines := []string{
		"[ultravnc]",
		"passwd=" + obfuscate(password),
		"[admin]",
		"UseRegistry=0",
		"SocketConnect=1",
		"HTTPConnect=0",
		"AutoPortSelect=0",
		fmt.Sprintf("PortNumber=%d", port),
		"LoopbackOnly=1",
		"AllowLoopback=1",
		"AuthRequired=1",
		"InputsEnabled=1",
		"LocalInputsDisabled=0",
		"EnableUnicodeInput=1",
		"EnableJapInput=0",
		"FileTransferEnabled=0",
		"BlankMonitorEnabled=0",
		"RemoveWallpaper=0",
		"DisableTrayIcon=1",
		"QuerySetting=2",
		"QueryAccept=0",
		"MSLogonRequired=0",
		"NewMSLogon=0",
		"UseDSMPlugin=0",
		"AllowShutdown=0",
		"AllowProperties=0",
		"AllowEditClients=0",
		"FrameEnabled=0",
		"NotificationEnabled=0",
		debugLines(),
		"[poll]",
		"TurboMode=1",
		"PollFullScreen=1",
		"EnableDriver=0",
		"EnableHook=1",
		"MaxCpu2=100",
		"MaxFPS=25",
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}
