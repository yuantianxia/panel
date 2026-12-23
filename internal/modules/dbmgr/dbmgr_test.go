package dbmgr

import (
	"strings"
	"testing"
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
