package service

import (
	"crypto/rand"
	"encoding/hex"
)

func newID(prefix string) string {
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	return prefix + "_" + hex.EncodeToString(random)
}
