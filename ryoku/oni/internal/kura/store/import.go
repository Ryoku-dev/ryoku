package store

import (
	"bytes"
	"slices"
)

// ImportResult counts what ImportEnv did and names the variables it stored.
type ImportResult struct {
	Added   int
	Updated int
	Skipped int
	Names   []string
}

// ImportEnv stores the pairs of a .env file as variables of set (outside
// any set when it is empty), making the set when it is missing. A variable
// already there is replaced only with overwrite, else skipped. The whole
// import is one write: it lands entirely or not at all.
func (v *Vault) ImportEnv(set string, pairs []Pair, overwrite bool) (ImportResult, error) {
	if set != "" {
		if err := CheckSetName(set); err != nil {
			return ImportResult{}, err
		}
	}
	for _, p := range pairs {
		err := CheckName(p.Name)
		if err == nil {
			err = checkVariableValue(p.Value)
		}
		if err != nil && p.Line > 0 {
			return ImportResult{}, invalid("Line %d: %s", p.Line, err)
		}
		if err != nil {
			return ImportResult{}, err
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	var result ImportResult
	err := v.commit(func(next *body) error {
		result = ImportResult{Names: []string{}}
		now := v.now().UTC()
		if set != "" && !slices.ContainsFunc(next.Sets, func(s Set) bool { return s.Name == set }) {
			next.Sets = append(next.Sets, Set{ID: newID("s-"), Name: set, Created: now})
		}
		for _, p := range pairs {
			i := slices.IndexFunc(next.Items, func(r *record) bool {
				return r.Item.Kind == KindVariable && r.Item.Set == set && r.Item.Name == p.Name
			})
			var r *record
			switch {
			case i >= 0 && !overwrite:
				result.Skipped++
				continue
			case i >= 0:
				r = next.Items[i]
				result.Updated++
			default:
				r = &record{Item: Item{ID: newID("i-"), Kind: KindVariable, Name: p.Name, Set: set, Bindings: []Binding{}, Created: now}, values: map[string][]byte{}}
				next.Items = append(next.Items, r)
				result.Added++
			}
			r.values[FieldValue] = bytes.Clone(p.Value)
			r.Item.Size, r.Item.Updated = len(p.Value), now
			if err := next.checkUnique(r); err != nil {
				return err
			}
			result.Names = append(result.Names, p.Name)
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}
