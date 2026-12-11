package inbound

import (
	"errors"
	"strings"
)

// Reading Authentication-Results headers (RFC 8601), in one pass over each:
// the authserv-id, then each result (method=result, a reason and
// properties), with comments, quoted strings and folding where the RFC puts
// them. A header that doesn't read whole, as a server writes it, is
// malformed, and the sender checks fail closed on it: a value a sender chose
// and a server echoed (an envelope address, inside a comment or not) can
// break the header's shape, and what reads after the break can't be trusted.

// errMalformed says an Authentication-Results header doesn't read.
var errMalformed = errors.New("malformed Authentication-Results")

// authCheck is one result in an Authentication-Results header: its method,
// its result, and the first value of each of its properties (ptype.property,
// or a bare name such as Microsoft 365's action).
type authCheck struct {
	method, result string
	props          map[string]string
}

// authHeader is one Authentication-Results header, read: the authserv-id
// of the server that wrote it ("" where it names none, as Microsoft 365
// writes it) and its results.
type authHeader struct {
	id     string
	checks []authCheck
}

// arScanner reads one header, lowercased.
type arScanner struct {
	s string
	i int
}

func (p *arScanner) done() bool { return p.i >= len(p.s) }

func (p *arScanner) peek() byte {
	if p.done() {
		return 0
	}
	return p.s[p.i]
}

// cfws skips folding white space and comments, which nest and may hold
// quoted pairs. Inside a comment a quote mark is only a character. It fails
// on a comment left open.
func (p *arScanner) cfws() error {
	for !p.done() {
		switch p.peek() {
		case ' ', '\t', '\r', '\n':
			p.i++
		case '(':
			depth := 0
			for {
				if p.done() {
					return errMalformed
				}
				c := p.s[p.i]
				p.i++
				switch {
				case c == '\\':
					if p.done() {
						return errMalformed
					}
					p.i++
				case c == '(':
					depth++
				case c == ')':
					depth--
				case c < 0x20 && c != '\t' && c != '\r' && c != '\n' || c == 0x7f:
					return errMalformed
				}
				if depth == 0 {
					break
				}
			}
		default:
			return nil
		}
	}
	return nil
}

// isKeyword says c may be in a method, result or property name: letters,
// digits and hyphens (RFC 5321's Keyword).
func isKeyword(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-'
}

// keyword reads a Keyword, or "" where none starts.
func (p *arScanner) keyword() string {
	start := p.i
	for !p.done() && isKeyword(p.peek()) {
		p.i++
	}
	return p.s[start:p.i]
}

// name reads a property's name: keywords joined by dots (header.from,
// smtp.mailfrom), or a single one (reason, action).
func (p *arScanner) name() string {
	start := p.i
	for {
		if p.keyword() == "" {
			p.i = start
			return ""
		}
		if p.peek() != '.' {
			return p.s[start:p.i]
		}
		p.i++
	}
}

// isValue says c may be in a value outside quotes: anything printable but
// white space, the separators and the marks that start comments and quoted
// strings. That takes a token, a domain, an address (whose local part may
// hold = and @) and the base64 of a signature.
func isValue(c byte) bool {
	switch c {
	case ';', '(', ')', '"', '\\', ' ', '\t', '\r', '\n', 0x7f:
		return false
	}
	return c >= 0x21
}

// value reads a value: quoted strings and runs of value characters, side by
// side with nothing between them (a quoted local part and its @domain).
// Quoted strings are kept with their marks, so a value that holds one is
// never taken for a plain domain.
func (p *arScanner) value() (string, error) {
	start := p.i
	for !p.done() {
		c := p.peek()
		switch {
		case c == '"':
			p.i++
			for {
				if p.done() {
					return "", errMalformed
				}
				c := p.s[p.i]
				p.i++
				if c == '"' {
					break
				}
				if c == '\\' {
					if p.done() {
						return "", errMalformed
					}
					p.i++
				} else if c < 0x20 && c != '\t' || c == 0x7f {
					return "", errMalformed
				}
			}
		case isValue(c):
			p.i++
		default:
			return p.s[start:p.i], nil
		}
	}
	return p.s[start:p.i], nil
}

