// Package storage saves settings and progress: in files on a computer, or in the browser's local storage.
package storage

// Storage keeps small named pieces of data.
type Storage interface {
	// Read returns nil without an error when nothing was saved under this name.
	Read(name string) ([]byte, error)
	Write(name string, data []byte) error
	Remove(name string) error
}

// Memory forgets everything at the end. It is for tests, and for computers without a settings folder.
type Memory map[string][]byte

func (m Memory) Read(name string) ([]byte, error) { return m[name], nil }

func (m Memory) Write(name string, data []byte) error {
	m[name] = data
	return nil
}

func (m Memory) Remove(name string) error {
	delete(m, name)
	return nil
}
