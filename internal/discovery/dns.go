package discovery

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"strings"
)

// RFC 1035 §§3.4.1 and 4 checked 2026-12-10 for IPv4 records, DNS headers,
// compression and the maximum UDP message size for legacy queries.
const (
	dnsHeaderLen   = 12
	legacyDNSLimit = 512
	maxNameLen     = 255
	typeA          = 1
	classIN        = 1
)

func encodeName(host string) ([]byte, bool) {
	if len(host) > maxNameLen-2 {
		return nil, false
	}
	wire := make([]byte, 0, len(host)+2)
	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return nil, false
		}
		wire = append(wire, byte(len(label)))
		for i := range len(label) {
			ch := label[i]
			if 'A' <= ch && ch <= 'Z' {
				ch += 'a' - 'A'
			}
			if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
				return nil, false
			}
			wire = append(wire, ch)
		}
	}
	return append(wire, 0), true
}

func makeQuery(id uint16, wire []byte) []byte {
	query := make([]byte, dnsHeaderLen, dnsHeaderLen+len(wire)+4)
	binary.BigEndian.PutUint16(query, id)
	binary.BigEndian.PutUint16(query[4:], 1)
	return append(append(query, wire...), 0, typeA, 0, classIN)
}

func parseReply(packet []byte, id uint16, wire []byte) []netip.Addr {
	if len(packet) < dnsHeaderLen || len(packet) > legacyDNSLimit || binary.BigEndian.Uint16(packet) != id {
		return nil
	}
	// Require a response to a standard query, with no truncation or error.
	if flags := binary.BigEndian.Uint16(packet[2:]); flags&0xfa0f != 0x8000 {
		return nil
	}
	if binary.BigEndian.Uint16(packet[4:]) != 1 {
		return nil
	}
	question, next, ok := readName(packet, dnsHeaderLen)
	if !ok || !bytes.Equal(question, wire) || next+4 > len(packet) ||
		binary.BigEndian.Uint16(packet[next:]) != typeA || binary.BigEndian.Uint16(packet[next+2:]) != classIN {
		return nil
	}
	next += 4
	answers := int(binary.BigEndian.Uint16(packet[6:]))
	count := answers + int(binary.BigEndian.Uint16(packet[8:])) + int(binary.BigEndian.Uint16(packet[10:]))
	if count > (len(packet)-next)/11 {
		return nil
	}
	var addrs []netip.Addr
	for i := range count {
		owner, header, ok := readName(packet, next)
		if !ok || header+10 > len(packet) {
			return nil
		}
		length := int(binary.BigEndian.Uint16(packet[header+8:]))
		data := header + 10
		next = data + length
		if next > len(packet) {
			return nil
		}
		if i >= answers || length != 4 || !bytes.Equal(owner, wire) ||
			binary.BigEndian.Uint16(packet[header:]) != typeA ||
			binary.BigEndian.Uint16(packet[header+2:]) != classIN ||
			binary.BigEndian.Uint32(packet[header+4:]) == 0 {
			continue
		}
		addr := netip.AddrFrom4([4]byte(packet[data:next]))
		if addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast() {
			addrs = append(addrs, addr)
		}
	}
	if next != len(packet) {
		return nil
	}
	return addrs
}

// readName expands a name into DNS label form so label boundaries survive
// comparison. Pointers must refer to earlier bytes in the message.
func readName(packet []byte, start int) ([]byte, int, bool) {
	var name [maxNameLen]byte
	length, next, boundary := 0, -1, len(packet)
	for offset := start; offset < boundary; {
		size := int(packet[offset])
		if size&0xc0 == 0xc0 {
			if offset+1 >= boundary {
				break
			}
			pointer := (size&0x3f)<<8 | int(packet[offset+1])
			if pointer < dnsHeaderLen || pointer >= offset {
				break
			}
			if next == -1 {
				next = offset + 2
			}
			// The pointed-to suffix has to end before this pointer.
			boundary, offset = offset, pointer
			continue
		}
		if size == 0 {
			if next == -1 {
				next = offset + 1
			}
			return name[:length+1], next, true
		}
		end := offset + 1 + size
		if size > 63 || end > boundary || length+1+size >= len(name) {
			break
		}
		name[length] = byte(size)
		length++
		for _, ch := range packet[offset+1 : end] {
			if 'A' <= ch && ch <= 'Z' {
				ch += 'a' - 'A'
			}
			name[length] = ch
			length++
		}
		offset = end
	}
	return nil, 0, false
}
