package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func designCommand(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: design check|pack|wear|unwear")
	}
	emit := func(v any) error { return json.NewEncoder(os.Stdout).Encode(v) }
	switch args[0] {
	case "check":
		if len(args) != 2 {
			return fmt.Errorf("usage: design check <dir|zip>")
		}
		r, err := designCheck(args[1])
		if e := emit(r); e != nil {
			return e
		}
		return err
	case "pack":
		if len(args) != 3 {
			return fmt.Errorf("usage: design pack <dir> <out.zip>")
		}
		st, err := os.Lstat(args[1])
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return fmt.Errorf("pack input must be a directory")
		}
		p, err := designReadPack(args[1])
		if err != nil {
			return err
		}
		p, err = canonicalDesignPack(p, false)
		if err != nil {
			return err
		}
		if _, err = designValidate(p); err != nil {
			return err
		}
		raw, err := designZip(p)
		if err != nil {
			return err
		}
		if err = os.WriteFile(args[2], raw, 0600); err != nil {
			return err
		}
		return emit(map[string]bool{"ok": true})
	case "wear", "unwear":
		var err error
		if args[0] == "wear" {
			if len(args) != 2 {
				return fmt.Errorf("usage: design wear <dir|zip>")
			}
			err = designWear(args[1])
		} else if len(args) != 1 {
			return fmt.Errorf("usage: design unwear")
		} else {
			err = designUnwear()
		}
		if err != nil {
			return err
		}
		status, err := badgeStatus(false)
		if err != nil {
			return err
		}
		return emit(status)
	}
	return fmt.Errorf("unknown design command %q", args[0])
}
