package core

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"runtime/debug"
	"sort"
	"strings"
)

// Op is one operation of the studio. The registry is the one list: the editor's UI calls it over HTTP, the MCP server
// serves it as tools. Its input schema is read off its Go type, so what is documented is what is decoded.
type Op struct {
	Name        string         `json:"name"`
	Doc         string         `json:"description"`
	Schema      map[string]any `json:"inputSchema"`
	ReadOnly    bool           `json:"readOnly"`
	Destructive bool           `json:"destructive"`
	run         func(ctx context.Context, c *Call, raw json.RawMessage) (any, error)
}

// Call is who asks and of what.
type Call struct {
	S  *Studio
	By string
}

// Image is a picture an operation answers with.
type Image struct {
	PNG  []byte
	Info any
}

var ops = map[string]*Op{}

const (
	read = 1 << iota
	destroys
)

// op registers an operation. In's fields' tags: json, doc, enum (a,b,c), req:"1".
func op[In any](name string, flags int, doc string, f func(ctx context.Context, c *Call, in In) (any, error)) {
	if ops[name] != nil {
		panic("two operations named " + name)
	}
	var z In
	ops[name] = &Op{Name: name, Doc: doc, Schema: schemaOf(reflect.TypeOf(z)), ReadOnly: flags&read != 0, Destructive: flags&destroys != 0,
		run: func(ctx context.Context, c *Call, raw json.RawMessage) (any, error) {
			var in In
			if len(bytes.TrimSpace(raw)) > 0 && string(raw) != "null" {
				d := json.NewDecoder(bytes.NewReader(raw))
				d.DisallowUnknownFields()
				if err := d.Decode(&in); err != nil {
					return nil, &Error{Code: "bad_argument", Message: name + ": " + strings.TrimPrefix(err.Error(), "json: "),
						Hint: "see the tool's input schema"}
				}
			}
			if miss := missing(reflect.TypeOf(in), raw); len(miss) > 0 {
				return nil, Errf("bad_argument", "%s: %s is required", name, strings.Join(miss, ", "))
			}
			return f(ctx, c, in)
		}}
}

func missing(t reflect.Type, raw json.RawMessage) (out []string) {
	var m map[string]json.RawMessage
	_ = json.Unmarshal(raw, &m)
	if t.Kind() != reflect.Struct {
		return nil
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Tag.Get("req") != "" {
			n := strings.Split(f.Tag.Get("json"), ",")[0]
			if v, ok := m[n]; !ok || string(v) == "null" {
				out = append(out, n)
			}
		}
	}
	return
}

func schemaOf(t reflect.Type) map[string]any {
	switch t.Kind() {
	case reflect.Pointer:
		return schemaOf(t.Elem())
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Array:
		return map[string]any{"type": "array", "items": schemaOf(t.Elem()), "minItems": t.Len(), "maxItems": t.Len()}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": schemaOf(t.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": schemaOf(t.Elem())}
	case reflect.Interface:
		return map[string]any{}
	case reflect.Struct:
		props, req := map[string]any{}, []string{}
		var walk func(t reflect.Type)
		walk = func(t reflect.Type) {
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				if f.Anonymous {
					walk(f.Type)
					continue
				}
				n := strings.Split(f.Tag.Get("json"), ",")[0]
				if n == "" || n == "-" {
					continue
				}
				s := schemaOf(f.Type)
				if d := f.Tag.Get("doc"); d != "" {
					s["description"] = d
				}
				if e := f.Tag.Get("enum"); e != "" {
					s["enum"] = strings.Split(e, ",")
				}
				if f.Tag.Get("req") != "" {
					req = append(req, n)
				}
				props[n] = s
			}
		}
		walk(t)
		s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(req) > 0 {
			s["required"] = req
		}
		return s
	}
	return map[string]any{}
}

// Ops lists the operations by name.
func Ops() []*Op {
	out := make([]*Op, 0, len(ops))
	for _, o := range ops {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Do runs an operation.
func (s *Studio) Do(ctx context.Context, by, name string, raw json.RawMessage) (out any, err error) {
	o := ops[name]
	if o == nil {
		return nil, Errf("unknown_tool", "no operation %q", name)
	}
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, Errf("internal", "%s failed: %v", name, r)
		}
	}()
	if heavy[name] {
		defer func() { go debug.FreeOSMemory() }()
	}
	return o.run(ctx, &Call{S: s, By: by}, raw)
}

// heavy operations hold a whole mod while they work, hundreds of megabytes: it is given back to the PC at once.
var heavy = map[string]bool{"project_build": true, "project_export": true, "playtest_start": true, "playtest_apply": true}

type none struct{}

func confirmed(ok bool, what string, details any) error {
	if ok {
		return nil
	}
	return &Error{Code: "needs_confirmation", Message: what, Hint: "call again with confirm: true", Details: details}
}
