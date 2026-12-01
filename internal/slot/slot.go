package slot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const maxSlots = 100

var errInUse = errors.New("slot in use")

type Slot struct {
	Dir  string
	lock *os.File
}

// Claim locks the lowest free numbered folder. The OS drops the lock if the app crashes.
func Claim(base string) (*Slot, error) {
	for i := range maxSlots {
		dir := filepath.Join(base, strconv.Itoa(i))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, err
		}
		if err = lock(f); err == nil {
			return &Slot{Dir: dir, lock: f}, nil
		}
		f.Close()
		if !errors.Is(err, errInUse) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("all %d slots are in use", maxSlots)
}

func (s *Slot) Release() { s.lock.Close() }
