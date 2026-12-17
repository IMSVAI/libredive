// Package mcp serves local desktop tools over newline-delimited JSON-RPC.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

type object = map[string]any

func schema(fields object, required ...string) object {
	s := object{"type": "object", "properties": fields, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}
func choices(v ...string) object { return object{"type": "string", "enum": v} }
func number(lo, hi int) object   { return object{"type": "integer", "minimum": lo, "maximum": hi} }
func tools() []object {
	xy := number(0, 1279)
	y := number(0, 719)
	pt := schema(object{"x": xy, "y": y}, "x", "y")
	button := choices("left", "middle", "right")
	str := object{"type": "string"}
	var list []object
	add := func(name, description string, input object) {
		list = append(list, object{"name": name, "description": description, "inputSchema": input})
	}
	shot := object{"format": choices("jpeg", "png")}
	if multiDisplay {
		// Only where screens can be chosen, so other schemas stay as they were.
		shot["display"] = number(0, 15)
	}
	add("screenshot", "Capture the local desktop, fitted to 1280x720. Use returned image pixels for all pointer tools."+displayHint, schema(shot))

	add("move", "Move to screenshot pixels.", pt)
	add("click", "Click at screenshot pixels. Defaults to a single left click.", schema(object{"x": xy, "y": y, "button": button, "count": number(1, 3), "modifiers": object{"type": "array", "items": choices("ctrl", "alt", "shift", "win")}}, "x", "y"))
	add("scroll", "Scroll by wheel notches at screenshot pixels.", schema(object{"x": xy, "y": y, "amount": number(1, 50), "direction": choices("up", "down", "left", "right")}, "x", "y", "direction"))
	add("drag", "Drag between screenshot pixels.", schema(object{"from": pt, "to": pt, "button": button, "duration_ms": number(0, 10000), "steps": number(1, 200)}, "from", "to"))
	add("press_key", "Tap a key or chord, e.g. ctrl+shift+esc.", schema(object{"keys": str}, "keys"))
	add("type_text", "Type Unicode by default. Scancode uses US keys and Korean two-set IME. Clipboard pastes and restores prior text only.", schema(object{"text": str, "mode": choices("unicode", "clipboard", "scancode"), "ime": choices("english", "korean"), "toggle": choices("hangul", "right_alt"), "key_delay_ms": number(0, 1000)}, "text"))
	add("clipboard_get", "Read current clipboard text.", schema(object{}))
	add("clipboard_set", "Replace clipboard with UTF-8 text.", schema(object{"text": str}, "text"))
	return list
}

func validate(s object, v any) error {
	switch s["type"] {
	case "object":
		m, ok := v.(object)
		if !ok {
			return fmt.Errorf("expected object")
		}
		req, _ := s["required"].([]string)
		for _, k := range req {
			if _, ok := m[k]; !ok {
				return fmt.Errorf("missing %s", k)
			}
		}
		props := s["properties"].(object)
		for k, val := range m {
			sub, ok := props[k].(object)
			if !ok {
				return fmt.Errorf("unknown argument %s", k)
			}
			if err := validate(sub, val); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			return fmt.Errorf("expected array")
		}
		for _, x := range a {
			if err := validate(s["items"].(object), x); err != nil {
				return err
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("expected string")
		}
		if options, ok := s["enum"].([]string); ok {
			for _, o := range options {
				if str == o {
					return nil
				}
			}
			return fmt.Errorf("expected one of %s", strings.Join(options, ", "))
		}
	case "integer":
		n, ok := v.(float64)
		if !ok || n != float64(int(n)) || int(n) < s["minimum"].(int) || int(n) > s["maximum"].(int) {
			return fmt.Errorf("expected integer in %v..%v", s["minimum"], s["maximum"])
		}
	}
	return nil
}

type request struct {
	JSONRPC, Method string
	ID              json.RawMessage
	Params          json.RawMessage
}

func Serve(in io.Reader, out io.Writer) error {
	role := os.Getenv("LIBREDIVE_ROLE")
	var d desktop
	defer d.close()
	scan := bufio.NewScanner(in)
	scan.Buffer(nil, 24<<20)
	enc := json.NewEncoder(out)
	var mu sync.Mutex
	write := func(v object) error { mu.Lock(); defer mu.Unlock(); return enc.Encode(v) }
	stopped := make(chan struct{})
	defer close(stopped)
	var watch sync.Once
	for scan.Scan() {
		var r request
		var result any
		var failure object
		fail := func(code int, msg string) { failure = object{"code": code, "message": msg} }
		switch {
		case !json.Valid(scan.Bytes()):
			fail(-32700, "Parse error")
		case json.Unmarshal(scan.Bytes(), &r) != nil || r.JSONRPC != "2.0" || r.Method == "":
			fail(-32600, "Invalid request")
		case r.ID == nil:
			continue
		case r.Method == "initialize":
			var p struct{ ProtocolVersion string }
			json.Unmarshal(r.Params, &p)
			switch p.ProtocolVersion {
			case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
			default:
				p.ProtocolVersion = "2025-11-25"
			}
			result = object{"protocolVersion": p.ProtocolVersion, "serverInfo": object{"name": "libredive", "version": "1.0.0"}, "capabilities": object{"tools": object{"listChanged": role == "main"}}}
		case r.Method == "ping":
			result = object{}
		case r.Method == "tools/list":
			if role == "main" {
				watch.Do(func() {
					a, i := enabledRoles()
					go func() {
						tick := time.NewTicker(2 * time.Second)
						defer tick.Stop()
						for {
							select {
							case <-stopped:
								return
							case <-tick.C:
								x, y := enabledRoles()
								if x != a || y != i {
									a, i = x, y
									if write(object{"jsonrpc": "2.0", "method": "notifications/tools/list_changed"}) != nil {
										return
									}
								}
							}
						}
					}()
				})
			}
			result = object{"tools": RoleTools(role)}
		case r.Method == "tools/call":
			var p struct {
				Name      string
				Arguments object
			}
			if json.Unmarshal(r.Params, &p) != nil {
				fail(-32602, "Invalid parameters")
				break
			}
			if p.Arguments == nil {
				p.Arguments = object{}
			}
			fail(-32602, "Unknown tool")
			for _, tool := range RoleTools(role) {
				if tool["name"] != p.Name {
					continue
				}
				if err := validate(tool["inputSchema"].(object), p.Arguments); err != nil {
					fail(-32602, err.Error())
					break
				}
				failure = nil
				content, err := d.invoke(p.Name, p.Arguments)
				if err != nil {
					content = []object{message(err.Error())}
				}
				result = object{"content": content, "isError": err != nil}
				break
			}
		default:
			fail(-32601, "Method not found")
		}
		response := object{"jsonrpc": "2.0", "id": r.ID}
		if failure != nil {
			response["error"] = failure
		} else {
			response["result"] = result
		}
		if err := write(response); err != nil {
			return err
		}
	}
	return scan.Err()
}
func message(s string) object { return object{"type": "text", "text": s} }
