// Command sshcheck opens a password-authenticated SSH session and performs
// read-only diagnostics for the loopback repair rollout.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/term"
)

const diagnostics = `set +e
printf '\n=== HOST ===\n'; hostname; uname -a
printf '\n=== NETWORK ===\n'; ip -br addr
printf '\n=== LOOPBACK ===\n'; ip -o -4 address show dev lo 2>&1; ip -o -6 address show dev lo 2>&1
printf '\n=== REPAIR FILES ===\n'
for f in \
  /usr/local/sbin/clupanel-fix-loopback \
  /etc/systemd/system/clupanel-loopback.service \
  /etc/systemd/system/clupanel.service \
  /etc/systemd/system/clupanel.service.d/20-clupanel-loopback.conf \
  /etc/systemd/system/postgresql@.service.d/20-clupanel-loopback.conf \
  /etc/systemd/system/mysql.service.d/20-clupanel-loopback.conf \
  /etc/systemd/system/mariadb.service.d/20-clupanel-loopback.conf \
  /etc/systemd/system/mysqld.service.d/20-clupanel-loopback.conf; do
  printf '\n--- %s ---\n' "$f"
  if [ -f "$f" ]; then
    stat -c 'mode=%a size=%s' "$f" 2>&1
    sha256sum "$f" 2>&1
    if [ "$f" = /usr/local/sbin/clupanel-fix-loopback ]; then
      sh -n "$f"; printf 'helper_sh_n_exit=%s\n' "$?"
    else
      sed -n '1,24p' "$f"
    fi
  else
    echo MISSING
  fi
done
printf '\n=== SYSTEMD VERIFY ===\n'
if command -v systemd-analyze >/dev/null 2>&1; then
  set --
  for u in clupanel-loopback.service clupanel.service mysql.service postgresql@17-main.service; do
    fragment=$(systemctl show "$u" -p FragmentPath --value 2>/dev/null)
    if [ -n "$fragment" ] && [ -f "$fragment" ]; then
      set -- "$@" "$fragment"
    fi
  done
  if [ "$#" -eq 0 ]; then
    echo 'No unit fragment files found for verification'
  else
    systemd-analyze verify "$@" 2>&1
    printf 'systemd_verify_exit=%s\n' "$?"
  fi
else
  echo 'systemd-analyze not installed'
fi
printf '\n=== SERVICE STATES ===\n'
for u in clupanel.service clupanel-loopback.service mysql.service mariadb.service mysqld.service postgresql.service; do
  printf '\n--- %s ---\n' "$u"
  systemctl show "$u" -p LoadState -p ActiveState -p SubState -p Result --no-pager 2>&1
done
systemctl list-units --all 'postgresql@*.service' --no-pager 2>&1
printf '\n=== LOOPBACK JOURNAL ===\n'; journalctl -u clupanel-loopback.service -n 30 --no-pager 2>&1
`

func main() {
	host := flag.String("host", "45.138.70.82", "SSH host")
	port := flag.Int("port", 4829, "SSH port")
	user := flag.String("user", "root", "SSH user")
	knownHosts := flag.String("known-hosts", defaultKnownHosts(), "OpenSSH known_hosts file")
	reportPath := flag.String("report", "", "optional path for a diagnostic report")
	flag.Parse()

	if strings.TrimSpace(*host) == "" || *port < 1 || *port > 65535 || strings.TrimSpace(*user) == "" {
		fmt.Fprintln(os.Stderr, "invalid host, port, or user")
		os.Exit(2)
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintln(os.Stderr, "password input requires an interactive terminal; no password was read")
		os.Exit(2)
	}

	address := net.JoinHostPort(strings.TrimSpace(*host), fmt.Sprint(*port))
	callback, err := knownhosts.New(*knownHosts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot load known_hosts %q: %v\n", *knownHosts, err)
		os.Exit(2)
	}
	fmt.Printf("SSH password for %s@%s (input is hidden): ", *user, address)
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		fmt.Fprintf(os.Stderr, "password prompt failed: %v\n", err)
		os.Exit(2)
	}
	config := &ssh.ClientConfig{
		User:            strings.TrimSpace(*user),
		Auth:            []ssh.AuthMethod{ssh.Password(string(password))},
		HostKeyCallback: callback,
		Timeout:         10 * time.Second,
	}
	clear(password)

	var report bytes.Buffer
	write := func(format string, args ...any) { fmt.Fprintf(io.MultiWriter(os.Stdout, &report), format, args...) }
	write("Connecting to %s with known_hosts verification...\n", address)
	client, err := ssh.Dial("tcp", address, config)
	if err != nil {
		write("SSH connection failed: %v\n", err)
		writeReport(*reportPath, &report)
		os.Exit(1)
	}
	defer client.Close()
	write("SSH authentication succeeded and the server host key matched known_hosts.\n")

	session, err := client.NewSession()
	if err != nil {
		write("cannot create SSH session: %v\n", err)
		writeReport(*reportPath, &report)
		os.Exit(1)
	}
	defer session.Close()
	session.Stdout = io.MultiWriter(os.Stdout, &report)
	session.Stderr = io.MultiWriter(os.Stderr, &report)
	timer := time.AfterFunc(30*time.Second, func() { _ = client.Close() })
	err = session.Run(diagnostics)
	timer.Stop()
	if err != nil {
		write("remote diagnostic command finished with error: %v\n", err)
	}
	if err := writeReport(*reportPath, &report); err != nil {
		fmt.Fprintf(os.Stderr, "cannot write report: %v\n", err)
		os.Exit(1)
	}
	if err != nil {
		os.Exit(1)
	}
}

func defaultKnownHosts() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".ssh", "known_hosts")
	}
	return filepath.Join(home, ".ssh", "known_hosts")
}

func writeReport(path string, report *bytes.Buffer) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return os.WriteFile(path, report.Bytes(), 0o600)
}
