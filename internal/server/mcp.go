package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"ootstudio/internal/core"
)

type rpc struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}
type rpcReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

var versions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// patience is how long a tool call is waited for before it goes on as a job: clients give a call up after a minute.
const patience = 45 * time.Second

func (s *Server) mcp(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
	case http.MethodDelete:
		s.mu.Lock()
		delete(s.sessions, r.Header.Get("Mcp-Session-Id"))
		s.mu.Unlock()
		w.WriteHeader(204)
		return
	default: // (no stream of the server's own)
		w.Header().Set("Allow", "POST, DELETE")
		w.WriteHeader(405)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	if err != nil {
		reply(w, 400, rpcReply{"2.0", json.RawMessage("null"), nil, &rpcError{-32700, err.Error()}})
		return
	}
	var one rpc
	if err := json.Unmarshal(b, &one); err != nil || one.JSONRPC != "2.0" {
		var many []rpc
		if json.Unmarshal(b, &many) != nil || len(many) == 0 || len(many) > 64 {
			reply(w, 400, rpcReply{"2.0", json.RawMessage("null"), nil, &rpcError{-32700, "not a JSON-RPC 2.0 message"}})
			return
		}
		out := []rpcReply{}
		for _, m := range many {
			if a := s.handle(r.Context(), w, r, m); a != nil {
				out = append(out, *a)
			}
		}
		if len(out) == 0 {
			w.WriteHeader(202)
			return
		}
		reply(w, 200, out)
		return
	}
	if a := s.handle(r.Context(), w, r, one); a != nil {
		reply(w, 200, a)
		return
	}
	w.WriteHeader(202)
}

func (s *Server) handle(ctx context.Context, w http.ResponseWriter, r *http.Request, m rpc) *rpcReply {
	s.mu.Lock()
	s.lastMCP = time.Now()
	who := s.sessions[r.Header.Get("Mcp-Session-Id")]
	s.mu.Unlock()
	if who == "" {
		who = "agent"
	}
	if len(m.ID) == 0 {
		return nil // (a notification)
	}
	ok := func(v any) *rpcReply { return &rpcReply{"2.0", m.ID, v, nil} }
	bad := func(c int, t string) *rpcReply { return &rpcReply{"2.0", m.ID, nil, &rpcError{c, t}} }
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name string `json:"name"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(m.Params, &p)
		v := versions[0]
		for _, x := range versions {
			if x == p.ProtocolVersion {
				v = x
			}
		}
		id := core.NewID("s") + core.NewID("")
		n := p.ClientInfo.Name
		if n == "" {
			n = "agent"
		}
		s.mu.Lock()
		if len(s.sessions) > 200 {
			s.sessions = map[string]string{}
		}
		s.sessions[id] = n
		s.mu.Unlock()
		w.Header().Set("Mcp-Session-Id", id)
		s.S.Emit("agent", n, map[string]any{"state": "connected"})
		return ok(map[string]any{"protocolVersion": v, "capabilities": map[string]any{"tools": map[string]any{}, "resources": map[string]any{}},
			"serverInfo": map[string]any{"name": "oot-studio", "title": "OOT Studio", "version": s.Version}, "instructions": core.Guide})
	case "ping":
		return ok(map[string]any{})
	case "tools/list":
		out := []any{}
		for _, o := range core.Ops() {
			out = append(out, map[string]any{"name": o.Name, "description": o.Doc, "inputSchema": o.Schema,
				"annotations": map[string]any{"readOnlyHint": o.ReadOnly, "destructiveHint": o.Destructive, "openWorldHint": false}})
		}
		return ok(map[string]any{"tools": out})
	case "resources/list":
		return ok(map[string]any{"resources": []any{
			map[string]any{"uri": "oot-studio://guide", "name": "How to work with OOT Studio", "mimeType": "text/plain"},
			map[string]any{"uri": "oot-studio://project", "name": "The open project, whole", "mimeType": "application/json"}}})
	case "resources/templates/list":
		return ok(map[string]any{"resourceTemplates": []any{}})
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		_ = json.Unmarshal(m.Params, &p)
		switch p.URI {
		case "oot-studio://guide":
			return ok(map[string]any{"contents": []any{map[string]any{"uri": p.URI, "mimeType": "text/plain", "text": core.Guide}}})
		case "oot-studio://project":
			b, _ := json.Marshal(s.S.Full())
			return ok(map[string]any{"contents": []any{map[string]any{"uri": p.URI, "mimeType": "application/json", "text": string(b)}}})
		}
		return bad(-32002, "no resource "+p.URI)
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return bad(-32602, err.Error())
		}
		return ok(s.call(ctx, who, p.Name, p.Arguments))
	}
	return bad(-32601, "no method "+m.Method)
}

// call runs a tool. One still running after patience goes on as a job, whose id the answer gives.
func (s *Server) call(ctx context.Context, who, name string, args json.RawMessage) any {
	type got struct {
		v   any
		err error
	}
	done := make(chan got, 1)
	go func() {
		// (not the request's context: a client that gives up does not stop a build half way)
		v, err := s.S.Do(context.WithoutCancel(ctx), who, name, args)
		done <- got{v, err}
	}()
	var g got
	select {
	case g = <-done:
	case <-time.After(patience):
		j := s.S.Jobs.Run("call", name+"-"+core.NewID(""), func(context.Context, func(string)) (any, error) {
			g := <-done
			if i, ok := g.v.(core.Image); ok {
				g.v = i.Info
			}
			return g.v, g.err
		})
		g = got{map[string]any{"pending": true, "job": j.ID, "next": "job_status with this id and wait: 45"}, nil}
	}
	s.S.Emit("agent", who, map[string]any{"tool": name, "ok": g.err == nil})
	if g.err != nil {
		e := core.AsError(g.err)
		b, _ := json.Marshal(map[string]any{"error": e})
		return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": string(b)}}, "structuredContent": map[string]any{"error": e}}
	}
	if i, ok := g.v.(core.Image); ok {
		c := []any{map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(i.PNG), "mimeType": "image/png"}}
		if i.Info != nil {
			b, _ := json.Marshal(i.Info)
			c = append(c, map[string]any{"type": "text", "text": string(b)})
		}
		return map[string]any{"content": c}
	}
	b, err := json.Marshal(g.v)
	if err != nil {
		return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": err.Error()}}}
	}
	out := map[string]any{"content": []any{map[string]any{"type": "text", "text": string(b)}}}
	if len(b) > 0 && b[0] == '{' { // (structured content is an object)
		out["structuredContent"] = json.RawMessage(b)
	}
	return out
}
