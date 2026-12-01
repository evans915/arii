package session

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/netip"
	"strings"
)

// relay:  secret(9) | checksum(1)                      16 chars
// direct: IPv4(4) | port(2) | secret(8) | checksum(1)  24 chars
const (
	secretLen      = 8
	relaySecretLen = 9

	directBytes = 4 + 2 + secretLen + 1
	relayBytes  = relaySecretLen + 1
)

var crockford = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

var ErrBadCode = errors.New("that doesn't look like a valid join code")

type Target struct {
	Relay  bool
	Addr   netip.AddrPort
	Secret []byte
}

func EncodeCode(ip netip.Addr, port uint16, secret []byte) string {
	b := make([]byte, 0, directBytes)
	ip4 := ip.As4()
	b = append(b, ip4[:]...)
	b = binary.BigEndian.AppendUint16(b, port)
	b = append(b, secret[:secretLen]...)
	return render(b)
}

func EncodeRelayCode(secret []byte) string {
	return render(append([]byte(nil), secret[:relaySecretLen]...))
}

func render(b []byte) string {
	sum := sha256.Sum256(b)
	raw := crockford.EncodeToString(append(b, sum[0]))
	var out strings.Builder
	for i := 0; i < len(raw); i += 4 {
		if i > 0 {
			out.WriteByte('-')
		}
		out.WriteString(raw[i:min(i+4, len(raw))])
	}
	return out.String()
}

func ParseCode(code string) (Target, error) {
	var clean strings.Builder
	for _, r := range strings.ToUpper(code) {
		switch {
		case r == 'O':
			clean.WriteByte('0')
		case r == 'I' || r == 'L':
			clean.WriteByte('1')
		case (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z'):
			clean.WriteRune(r)
		case r == '-' || r == ' ' || r == '\t':
		default:
			return Target{}, ErrBadCode
		}
	}
	s := clean.String()
	// base32 drops leftover bits, so an extra character could still decode.
	if len(s) != 16 && len(s) != 24 {
		return Target{}, ErrBadCode
	}
	b, err := crockford.DecodeString(s)
	if err != nil || (len(b) != directBytes && len(b) != relayBytes) {
		return Target{}, ErrBadCode
	}
	body := b[:len(b)-1]
	if sum := sha256.Sum256(body); sum[0] != b[len(b)-1] {
		return Target{}, ErrBadCode
	}

	if len(b) == relayBytes {
		return Target{Relay: true, Secret: append([]byte(nil), body...)}, nil
	}
	ip := netip.AddrFrom4([4]byte(body[0:4]))
	port := binary.BigEndian.Uint16(body[4:6])
	if port == 0 || ip.IsUnspecified() {
		return Target{}, ErrBadCode
	}
	return Target{Addr: netip.AddrPortFrom(ip, port), Secret: append([]byte(nil), body[6:]...)}, nil
}

// One-way, so the relay never learns the secret.
func roomID(secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("arii relay room v1"))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}
