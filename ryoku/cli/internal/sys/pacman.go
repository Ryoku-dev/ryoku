package sys

import (
	"os"
	"os/exec"
	"strings"
)

var (
	PacmanLock = "/var/lib/pacman/db.lck"
	ProcDir    = "/proc"
)

// $1 is the lock to remove, empty to only look; $2 the process table. A library
// that was upgraded away still shows in maps, marked "(deleted)".
const pacmanUnlock = `
for p in "$2"/[0-9]*; do
	[ -e "$p" ] || [ -h "$p" ] || continue
	seen=1 name=
	read -r name 2>/dev/null <"$p/comm"
	case $name in pacman | pacman-static) echo "held $name"; exit ;; esac
	grep -qs '/libalpm\.so' "$p/maps"
	case $? in
	0) echo "held ${name:-${p##*/}}"; exit ;;
	1) ;;
	*) # a program that ended meanwhile holds nothing
		[ -e "$p/status" ] && ! grep -qs '^State:[[:space:]]*[ZXx]' "$p/status" && unsure=${name:-${p##*/}} ;;
	esac
done
[ -n "$seen" ] || unsure=$2
[ -z "$unsure" ] || { echo "unsure $unsure"; exit; }
[ -z "$1" ] || rm -f -- "$1" || exit 1
echo free
`

// PacmanUnlock removes pacman's lock unless a program that has pacman's library
// loaded runs, whatever its name. holder names it; with unsure it could not be
// looked into. Removing looks as root, which reads every program's maps.
func PacmanUnlock(remove bool) (holder string, unsure bool, err error) {
	argv := []string{"sh", "-c", pacmanUnlock, "sh", "", ProcDir}
	if remove {
		argv[4] = PacmanLock
		if os.Geteuid() != 0 {
			argv = append([]string{"sudo"}, argv...)
		}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stderr = os.Stdin, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", false, err
	}
	verdict, name, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	return name, verdict == "unsure", nil
}
