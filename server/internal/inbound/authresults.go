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
//
// Some shapes read but are taken for such a break all the same, since no
// server writes them and a sender's words can: a semicolon inside a comment
// or quoted string (a result cut in two), a comment holding an odd number of
// quote marks (a quoted address that a parenthesis inside it cut short), a
// property named twice in one result (the first, the sender's, would count),
// and after a comment, a property's value or a name that is neither
// ptype.property nor reason or Microsoft 365's action (the start of the
// address's second copy, swallowed as a value).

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
	// comment says the last cfws skipped a comment.
	comment bool
}

func (p *arScanner) done() bool { return p.i >= len(p.s) }

func (p *arScanner) peek() byte {
	if p.done() {
		return 0
	}
	return p.s[p.i]
}

// cfws skips folding white space and comments, which nest and may hold
// quoted pairs. Inside a comment a quote mark is only a character, but one
// left without its pair, or a semicolon, fails, as does a comment left open.
func (p *arScanner) cfws() error {
	p.comment = false
	for !p.done() {
		switch p.peek() {
		case ' ', '\t', '\r', '\n':
			p.i++
		case '(':
			p.comment = true
			depth, quotes := 0, 0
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
				case c == '"':
					quotes++
				case c == ';':
					return errMalformed
				case c < 0x20 && c != '\t' && c != '\r' && c != '\n' || c == 0x7f:
					return errMalformed
				}
				if depth == 0 {
					break
				}
			}
			if quotes%2 != 0 {
				return errMalformed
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
				} else if c == ';' || c < 0x20 && c != '\t' || c == 0x7f {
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
		afterComment := p.comment
		name := p.name()
		if name == "" {
			return c, errMalformed
		}
		if afterComment && !strings.Contains(name, ".") && name != "reason" && name != "action" {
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
		if p.comment {
			return c, errMalformed
		}
		v, err := p.value()
		if err != nil {
			return c, err
		}
		if _, seen := c.props[name]; seen {
			return c, errMalformed
		}
		c.props[name] = v
	}
}

// receivedChecks are the results of the server that received the mail: its
// Authentication-Results header, which comes first (top), and the others it
// wrote at the same time with the same authserv-id (below; some servers
// write a header for each kind of check): those above the next Received
// header, which is the receiving server's own (a milter's headers go above
// it) or one from before it reached that server. Everything below that came
// with the mail: an earlier hop's results (mail forwarded from one Gmail
// account to another carries the first one's mx.google.com header) or the
// sender's own words, whatever id they claim. A header with another id, or
// none, is left out, unless it can't be read as far as its id. ok is false
// when one of the server's own doesn't read whole.
//
// Even above that Received, a sender who hands mail straight to a server
// that writes its header below its own Received (as Gmail does) can put a
// header of the same id right under it, so what is below is only ever taken
// against the mail (Forged).
func (m *Message) receivedChecks() (top, below []authCheck, ok bool) {
	fields := m.header.Fields() // from the top
	first := true
	var id string
	for fields.Next() {
		switch fields.Key() {
		case "Received":
			if !first {
				return top, below, true
			}
			continue
		case "Authentication-Results":
		default:
			continue
		}
		h, err := readAuthHeader(fields.Value())
		if first {
			if err != nil {
				return nil, nil, false
			}
			first, id = false, h.id
			top = h.checks
			continue
		}
		// Without an id of its own, a header can't be told to be the
		// server's: Microsoft 365 writes its results in one.
		if id == "" || h.id != id {
			continue
		}
		if err != nil {
			return nil, nil, false
		}
		below = append(below, h.checks...)
	}
	return top, below, true
}
