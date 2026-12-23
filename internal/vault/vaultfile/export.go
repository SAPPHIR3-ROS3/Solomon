package vaultfile

import "fmt"

// Export seals entries with a password chosen for the backup, independent of
// the vault key and master password. The result uses the vault file format.
func Export(entries map[string]string, password string) ([]byte, error) {
	if password == "" {
		return nil, fmt.Errorf("an export password is required")
	}
	kdf, err := NewKDF()
	if err != nil {
		return nil, err
	}
	kek, err := kdf.Derive(password)
	if err != nil {
		return nil, err
	}
	backup, err := New(kek, kdf)
	if err != nil {
		return nil, err
	}
	for key, value := range entries {
		backup.Entries[key] = value
	}
	return backup.Encode()
}

// Import opens a backup made by Export.
func Import(data []byte, password string) (map[string]string, error) {
	kdf, err := ReadKDF(data)
	if err != nil {
		return nil, err
	}
	if kdf == nil {
		return nil, fmt.Errorf("the backup is not password protected")
	}
	kek, err := kdf.Derive(password)
	if err != nil {
		return nil, err
	}
	backup, err := Decode(data, kek)
	if err != nil {
		return nil, err
	}
	for key := range backup.Entries {
		if !ValidKey(key) {
			return nil, fmt.Errorf("the backup contains an invalid key %q", key)
		}
	}
	return backup.Entries, nil
}
