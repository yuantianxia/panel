package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/auth"
	"cnb.cool/hanyuxin/panel/internal/config"
	"cnb.cool/hanyuxin/panel/internal/core"
)

type mcpTransport func(*http.Request) (*http.Response, error)

func (f mcpTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestJSONRPCAndMCPVersionContract(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&core.Setting{}); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.Server.Secret = strings.Repeat("ab", 32)
	cfg.Server.Listen = ":27958"
	m := New(db, cfg, auth.New(db, cfg))
	calls := 0
	m.hc = &http.Client{Transport: mcpTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer offline-token" {
			t.Fatalf("loopback request: %s %s", r.Method, r.URL)
		}
		if r.URL.Path == "/api/sites" {
			return nil, context.DeadlineExceeded
		}
		if r.URL.Path != "/api/dashboard/summary" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Request: r}, nil
	})}
	router := gin.New()
	router.POST("/mcp", m.handle)
	cases := []struct {
		name, request string
		errorCode     int
		protocol      string
		toolError     bool
	}{
		{"initialize-supported", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`, 0, mcpProtocolVersion, false},
		{"initialize-unsupported", `{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"2099-01-01"}}`, 0, mcpProtocolVersion, false},
		{"initialize-default", `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{}}`, 0, mcpProtocolVersion, false},
		{"initialize-invalid-params", `{"jsonrpc":"2.0","id":3,"method":"initialize","params":{"protocolVersion":123}}`, -32602, "", false},
		{"tools-list", `{"jsonrpc":"2.0","id":4,"method":"tools/list"}`, 0, "", false},
		{"tools-call", `{"jsonrpc":"2.0","id":"call","method":"tools/call","params":{"name":"panel_status","arguments":{}}}`, 0, "", false},
		{"tools-call-failure", `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"list_sites","arguments":{}}}`, 0, "", true},
		{"unknown-tool", `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"not-a-tool"}}`, 0, "", true},
		{"invalid-params", `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":123}`, -32602, "", false},
		{"unknown-method", `{"jsonrpc":"2.0","id":9,"method":"unknown"}`, -32601, "", false},
		{"invalid-rpc-version", `{"jsonrpc":"2025-03-26","id":10,"method":"tools/list"}`, -32600, "", false},
		{"invalid-json", `{`, -32600, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(tc.request))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer offline-token")
			router.ServeHTTP(w, r)
			if w.Code != 200 {
				t.Fatalf("status: %d", w.Code)
			}
			var response struct {
				JSONRPC string                     `json:"jsonrpc"`
				ID      json.RawMessage            `json:"id"`
				Result  map[string]json.RawMessage `json:"result"`
				Error   *rpcErr                    `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.JSONRPC != "2.0" {
				t.Fatalf("jsonrpc: %q", response.JSONRPC)
			}
			var request rpcReq
			if json.Unmarshal([]byte(tc.request), &request) == nil && string(response.ID) != string(request.ID) {
				t.Fatalf("ID changed: %s", response.ID)
			}
			if tc.errorCode != 0 {
				if response.Error == nil || response.Error.Code != tc.errorCode || response.Result != nil {
					t.Fatalf("error response: %s", w.Body.String())
				}
				return
			}
			if response.Error != nil || response.Result == nil {
				t.Fatalf("result: %s", w.Body.String())
			}
			if tc.protocol != "" {
				var version string
				_ = json.Unmarshal(response.Result["protocolVersion"], &version)
				if version != tc.protocol {
					t.Fatalf("negotiated version: %q", version)
				}
			} else if _, ok := response.Result["protocolVersion"]; ok {
				t.Fatal("MCP version leaked into ordinary result")
			}
			if tc.name == "tools-list" && len(response.Result["tools"]) == 0 {
				t.Fatal("missing tool list")
			}
			if tc.toolError && string(response.Result["isError"]) != "true" {
				t.Fatal("missing tool error flag")
			}
			if tc.name == "tools-call" && !strings.Contains(string(response.Result["content"]), "ok") {
				t.Fatal("missing tool output")
			}
		})
	}
	if calls != 2 {
		t.Fatalf("loopback calls: %d", calls)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)))
	if w.Code != 202 || w.Body.Len() != 0 {
		t.Fatalf("notification: %d %s", w.Code, w.Body.String())
	}
}

func TestDNSToolMapping(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&core.Setting{}); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.Server.Secret = strings.Repeat("ab", 32)
	cfg.Server.Listen = ":27958"
	m := New(db, cfg, auth.New(db, cfg))

	for _, n := range []string{"list_dns_accounts", "list_dns_zones", "list_dns_records", "create_dns_record", "update_dns_record", "delete_dns_record", "import_dns_records"} {
		found := false
		for _, tl := range tools {
			if tl.Name == n {
				found = true
				if tl.Scope != "dns" {
					t.Fatalf("tool %s scope = %q", n, tl.Scope)
				}
				break
			}
		}
		if !found {
			t.Fatalf("missing DNS tool: %s", n)
		}
	}

	var reqs []string
	m.hc = &http.Client{Transport: mcpTransport(func(r *http.Request) (*http.Response, error) {
		line := r.Method + " " + r.URL.RequestURI()
		if r.Body != nil {
			if b, rerr := io.ReadAll(r.Body); rerr == nil && len(b) > 0 {
				line += " " + string(b)
			}
		}
		reqs = append(reqs, line)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":[]}`)), Request: r}, nil
	})}

	cases := []struct {
		name, tool, args, want string
		wantErr                string
	}{
		{"accounts", "list_dns_accounts", `{}`, "GET /api/dns/accounts", ""},
		{"zones", "list_dns_zones", `{"account_id":3}`, "GET /api/dns/accounts/3/zones", ""},
		{"records", "list_dns_records", `{"account_id":3,"zone":"example.com"}`, "GET /api/dns/accounts/3/records?zone=example.com", ""},
		{"create-mx", "create_dns_record", `{"account_id":1,"zone":"example.com","sub":"@","type":"MX","value":"mail.example.com","ttl":600,"priority":10}`,
			`POST /api/dns/accounts/1/records {"priority":10,"sub":"@","ttl":600,"type":"MX","value":"mail.example.com","zone":"example.com"}`, ""},
		{"create-srv-full-value", "create_dns_record", `{"account_id":2,"zone":"example.com","sub":"_sip._tcp","type":"SRV","value":"10 60 5060 sip.example.com"}`,
			`POST /api/dns/accounts/2/records {"sub":"_sip._tcp","type":"SRV","value":"10 60 5060 sip.example.com","zone":"example.com"}`, ""},
		{"update", "update_dns_record", `{"account_id":1,"record_id":"rec1","zone":"example.com","type":"A","value":"1.2.3.4","ttl":300}`,
			`PUT /api/dns/accounts/1/records/rec1 {"sub":"","ttl":300,"type":"A","value":"1.2.3.4","zone":"example.com"}`, ""},
		{"delete", "delete_dns_record", `{"account_id":1,"record_id":"rec1","zone":"example.com"}`, "DELETE /api/dns/accounts/1/records/rec1?zone=example.com", ""},
		{"import", "import_dns_records", `{"account_id":1,"zone":"example.com","text":"www A 1.2.3.4"}`,
			`POST /api/dns/accounts/1/records/import {"text":"www A 1.2.3.4","zone":"example.com"}`, ""},
		{"create-missing-value", "create_dns_record", `{"account_id":1,"zone":"example.com","type":"A"}`, "", "缺少参数 value"},
		{"update-missing-id", "update_dns_record", `{"account_id":1,"zone":"example.com","type":"A","value":"1.2.3.4"}`, "", "缺少参数 record_id"},
		{"delete-missing-zone", "delete_dns_record", `{"account_id":1,"record_id":"rec1"}`, "", "缺少参数 record_id / zone"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := len(reqs)
			_, err := m.execTool("Bearer t", "", tc.tool, json.RawMessage(tc.args))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want error %q, got %v", tc.wantErr, err)
				}
				if len(reqs) != before {
					t.Fatalf("invalid args must not reach loopback, got %d new calls", len(reqs)-before)
				}
				return
			}
			if err != nil {
				t.Fatalf("execTool: %v", err)
			}
			if len(reqs) != before+1 {
				t.Fatalf("loopback calls: %d -> %d", before, len(reqs))
			}
			if reqs[before] != tc.want {
				t.Fatalf("got  %s\nwant %s", reqs[before], tc.want)
			}
		})
	}
}
