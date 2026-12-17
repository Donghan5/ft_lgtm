package run

import (
	"bytes"
	"encoding/base32"
	"strings"
)

const (
	base32Prefix   = "b"
	cidVersion1    = 0x01
	dagPBCodec     = 0x70
	sha256Code     = 0x12
	sha256Length   = 32
	cidHeaderBytes = 4
)

// cidBase32 is the lower-case, unpadded RFC 4648 alphabet of multibase "b".
var cidBase32 = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// IsDirectoryCID accepts only the canonical base32 CIDv1 of a sha2-256 dag-pb node, which Kubo returns for a directory.
// Uploads and short URLs share this check (rules/security.md S4).
func IsDirectoryCID(cid string) bool {
	encoded, found := strings.CutPrefix(cid, base32Prefix)
	if !found {
		return false
	}
	decoded, err := cidBase32.DecodeString(encoded)
	if err != nil || cidBase32.EncodeToString(decoded) != encoded {
		return false
	}
	return bytes.HasPrefix(decoded, []byte{cidVersion1, dagPBCodec, sha256Code, sha256Length}) &&
		len(decoded) == cidHeaderBytes+sha256Length
}
