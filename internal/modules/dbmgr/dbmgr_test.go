package dbmgr

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestParseMysqlGrants(t *testing.T) {
	lines := []string{
		"GRANT USAGE ON *.* TO `app`@`%`",
		"GRANT SELECT, INSERT, UPDATE ON `dvbbs`.* TO `app`@`%` WITH GRANT OPTION",
		"GRANT `app`@`%` TO ...",
		"GRANT SELECT, SELECT ON `blog`.* TO `app`@`%`",
	}
	scopes := parseMysqlGrants(lines)
	if len(scopes) != 3 {
		t.Fatalf("expected 3 scopes, got %+v", scopes)
	}
	if scopes[0].Scope != "*.*" {
		t.Fatalf("expected global scope first, got %+v", scopes[0])
	}
	if scopes[1].Scope != "blog.*" || len(scopes[1].Privileges) != 1 {
		t.Fatalf("unexpected blog scope: %+v", scopes[1])
	}
	if scopes[2].Scope != "dvbbs.*" || len(scopes[2].Privileges) != 3 {
		t.Fatalf("unexpected dvbbs scope: %+v", scopes[2])
	}
}

func TestResolveMysqlPrivs(t *testing.T) {
	if got, err := resolveMysqlPrivs("readonly", nil); err != nil || got != "SELECT, SHOW VIEW" {
		t.Fatalf("readonly preset mismatch: %q %v", got, err)
	}
	if _, err := resolveMysqlPrivs("bogus", nil); err == nil {
		t.Fatal("expected invalid preset error")
	}
	if got, err := resolveMysqlPrivs("", []string{"select", "update"}); err != nil || got != "SELECT, UPDATE" {
		t.Fatalf("custom privs mismatch: %q %v", got, err)
	}
	if _, err := resolveMysqlPrivs("", []string{"SELECT; DROP TABLE mysql.user"}); err == nil {
		t.Fatal("expected privilege whitelist rejection")
	}
}

func TestMysqlScopeExpr(t *testing.T) {
	if got, err := mysqlScopeExpr("*"); err != nil || got != "*.*" {
		t.Fatalf("global scope mismatch: %q %v", got, err)
	}
	if got, err := mysqlScopeExpr("dvbbs"); err != nil || got != "`dvbbs`.*" {
		t.Fatalf("db scope mismatch: %q %v", got, err)
	}
	if _, err := mysqlScopeExpr("a`b"); err == nil {
		t.Fatal("expected identifier validation error")
	}
}

func TestSafeCharsetToken(t *testing.T) {
	if !safeCharsetToken("utf8mb4_0900_ai_ci") || safeCharsetToken("utf8mb4`") || safeCharsetToken("") {
		t.Fatal("safeCharsetToken whitelist failed")
	}
}

func TestPgPresetSQL(t *testing.T) {
	stmts, err := pgPresetSQL(`"appdb"`, `"reader"`, "readonly")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(stmts, "\n")
	for _, want := range []string{
		`REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM "reader"`,
		`GRANT SELECT ON ALL TABLES IN SCHEMA public TO "reader"`,
		`GRANT CONNECT ON DATABASE "appdb" TO "reader"`,
		`ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO "reader"`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing statement %q in:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "INSERT") {
		t.Fatalf("readonly preset leaked write privilege:\n%s", joined)
	}
	if _, err := pgPresetSQL(`"a"`, `"b"`, "invalid"); err == nil {
		t.Fatal("expected preset error")
	}
}

