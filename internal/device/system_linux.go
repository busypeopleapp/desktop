//go:build linux

package device

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// machineInfo holds the computer's pretty name, as hostnamectl sets it.
const machineInfo = "/etc/machine-info"

// name is the computer's pretty name (PRETTY_HOSTNAME of /etc/machine-info),
// else its host name.
func name() string {
	if n := prettyHostname(machineInfo); n != "" {
		return n
	}
	host, err := os.Hostname()
	if err != nil {
		return ""
	}
	return host
}

// system is Linux and its processor (X11; Linux x86_64).
func system() string {
	return "X11; Linux " + arch()
}

// prettyHostname reads PRETTY_HOSTNAME of a machine-info file, its value
// unquoted as a shell would.
func prettyHostname(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		value, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "PRETTY_HOSTNAME=")
		if !ok {
			continue
		}
		if unquoted, err := strconv.Unquote(value); err == nil {
			return unquoted
		}
		return strings.Trim(value, `'"`)
	}
	return ""
}