// readAuthHeader reads one Authentication-Results header. When the
// authserv-id read before the header broke, it is returned with the error,
// so a broken header can still be told to be the receiving server's.
func readAuthHeader(header string) (authHeader, error) {
	p := &arScanner{s: strings.ToLower(header)}
	var out authHeader
	if err := p.cfws(); err != nil {
		return out, err
	}
	// The authserv-id, unless the header begins with a result, as Microsoft
	// 365 writes it: an id can't hold an equals sign.
	start := p.i
	method := p.keyword()
	if err := p.cfws(); err != nil {
		return out, err
	}
	if method == "" || p.peek() != '=' && p.peek() != '/' {
		p.i = start
		id, err := p.value()
		if err != nil {
			return out, err
		}
		if id == "" {
			return out, errMalformed
		}
		out.id = id
		if err := p.cfws(); err != nil {
			return out, err
		}
		// A version may follow it.
		if v := p.keyword(); v != "" {
			if strings.Trim(v, "0123456789") != "" {
				return out, errMalformed
			}
			if err := p.cfws(); err != nil {
				return out, err
			}
		}
		if p.done() {
			return out, errMalformed // no results, not even none
		}
		if p.peek() != ';' {
			return out, errMalformed
		}
		p.i++
	} else {
		p.i = start
	}
	for {
		if err := p.cfws(); err != nil {
			return out, err
		}
		if p.done() {
			return out, nil
		}
		if p.peek() == ';' { // an empty one, as at the end of Microsoft 365's
			p.i++
			continue
		}
		c, err := p.result()
		if err != nil {
			return out, err
		}
		if c.method != "" {
			out.checks = append(out.checks, c)
		}
		if p.done() {
			return out, nil
		}
		if p.peek() != ';' {
			return out, errMalformed
		}
		p.i++
	}
}

// result reads one result, from its method to the semicolon after it, or
// "none" (no method), which says the server checked nothing.
func (p *arScanner) result() (authCheck, error) {
	c := authCheck{method: p.keyword(), props: map[string]string{}}
	if c.method == "" {
		return c, errMalformed
	}
	if err := p.cfws(); err != nil {
		return c, err
	}
	if c.method == "none" && (p.done() || p.peek() == ';') {
		return authCheck{}, nil
	}
	if p.peek() == '/' { // a method's version
		p.i++
		if err := p.cfws(); err != nil {
			return c, err
		}
		if p.keyword() == "" {
			return c, errMalformed
		}
		if err := p.cfws(); err != nil {
			return c, err
		}
	}
	if p.peek() != '=' {
		return c, errMalformed
	}
	p.i++
	if err := p.cfws(); err != nil {
		return c, err
	}
	if c.result = p.keyword(); c.result == "" {
		return c, errMalformed
	}
	for {
		if err := p.cfws(); err != nil {
			return c, err
		}
		if p.done() || p.peek() == ';' {
			return c, nil
		}
		// Anything else glued on (a mark, a quote) is no name.
		name := p.name()
		if name == "" {
			return c, errMalformed
		}
		if err := p.cfws(); err != nil {
			return c, err
		}
		if p.peek() != '=' {
			return c, errMalformed
		}
		p.i++
		if err := p.cfws(); err != nil {
			return c, err
		}
		v, err := p.value()
		if err != nil {
			return c, err
		}
		if _, seen := c.props[name]; !seen {
			c.props[name] = v
		}
	}
}

// receivedChecks are the results of the server that received the mail: its
// Authentication-Results header, which comes first, and every other one
// carrying the same authserv-id (some servers write a header for each kind
// of check). A header with another id, or none, below the first may be the
// sender's own and is left out, unless it can't be read as far as its id.
// ok is false when one of the server's own doesn't read whole.
func (m *Message) receivedChecks() (checks []authCheck, ok bool) {
	fields := m.header.FieldsByKey("Authentication-Results")
	first := true
	var id string
	for fields.Next() {
		h, err := readAuthHeader(fields.Value())
		if first {
			if err != nil {
				return nil, false
			}
			first, id = false, h.id
			checks = h.checks
			continue
		}
		// Without an id of its own, a header can't be told to be the
		// server's: Microsoft 365 writes its results in one.
		if id == "" || h.id != id {
			continue
		}
		if err != nil {
			return nil, false
		}
		checks = append(checks, h.checks...)
	}
	return checks, true
}
