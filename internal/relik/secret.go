package relik

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// VNC authentication uses at most the first 8 bytes of a password, so
// relik generates 8-character passwords using an unambiguous alphabet.
const (
	vncPasswordLength   = 8
	vncPasswordAlphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// GenerateVNCPassword returns a cryptographically random 8-character VNC
// password.
func GenerateVNCPassword() (string, error) {
	out := make([]byte, vncPasswordLength)
	max := big.NewInt(int64(len(vncPasswordAlphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("generate VNC password: %w", err)
		}
		out[i] = vncPasswordAlphabet[n.Int64()]
	}
	return string(out), nil
}
