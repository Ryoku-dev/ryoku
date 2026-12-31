// Package bootchain names the packages a converted machine does not get. The
// shell installer and doctor both read it.
package bootchain

// Skip holds the base.packages entries a shell-converted box must NOT get: it
// already owns its bootloader, initramfs, encryption and snapshot stack, and
// (re)installing these would rewrite its boot. Everything else in base.packages
// installs, so a shell box matches the ISO's set with no second hand-kept list
// to drift out of sync.
var Skip = map[string]bool{
	"base": true, "base-devel": true, "linux": true, "linux-firmware": true,
	"linux-headers": true, "mkinitcpio": true, "sudo": true, "btrfs-progs": true,
	"dosfstools": true, "efibootmgr": true, "limine": true, "plymouth": true,
	"snapper": true, "snap-pac": true,
	// the limine hook packages pull limine + mkinitcpio back as depends and ship
	// /etc/pacman.d/hooks entries that collide with a host keeping its own boot
	// stack (Garuda's garuda-hooks owns 90-mkinitcpio-install.hook, #58).
	"limine-mkinitcpio-hook": true, "limine-snapper-sync": true,
}
