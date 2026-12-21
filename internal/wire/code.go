package wire

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	codePrefix  = "todomux_"
	codeVersion = 1

	checksumSize = 4
)

// A Fingerprint is the SHA-256 of a server's public key (its certificate's
// SubjectPublicKeyInfo). It is all a client goes by to know the server.
type Fingerprint [sha256.Size]byte

// FingerprintOf returns the fingerprint of cert's key.
func FingerprintOf(cert *x509.Certificate) Fingerprint {
	return sha256.Sum256(cert.RawSubjectPublicKeyInfo)
}

// A ConnectionCode is everything a client needs to use a server. What the
// user copies from one machine to another is its [ConnectionCode.Encode].
//
// Formatting one prints the server's name and addresses, never the token.
type ConnectionCode struct {
	// Name is the server's host name, for showing. It may be empty.
	Name string
	// Addresses are where the server can be reached, each a host and port
	// as [ParseAddress] returns it.
	Addresses   []string
	Fingerprint Fingerprint
	Token       string `json:"-"`
}

// String is the server's name and addresses, as "nas (192.168.1.5:8636)".
func (c ConnectionCode) String() string {
	at := strings.Join(c.Addresses, ", ")
	if c.Name == "" {
		return at
	}
	return c.Name + " (" + at + ")"
}

// GoString is String, for %#v.
func (c ConnectionCode) GoString() string { return c.String() }

// Encode returns the code as text, which is a secret: it holds the token.
//
// That is "todomux_" and the base64url of these bytes: the format's version
// (1), the fingerprint, the token, the name, how many addresses there are,
// each of those, and the first 4 bytes of the SHA-256 of all that. Texts are
// preceded by their length and numbers are varints. Every later version must
// keep the version first and the checksum last, so that a code too new can
// be told from a damaged one.
func (c ConnectionCode) Encode() string {
	b := append([]byte{codeVersion}, c.Fingerprint[:]...)
	text := func(s string) {
		b = binary.AppendUvarint(b, uint64(len(s)))
		b = append(b, s...)
	}
	text(c.Token)
	text(c.Name)
	b = binary.AppendUvarint(b, uint64(len(c.Addresses)))
	for _, a := range c.Addresses {
		text(a)
	}
	sum := sha256.Sum256(b)
	return codePrefix + base64.RawURLEncoding.EncodeToString(append(b, sum[:checksumSize]...))
}

var (
	errNotCode     = errors.New("a connection code starts with " + codePrefix + " (`todomux serve code` prints it on the server)")
	errDamagedCode = errors.New("the connection code isn't complete, or has a mistake in it: copy all of it again")
)

// ErrNewerCode is a whole connection code that this todomux can't read.
var ErrNewerCode = errors.New("the connection code is from a newer todomux: update this one")

// ParseConnectionCode reads what [ConnectionCode.Encode] wrote, ignoring
// any spaces and line breaks that copying it added. Its errors are for the
// user and never repeat any of the code.
func ParseConnectionCode(s string) (ConnectionCode, error) {
	var c ConnectionCode
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	s, ok := strings.CutPrefix(s, codePrefix)
	if !ok {
		return c, errNotCode
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil || len(b) <= checksumSize {
		return c, errDamagedCode
	}
	b, sum := b[:len(b)-checksumSize], b[len(b)-checksumSize:]
	if want := sha256.Sum256(b); !bytes.Equal(sum, want[:checksumSize]) {
		return c, errDamagedCode
	}
	if b[0] != codeVersion {
		return c, ErrNewerCode
	}

	// The checksum fits, so what follows can be wrong only if something
	// other than Encode made the code.
	r := codeReader{b: b[1:]}
	copy(c.Fingerprint[:], r.take(uint64(len(c.Fingerprint))))
	c.Token = r.text()
	c.Name = r.text()
	for n := r.number(); n > 0 && !r.bad; n-- {
		addr, err := ParseAddress(r.text())
		if err != nil {
			r.bad = true
		}
		c.Addresses = append(c.Addresses, addr)
	}
	unprintable := func(r rune) bool { return !unicode.IsPrint(r) }
	if r.bad || len(r.b) > 0 || len(c.Addresses) == 0 || c.Token == "" || !ValidToken(c.Token) ||
		!utf8.ValidString(c.Name) || strings.ContainsFunc(c.Name, unprintable) {
		return ConnectionCode{}, errDamagedCode
	}
	return c, nil
}

// A codeReader reads a code's bytes. Once there are too few it is bad, and
// reads only empty values.
type codeReader struct {
	b   []byte
	bad bool
}

func (r *codeReader) take(n uint64) []byte {
	if r.bad || n > uint64(len(r.b)) {
		r.bad = true
		return nil
	}
	taken := r.b[:n]
	r.b = r.b[n:]
	return taken
}

func (r *codeReader) number() uint64 {
	n, size := binary.Uvarint(r.b)
	if r.bad || size <= 0 {
		r.bad = true
		return 0
	}
	r.b = r.b[size:]
	return n
}

func (r *codeReader) text() string { return string(r.take(r.number())) }

// ValidToken reports whether a server's token can go in a request's header:
// whether it is printable ASCII with no spaces.
func ValidToken(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

// ParseAddress checks a server's address, a host and a port such as
// "192.168.1.5:8636", and returns it in its plainest form.
func ParseAddress(s string) (string, error) {
	const example = "want a host and port such as 192.168.1.5:8636"
	host, port, err := net.SplitHostPort(strings.TrimSpace(s))
	if err != nil || host == "" {
		return "", errors.New(example)
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return "", errors.New("want a port from 1 to 65535 after the colon")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return "", errors.New("an address with a zone means nothing on another machine")
		}
		return net.JoinHostPort(ip.String(), port), nil
	}
	if strings.ContainsFunc(host, func(r rune) bool {
		return r != '-' && r != '.' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		return "", errors.New(example)
	}
	return net.JoinHostPort(host, port), nil
}
