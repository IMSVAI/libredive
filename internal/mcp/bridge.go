package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func enabledRoles() (bool, bool) {
	enabled := func(role string) bool {
		data, err := os.ReadFile(filepath.Join(stateDir(), role+".json"))
		var cfg struct{ Mode string }
		return err == nil && json.Unmarshal(data, &cfg) == nil && (cfg.Mode == "harness" || role == "interface" && cfg.Mode == "api")
	}
	return enabled("advisor"), enabled("interface")
}
func RoleTools(role string) []object {
	list := tools()
	field := object{"type": "string"}
	add := func(name, desc string, input object) {
		list = append(list, object{"name": name, "description": desc, "inputSchema": input})
	}
	switch role {
	case "main":
		advisor, screen := enabledRoles()
		if !advisor && !screen {
			return list
		}
		if advisor {
			add("ask_advisor", "Queue a difficult question. The answer arrives as a follow-up turn.", schema(object{"message": field}, "message"))
		}
		if screen {
			add("ask_interface", "Queue a desktop task with a fresh screenshot. Choose fresh for isolation or keep for consecutive steps.", schema(object{"message": field, "context": choices("keep", "fresh")}, "message", "context"))
		}
		add("request_status", "Check your request position and total queue length.", schema(object{"requestId": field}, "requestId"))
	case "advisor", "interface":
		if role == "advisor" {
			list = nil
		}
		add("send_to_main", "Submit the final result for this request and end your turn.", schema(object{"requestId": field, "message": field}, "requestId", "message"))
	}
	return list
}

type Device struct{ desktop }

func NewDevice(dir string) *Device { return &Device{desktop{dir: dir}} }
func (d *Device) Close()           { d.close() }
func (d *Device) Call(name string, a object) ([]object, error) {
	for _, t := range tools() {
		if name == t["name"] {
			if err := validate(t["inputSchema"].(object), a); err != nil {
				return nil, err
			}
			return d.call(name, a)
		}
	}
	return nil, errors.New("unknown desktop tool")
}

type Dispatch func(token, tool string, args object) (object, error)
type invocation struct {
	Token, Tool string
	Args        object
}
type response struct {
	Result object
	Error  string
}

const pipePrefix = `\\.\pipe\libredive-role-`

func Listen(id string, dispatch Dispatch) (io.Closer, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	l, err := winio.ListenPipe(pipePrefix+id, &winio.PipeConfig{InputBufferSize: 65536, OutputBufferSize: 65536, SecurityDescriptor: "D:P(A;;GA;;;" + user.User.Sid.String() + ")"})
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.SetDeadline(time.Now().Add(5 * time.Second))
				var q invocation
				if json.NewDecoder(io.LimitReader(c, 256<<10)).Decode(&q) != nil {
					return
				}
				out, err := dispatch(q.Token, q.Tool, q.Args)
				r := response{Result: out}
				if err != nil {
					r.Error = err.Error()
				}
				json.NewEncoder(c).Encode(r)
			}(conn)
		}
	}()
	return l, nil
}
func (d *desktop) invoke(tool string, a object) ([]object, error) {
	switch tool {
	case "ask_advisor", "ask_interface", "request_status", "send_to_main":
	default:
		return d.call(tool, a)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := winio.DialPipeContext(ctx, pipePrefix+os.Getenv("LIBREDIVE_PIPE"))
	if err != nil {
		return nil, errors.New("Libredive is unavailable")
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	var r response
	if err := json.NewEncoder(c).Encode(invocation{os.Getenv("LIBREDIVE_ROUTE"), tool, a}); err != nil {
		return nil, errors.New("request write failed")
	}
	if err := json.NewDecoder(io.LimitReader(c, 65536)).Decode(&r); err != nil {
		return nil, err
	}
	if r.Error != "" {
		return nil, errors.New(r.Error)
	}
	raw, _ := json.Marshal(r.Result)
	return []object{message(string(raw))}, nil
}
