package store

// Keyring keeps the slot key of "unlock when I log in" outside the store
// file. The keeper uses the login keyring through secret-tool; tests use a
// map.
type Keyring interface {
	// Store keeps key for the store; the keyring holds one key per store.
	Store(storeID string, key []byte) error
	// Lookup returns the key kept for the store, which the caller wipes.
	Lookup(storeID string) ([]byte, error)
	// Clear removes the key kept for the store; a missing key is no error.
	Clear(storeID string) error
}
