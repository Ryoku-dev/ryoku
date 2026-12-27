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

// $1 is the lock, $2 the process table, $3 is set to remove the lock. pacman's
// library has the lock file open from the moment it makes it until it is done,
// so a program that has it open is in the middle of its work. pacman-db-upgrade
// makes the file and does not keep it open. The links are read, not followed: a
// look at every open file would hang on a network drive that does not answer.
const pacmanUnlock = `
LC_ALL=C; export LC_ALL
was=$(stat -c %d:%i:%z -- "$1" 2>/dev/null) || { [ -e "$1" ] && echo "unsure $1" || echo free; exit; }
set -- "$1" "$2" "$3" "$2"/[0-9]*
[ -d "$4" ] || { echo "unsure $2"; exit; }
for f in $(grep -lsxE 'pacman|pacman-static|pacman-db-upgra.*' "$2"/[0-9]*/comm); do
	read -r name 2>/dev/null <"$f" && { echo "held $name"; exit; }
done
said=$(find "$2"/[0-9]*/fd -maxdepth 1 -lname '*db.lck*' 2>&1)
[ $? -le 1 ] || said="find: $said"
unsure=
while IFS= read -r line; do
	case $line in
	'' | 'find: '*': No such file or directory' | 'find: '*': No such process') continue ;; # ended meanwhile
	"$2"/*)
		[ "$line" -ef "$1" ] || continue
		p=${line%/fd/*} name=
		read -r name 2>/dev/null <"$p/comm"
		echo "held ${name:-${p##*/}}"
		exit ;;
	esac
	[ -z "$unsure" ] || continue
	p=${line#*"$2"/} p=${p%%/*} unsure=$2
	[ -r "$2/$p/comm" ] && read -r unsure <"$2/$p/comm"
done <<END
$said
END
[ -z "$unsure" ] || { echo "unsure $unsure"; exit; }
[ -z "$3" ] || {
	# another program can have made one of its own by now
	[ "$(stat -c %d:%i:%z -- "$1" 2>/dev/null)" = "$was" ] || { echo "unsure $1"; exit; }
	rm -f -- "$1" || exit 1
}
echo free
`

// PacmanUnlock removes pacman's lock unless a program holds it, whatever its
// name. holder names it; with unsure it could not be looked into, and the lock
// stays. Removing looks as root, who sees the open files of every program.
func PacmanUnlock(remove bool) (holder string, unsure bool, err error) {
	argv := []string{"sh", "-c", pacmanUnlock, "sh", PacmanLock, ProcDir, ""}
	if remove {
		argv[6] = "remove"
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
	return name, verdict != "held" && verdict != "free", nil
}