func TestClassifyFailure(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"dial timeout", errors.New("dial tcp 127.0.0.1:3306: i/o timeout"), "timeout"},
		{"net timeout", &net.DNSError{IsTimeout: true}, "timeout"},
		{"ctx deadline", context.DeadlineExceeded, "timeout"},
		{"conn refused", errors.New("dial tcp 127.0.0.1:3306: connect: connection refused"), "network"},
		{"mysql 1045", &mysql.MySQLError{Number: 1045, Message: "Access denied"}, "auth"},
		{"mysql 1698", &mysql.MySQLError{Number: 1698, Message: "Access denied"}, "auth"},
		{"pg 28P01", &pgconn.PgError{Code: "28P01", Message: "password authentication failed"}, "auth"},
		{"pg_hba", &pgconn.PgError{Code: "28000", Message: `no pg_hba.conf entry for host "127.0.0.1"`}, "auth"},
		{"handshake eof", errors.New("invalid connection"), "other"},
	}
	for _, tc := range cases {
		if got := classifyFailure(tc.err); got != tc.want {
			t.Errorf("%s: classifyFailure() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestHostPort(t *testing.T) {
	if got := hostPort("127.0.0.1", 3306); got != "127.0.0.1:3306" {
		t.Fatalf("ipv4 hostPort = %q", got)
	}
	if got := hostPort("::1", 3306); got != "[::1]:3306" {
		t.Fatalf("ipv6 hostPort = %q", got)
	}
	if got := hostPort("[::1]", 3306); got != "[::1]:3306" {
		t.Fatalf("bracketed ipv6 hostPort = %q", got)
	}
}

func TestLocalPrivateDBAddress(t *testing.T) {
	tests := []struct {
		name  string
		iface string
		flags net.Flags
		ip    string
		want  string
		ok    bool
	}{
		{"private IPv4 host NIC", "ens18", net.FlagUp, "10.20.30.4", "10.20.30.4", true},
		{"private IPv6 host NIC", "enp1s0", net.FlagUp, "fd00::10", "fd00::10", true},
		{"public address", "ens18", net.FlagUp, "45.138.70.82", "", false},
		{"container bridge", "docker0", net.FlagUp, "172.17.0.1", "", false},
		{"down NIC", "ens18", 0, "192.168.1.8", "", false},
		{"loopback", "lo", net.FlagUp | net.FlagLoopback, "127.0.0.1", "", false},
		{"link local", "ens18", net.FlagUp, "169.254.1.2", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := localPrivateDBAddress(tc.iface, tc.flags, net.ParseIP(tc.ip))
			if got != tc.want || ok != tc.ok {
				t.Fatalf("localPrivateDBAddress(%q, %v, %q) = (%q, %v), want (%q, %v)",
					tc.iface, tc.flags, tc.ip, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestIsLocalHostIncludesAssignedPrivateAddress(t *testing.T) {
	for _, host := range localPrivateIPs() {
		if !isLocalHost(host) {
			t.Errorf("discovered private host address %q was not classified local", host)
		}
	}
	if isLocalHost("203.0.113.254") {
		t.Fatal("unassigned public address was classified local")
	}
}

func TestLocalEngineScriptsSyntaxAndPkgBoundary(t *testing.T) {
	for _, script := range []string{localMysqlEngineScript, localPgEngineScript} {
		if strings.Contains(script, "))") {
			t.Fatalf("脚本含多余右括号: %s", script)
		}
		if sh, err := exec.LookPath("sh"); err == nil {
			cmd := exec.Command(sh, "-n")
			cmd.Stdin = strings.NewReader(script)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("sh -n 语法检查失败: %v, %s", err, out)
			}
		}
	}

	re := regexp.MustCompile(mysqlServerPkgRE)
	notMain := []string{
		"ii  mysql-community-server-core  8.4.13-1debian13  amd64  MySQL server core",
		"ii  mariadb-server-core            11.8.9          amd64  MariaDB server core",
		"ii  mariadb-server-10.11           10.11           amd64  old versioned server",
		"rc  mysql-community-server         8.4.13          amd64  removed config left",
	}
	for _, line := range notMain {
		if re.MatchString(line + " ") {
			t.Errorf("不应匹配非主包/非ii行: %q", line)
		}
	}
	mainPkgs := []string{
		"ii  mariadb-server               1:11.8.9+ds-0+deb13u1  amd64  MariaDB server",
		"ii  mysql-community-server      8.4.13.1-1debian13      amd64  MySQL server",
		"ii  mysql-server:amd64          8.0.39-0ubuntu0.24      amd64  MySQL server",
	}
	for _, line := range mainPkgs {
		if !re.MatchString(line) {
			t.Errorf("应匹配主包行: %q", line)
		}
	}
}
