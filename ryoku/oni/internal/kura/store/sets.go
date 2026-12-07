package store

import (
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Set groups the variables of one project, so a run can take them together.
// Path is the project directory it belongs to, if any. Items counts its
// variables when listed.
type Set struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Path    string    `json:"path,omitempty"`
	Created time.Time `json:"created"`
	Items   int       `json:"-"`
}

// Sets lists the sets by name with their variable counts.
func (v *Vault) Sets() ([]Set, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return nil, ErrLocked
	}
	sets := slices.Clone(v.data.Sets)
	for i := range sets {
		sets[i].Items = v.data.countIn(sets[i].Name)
	}
	slices.SortFunc(sets, func(a, b Set) int { return strings.Compare(a.Name, b.Name) })
	return sets, nil
}

func (b *body) countIn(set string) int {
	n := 0
	for _, r := range b.Items {
		if r.Item.Set == set {
			n++
		}
	}
	return n
}

func checkSetPath(path string) error {
	if path != "" && (!filepath.IsAbs(path) || filepath.Clean(path) != path || !oneLine(path, maxPath)) {
		return invalid("A set's directory must be a full path, such as /home/ana/code/web.")
	}
	return nil
}

// PutSet adds a set (empty ID) or changes one, renaming its variables'
// set along with it. Created and Items are ignored.
func (v *Vault) PutSet(in Set) (Set, error) {
	if err := CheckSetName(in.Name); err != nil {
		return Set{}, err
	}
	if err := checkSetPath(in.Path); err != nil {
		return Set{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	var saved Set
	err := v.commit(func(next *body) error {
		taken := slices.IndexFunc(next.Sets, func(s Set) bool { return s.Name == in.Name })
		i := len(next.Sets)
		if in.ID == "" {
			if taken >= 0 {
				return invalid("There is already a set with that name.")
			}
			next.Sets = append(next.Sets, Set{ID: newID("s-"), Name: in.Name, Created: v.now().UTC()})
		} else {
			i = slices.IndexFunc(next.Sets, func(s Set) bool { return s.ID == in.ID })
			if i < 0 {
				return notFound("There is no such set.")
			}
			if taken >= 0 && taken != i {
				return invalid("There is already a set with that name.")
			}
			if old := next.Sets[i].Name; old != in.Name {
				for _, r := range next.Items {
					if r.Item.Set == old {
						r.Item.Set = in.Name
					}
				}
			}
		}
		next.Sets[i].Name, next.Sets[i].Path = in.Name, in.Path
		saved = next.Sets[i]
		saved.Items = next.countIn(in.Name)
		return nil
	})
	return saved, err
}

// RemoveSet removes an empty set, named by its id or its name. A set that
// still holds variables is kept, so no value goes with it unnoticed.
func (v *Vault) RemoveSet(ref string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.commit(func(next *body) error {
		i := slices.IndexFunc(next.Sets, func(s Set) bool { return s.ID == ref || s.Name == ref })
		if i < 0 {
			return notFound("There is no such set.")
		}
		name := next.Sets[i].Name
		if next.countIn(name) > 0 {
			return invalid("The set still holds variables. Remove them or move them to another set first.")
		}
		next.Sets = slices.Delete(next.Sets, i, i+1)
		return nil
	})
}
