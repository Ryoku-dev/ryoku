package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ryoku/oni/wire"
)

const (
	workUsage         = "work projects | add | forget | checkouts | new | remove | branches | switch | status | diff | log"
	workAddUsage      = "work add [folder] [--name=NAME]"
	workNewUsage      = "work new <project> <name> [--mode=new-branch|existing-branch|detached] [--branch=BRANCH] [--base=REF] [--copy-env]"
	workRemoveUsage   = "work remove <folder> [--force]"
	workBranchesUsage = "work branches [folder] [--project=ID] [--remote] [--query=TEXT]"
	workSwitchUsage   = "work switch <branch> [--path=FOLDER] [--create]"
	workStatusUsage   = "work status [folder] [--base=REF]"
	workDiffUsage     = "work diff <file> [--path=FOLDER] [--base=REF]"
	workLogUsage      = "work log [folder] [--limit=N]"
)

// workVerb reads and changes the person's Git projects through onid. A
// folder defaults to the current one; every result is one JSON line.
func workVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(workUsage, "Name a work verb.")
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "projects":
		if err := noArgs(rest, "work projects"); err != nil {
			return err
		}
		return show[wire.WorkProjectsResult](c, wire.SideAdmin, wire.OpWorkProjects, wire.Empty{})
	case "add":
		var a wire.WorkProjectAddArgs
		words, err := workFlags(rest, workAddUsage, map[string]*string{"--name": &a.Name}, nil)
		if err != nil {
			return err
		}
		if len(words) > 1 {
			return usagef(workAddUsage, "Name one folder.")
		}
		if a.Path, err = folder(words); err != nil {
			return err
		}
		return show[wire.WorkProject](c, wire.SideAdmin, wire.OpWorkProjectAdd, a)
	case "forget":
		if len(rest) != 1 {
			return usagef("work forget <project>", "Name one project.")
		}
		return show[wire.Empty](c, wire.SideAdmin, wire.OpWorkProjectRemove, wire.WorkProjectRef{Project: rest[0]})
	case "checkouts":
		if len(rest) != 1 {
			return usagef("work checkouts <project>", "Name one project.")
		}
		return show[wire.WorkCheckoutsResult](c, wire.SideAdmin, wire.OpWorkCheckouts, wire.WorkProjectRef{Project: rest[0]})
	case "new":
		var a wire.WorkWorktreeCreateArgs
		words, err := workFlags(rest, workNewUsage, map[string]*string{"--mode": &a.Mode, "--branch": &a.Branch, "--base": &a.Base}, map[string]*bool{"--copy-env": &a.CopyEnv})
		if err != nil {
			return err
		}
		if len(words) != 2 {
			return usagef(workNewUsage, "Name the project and the worktree.")
		}
		a.Project, a.Name = words[0], words[1]
		return show[wire.WorkWorktreeCreated](c, wire.SideAdmin, wire.OpWorkWorktreeCreate, a)
	case "remove":
		var a wire.WorkWorktreeRemoveArgs
		words, err := workFlags(rest, workRemoveUsage, nil, map[string]*bool{"--force": &a.Force})
		if err != nil {
			return err
		}
		if len(words) != 1 {
			return usagef(workRemoveUsage, "Name the worktree's folder.")
		}
		if a.Path, err = folder(words); err != nil {
			return err
		}
		return show[wire.Empty](c, wire.SideAdmin, wire.OpWorkWorktreeRemove, a)
	case "branches":
		var a wire.WorkBranchesArgs
		words, err := workFlags(rest, workBranchesUsage, map[string]*string{"--project": &a.Project, "--query": &a.Query}, map[string]*bool{"--remote": &a.Remote})
		if err != nil {
			return err
		}
		if len(words) > 1 || (len(words) == 1 && a.Project != "") {
			return usagef(workBranchesUsage, "Name one folder or one project.")
		}
		if a.Project == "" {
			if a.Path, err = folder(words); err != nil {
				return err
			}
		}
		return show[wire.WorkBranchesResult](c, wire.SideAdmin, wire.OpWorkBranches, a)
	case "switch":
		var a wire.WorkSwitchArgs
		var path string
		words, err := workFlags(rest, workSwitchUsage, map[string]*string{"--path": &path}, map[string]*bool{"--create": &a.Create})
		if err != nil {
			return err
		}
		if len(words) != 1 {
			return usagef(workSwitchUsage, "Name one branch.")
		}
		a.Branch = words[0]
		if a.Path, err = folder(nonEmpty(path)); err != nil {
			return err
		}
		return show[wire.WorkCheckout](c, wire.SideAdmin, wire.OpWorkSwitch, a)
	case "status":
		var a wire.WorkStatusArgs
		words, err := workFlags(rest, workStatusUsage, map[string]*string{"--base": &a.Base}, nil)
		if err != nil {
			return err
		}
		if len(words) > 1 {
			return usagef(workStatusUsage, "Name one folder.")
		}
		if a.Path, err = folder(words); err != nil {
			return err
		}
		return show[wire.WorkStatusResult](c, wire.SideAdmin, wire.OpWorkStatus, a)
	case "diff":
		var a wire.WorkDiffArgs
		var path string
		words, err := workFlags(rest, workDiffUsage, map[string]*string{"--path": &path, "--base": &a.Base}, nil)
		if err != nil {
			return err
		}
		if len(words) != 1 {
			return usagef(workDiffUsage, "Name one file.")
		}
		if a.Path, err = folder(nonEmpty(path)); err != nil {
			return err
		}
		// Without --path the file is named from where the person stands,
		// so it goes as a full path; with it, relative to that checkout.
		a.File = words[0]
		if path == "" {
			if a.File, err = filepath.Abs(a.File); err != nil {
				return err
			}
		}
		return show[wire.WorkFileDiff](c, wire.SideAdmin, wire.OpWorkDiff, a)
	case "log":
		var a wire.WorkLogArgs
		var limit string
		words, err := workFlags(rest, workLogUsage, map[string]*string{"--limit": &limit}, nil)
		if err != nil {
			return err
		}
		if len(words) > 1 {
			return usagef(workLogUsage, "Name one folder.")
		}
		if limit != "" {
			n, err := strconv.Atoi(limit)
			if err != nil || n < 1 || n > wire.WorkLogMax {
				return usagef(workLogUsage, "The limit is a number from 1 to %d.", wire.WorkLogMax)
			}
			a.Limit = n
		}
		if a.Path, err = folder(words); err != nil {
			return err
		}
		return show[wire.WorkLogResult](c, wire.SideAdmin, wire.OpWorkLog, a)
	}
	return usagef(workUsage, "%q is not a work verb.", verb)
}

// workFlags takes --name=value options into values and bare --name
// switches into switches, and returns the other words in order.
func workFlags(args []string, usage string, values map[string]*string, switches map[string]*bool) ([]string, error) {
	var words []string
	for _, a := range args {
		if !strings.HasPrefix(a, "--") {
			words = append(words, a)
			continue
		}
		name, value, hasValue := strings.Cut(a, "=")
		if p, ok := values[name]; ok && hasValue && value != "" {
			*p = value
			continue
		}
		if p, ok := switches[name]; ok && !hasValue {
			*p = true
			continue
		}
		return nil, usagef(usage, "%q is not an option of this verb.", a)
	}
	return words, nil
}

func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

// folder is the one folder named, made absolute, or the current one.
func folder(words []string) (string, error) {
	if len(words) == 0 {
		return os.Getwd()
	}
	return filepath.Abs(words[0])
}
