package keeper

import "ryoku/oni/internal/paths"

// defaultWaitFile is where the passphrase wait is kept across restarts.
func defaultWaitFile() string { return paths.KuraWait() }
