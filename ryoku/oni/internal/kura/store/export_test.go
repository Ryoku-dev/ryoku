package store

// OpenDataKey takes the data key out of a raw store file with its
// passphrase, the way someone holding an old copy and an old passphrase
// would.
func OpenDataKey(raw, passphrase []byte) ([]byte, error) {
	img, err := parseImage(raw)
	if err != nil {
		return nil, err
	}
	sl, ok := img.head.slot(slotPassphrase)
	if !ok {
		return nil, ErrDamaged
	}
	return openSecretSlot(sl, passphrase, img.head.Store)
}

// OpensBody reports whether dataKey decrypts the sealed body of a raw store
// file.
func OpensBody(raw, dataKey []byte) bool {
	img, err := parseImage(raw)
	if err != nil {
		return false
	}
	plain, err := openBody(dataKey, img)
	clear(plain)
	return err == nil
}
