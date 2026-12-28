package model

import (
	"crypto/rand"
	"encoding/binary"
	"time"
)

const ulidAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewID generates a lexicographically sortable 26-character ULID.
func NewID() string {
	return NewIDAt(time.Now().UTC())
}

// NewIDAt generates a ULID using the provided timestamp.
func NewIDAt(t time.Time) string {
	ms := uint64(t.UnixMilli())
	var raw [16]byte
	raw[0] = byte(ms >> 40)
	raw[1] = byte(ms >> 32)
	raw[2] = byte(ms >> 24)
	raw[3] = byte(ms >> 16)
	raw[4] = byte(ms >> 8)
	raw[5] = byte(ms)
	if _, err := rand.Read(raw[6:]); err != nil {
		binary.BigEndian.PutUint64(raw[6:14], uint64(time.Now().UnixNano()))
	}

	var out [26]byte
	// 48-bit timestamp -> 10 Crockford Base32 chars
	out[0] = ulidAlphabet[(raw[0]&224)>>5]
	out[1] = ulidAlphabet[raw[0]&31]
	out[2] = ulidAlphabet[(raw[1]&248)>>3]
	out[3] = ulidAlphabet[((raw[1]&7)<<2)|((raw[2]&192)>>6)]
	out[4] = ulidAlphabet[(raw[2]&62)>>1]
	out[5] = ulidAlphabet[((raw[2]&1)<<4)|((raw[3]&240)>>4)]
	out[6] = ulidAlphabet[((raw[3]&15)<<1)|((raw[4]&128)>>7)]
	out[7] = ulidAlphabet[(raw[4]&124)>>2]
	out[8] = ulidAlphabet[((raw[4]&3)<<3)|((raw[5]&224)>>5)]
	out[9] = ulidAlphabet[raw[5]&31]

	// 80-bit randomness -> 16 Crockford Base32 chars
	out[10] = ulidAlphabet[(raw[6]&248)>>3]
	out[11] = ulidAlphabet[((raw[6]&7)<<2)|((raw[7]&192)>>6)]
	out[12] = ulidAlphabet[(raw[7]&62)>>1]
	out[13] = ulidAlphabet[((raw[7]&1)<<4)|((raw[8]&240)>>4)]
	out[14] = ulidAlphabet[((raw[8]&15)<<1)|((raw[9]&128)>>7)]
	out[15] = ulidAlphabet[(raw[9]&124)>>2]
	out[16] = ulidAlphabet[((raw[9]&3)<<3)|((raw[10]&224)>>5)]
	out[17] = ulidAlphabet[raw[10]&31]
	out[18] = ulidAlphabet[(raw[11]&248)>>3]
	out[19] = ulidAlphabet[((raw[11]&7)<<2)|((raw[12]&192)>>6)]
	out[20] = ulidAlphabet[(raw[12]&62)>>1]
	out[21] = ulidAlphabet[((raw[12]&1)<<4)|((raw[13]&240)>>4)]
	out[22] = ulidAlphabet[((raw[13]&15)<<1)|((raw[14]&128)>>7)]
	out[23] = ulidAlphabet[(raw[14]&124)>>2]
	out[24] = ulidAlphabet[((raw[14]&3)<<3)|((raw[15]&224)>>5)]
	out[25] = ulidAlphabet[raw[15]&31]
	return string(out[:])
}
