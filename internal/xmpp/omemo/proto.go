package omemo

import (
	"fmt"

	omemo "github.com/jim-ww/omemo-go"
)

// Minimal protobuf helpers for OMEMOKeyExchange (XEP-0384 §12).
// OMEMOAuthenticatedMessage bytes are already produced by the ratchet as Data.

func protoVarint(n uint64) []byte {
	var b []byte
	for n >= 0x80 {
		b = append(b, byte(n)|0x80)
		n >>= 7
	}
	return append(b, byte(n))
}

func protoFieldBytes(field int, value []byte) []byte {
	tag := protoVarint(uint64(field<<3 | 2))
	out := append(tag, protoVarint(uint64(len(value)))...)
	return append(out, value...)
}

func protoFieldVarint(field int, n uint64) []byte {
	tag := protoVarint(uint64(field << 3))
	return append(tag, protoVarint(n)...)
}

func protoWalk(data []byte, fn func(field int, varint uint64, bytes []byte) error) error {
	i := 0
	for i < len(data) {
		tag, n := readVarint(data[i:])
		if n == 0 {
			return fmt.Errorf("bad protobuf tag")
		}
		i += n
		field := int(tag >> 3)
		wire := tag & 7
		switch wire {
		case 0:
			v, n := readVarint(data[i:])
			if n == 0 {
				return fmt.Errorf("bad varint")
			}
			i += n
			if err := fn(field, v, nil); err != nil {
				return err
			}
		case 2:
			l, n := readVarint(data[i:])
			if n == 0 {
				return fmt.Errorf("bad length")
			}
			i += n
			if i+int(l) > len(data) {
				return fmt.Errorf("truncated protobuf")
			}
			if err := fn(field, 0, data[i:i+int(l)]); err != nil {
				return err
			}
			i += int(l)
		default:
			return fmt.Errorf("unsupported wire type %d", wire)
		}
	}
	return nil
}

func readVarint(b []byte) (uint64, int) {
	var x uint64
	var s uint
	for i := 0; i < len(b); i++ {
		if b[i] < 0x80 {
			if i > 9 {
				return 0, 0
			}
			return x | uint64(b[i])<<s, i + 1
		}
		x |= uint64(b[i]&0x7f) << s
		s += 7
	}
	return 0, 0
}

// EncodeKeyExchange packs KeyExchange + authenticated message into OMEMOKeyExchange bytes.
func EncodeKeyExchange(kx *omemo.KeyExchange, authMsg []byte) ([]byte, error) {
	if kx == nil {
		return authMsg, nil
	}
	var out []byte
	out = append(out, protoFieldVarint(1, uint64(kx.PreKeyID))...)
	out = append(out, protoFieldVarint(2, uint64(kx.SignedPreKeyID))...)
	out = append(out, protoFieldBytes(3, kx.IdentityKey)...)
	out = append(out, protoFieldBytes(4, kx.EphemeralKey)...)
	out = append(out, protoFieldBytes(5, authMsg)...)
	return out, nil
}

// DecodeKeyExchange unpacks OMEMOKeyExchange into KeyExchange + auth message bytes.
func DecodeKeyExchange(data []byte) (*omemo.KeyExchange, []byte, error) {
	kx := &omemo.KeyExchange{}
	var auth []byte
	err := protoWalk(data, func(field int, varint uint64, bytes []byte) error {
		switch field {
		case 1:
			kx.PreKeyID = uint32(varint)
		case 2:
			kx.SignedPreKeyID = uint32(varint)
		case 3:
			kx.IdentityKey = append([]byte(nil), bytes...)
		case 4:
			kx.EphemeralKey = append([]byte(nil), bytes...)
		case 5:
			auth = append([]byte(nil), bytes...)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if len(kx.IdentityKey) == 0 || len(kx.EphemeralKey) == 0 || len(auth) == 0 {
		return nil, nil, fmt.Errorf("incomplete OMEMOKeyExchange")
	}
	return kx, auth, nil
}
