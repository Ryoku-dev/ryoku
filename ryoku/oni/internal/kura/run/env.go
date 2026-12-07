package run

import (
	"bytes"
	"fmt"
	"os"
	"strings"
)

// basePath holds the system directories every run searches. A caller's PATH
// never reaches a run, so a caller cannot put its own copies of the tools a
// bound program calls in front of the real ones.
const basePath = "/usr/local/sbin:/usr/local/bin:/usr/bin:/bin"

// reserved are the variables only the keeper sets.
var reserved = map[string]bool{"PATH": true, "HOME": true, "USER": true, "LOGNAME": true, "XDG_RUNTIME_DIR": true}

// SystemPath is the PATH a run gets: the system directories, then the NixOS
// ones that exist on this machine.
func SystemPath(user string) string {
	return systemPath(user, func(dir string) bool {
		info, err := os.Stat(dir)
		return err == nil && info.IsDir()
	})
}

func systemPath(user string, exists func(string) bool) string {
	dirs := []string{basePath}
	nix := []string{"/run/wrappers/bin"}
	if user != "" && !strings.ContainsAny(user, "/:") {
		nix = append(nix, "/etc/profiles/per-user/"+user+"/bin")
	}
	nix = append(nix, "/run/current-system/sw/bin")
	for _, dir := range nix {
		if exists(dir) {
			dirs = append(dirs, dir)
		}
	}
	return strings.Join(dirs, ":")
}

// Environment builds a run's whole environment: the fixed PATH; HOME, USER,
// LOGNAME and XDG_RUNTIME_DIR from the keeper's own user; the caller's
// terminal and locale variables that Passed allows; then the secrets. A
// caller variable with a secret's name is dropped, so it never replaces the
// stored value. Empty keeper values are left out rather than taken from the
// caller.
func Environment(callerEnv []string, secrets []Secret, home, user, runtimeDir string) []string {
	env := []string{"PATH=" + SystemPath(user)}
	for _, pair := range [][2]string{{"HOME", home}, {"USER", user}, {"LOGNAME", user}, {"XDG_RUNTIME_DIR", runtimeDir}} {
		if pair[1] != "" && strings.IndexByte(pair[1], 0) < 0 {
			env = append(env, pair[0]+"="+pair[1])
		}
	}
	secretNames := make(map[string]bool, len(secrets))
	for _, secret := range secrets {
		secretNames[secret.Name] = true
	}

	var order []string
	values := map[string]string{}
	for _, entry := range callerEnv {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || secretNames[name] || !Passed(name, value) {
			continue
		}
		if _, seen := values[name]; !seen {
			order = append(order, name)
		}
		values[name] = value
	}
	for _, name := range order {
		env = append(env, name+"="+values[name])
	}
	for _, secret := range secrets {
		if validName(secret.Name) && !reserved[secret.Name] {
			env = append(env, secret.Name+"="+string(secret.Value))
		}
	}
	return env
}

// checkSecrets refuses what Environment would have to drop or the kernel
// would reject. Its errors name the variable, never its value.
func checkSecrets(secrets []Secret) error {
	seen := make(map[string]bool, len(secrets))
	for _, secret := range secrets {
		switch {
		case !validName(secret.Name):
			return fmt.Errorf("%q is not a variable name a program can receive.", secret.Name)
		case reserved[secret.Name]:
			return fmt.Errorf("The variable %s is set by Kura itself and cannot come from a stored item.", secret.Name)
		case seen[secret.Name]:
			return fmt.Errorf("The variable %s is given twice.", secret.Name)
		case bytes.IndexByte(secret.Value, 0) >= 0:
			return fmt.Errorf("The value of %s contains a zero byte, which a program environment cannot carry.", secret.Name)
		}
		seen[secret.Name] = true
	}
	return nil
}

func validName(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		c := name[i]
		switch {
		case c == '_', c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
