# SSH remote diagnostics

This small utility connects to the test host, verifies its SSH host key against the local OpenSSH `known_hosts`, prompts for the password without echoing it, and runs read-only checks for loopback addresses, repair files, systemd units, and service state.

From the repository root, run:

```powershell
go run ./tools/sshcheck -host 45.138.70.82 -port 4829 -user root -report "$env:TEMP\clupanel-sshcheck.txt"
```

The password is never accepted as a command-line argument, written to the report, or stored by the utility. The tool does not restart services or change remote files.
