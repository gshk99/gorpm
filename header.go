/* -*- mode:go; coding:utf-8; -*-
 * author: Eugene G. Zamriy <eugene@zamriy.info>
 * created: 25.11.2013 21:43
 * description: Mostly 1:1 bindings to the functions defined in header.h
 */

package rpm

/*
#cgo LDFLAGS: -lrpm
#include <rpm/rpmlib.h>

const char * headerGetString_grapper(Header h, int tag) {
    return headerGetString(h, tag);
}

uint64_t headerGetNumber_grapper(Header h, int tag) {
    return headerGetNumber(h, tag);
}

int headerIsEntry_grapper(Header h, int tag) {
    return headerIsEntry(h, tag);
}
*/
import "C"

import (
	"errors"
	"strings"
)

type Header struct {
	c_header C.Header
}

// NewHeader (headerNew in RPM) creates new (empty) header instance.
func NewHeader() *Header {
	return &Header{c_header: C.headerNew()}
}

// Free (headerFree in RPM) dereferences a header instance.
func (hdr *Header) Free() {
	C.headerFree(hdr.c_header)
}

// IsSource (headerIsSource in RPM) checks if header is a source or binary
// package header.
// Returns true if source, false if binary.
func (hdr *Header) IsSource() bool {
	return int(C.headerIsSource(hdr.c_header)) == 1
}

// GetString (headerGetString in RPM) returns a simple string tag from header.
func (hdr *Header) GetString(tag RpmTag) (string, error) {
	c_str := C.headerGetString_grapper(hdr.c_header, C.int(tag))
	if c_str == nil {
		return "", errors.New("undefined tag value")
	}
	return C.GoString(c_str), nil
}

// GetStringArray (headerGet/rpmtdNew/rpmtdNextString/rpmtdFreeData in RPM)
// fetches the header tag as an array of strings. It returns an empty slice
// and an error if the tag is not present in the header. String data is copied
// into Go-managed memory, so the returned slice is safe to use after the
// Header is freed.
func (hdr *Header) GetStringArray(tag RpmTag) ([]string, error) {
	td := C.rpmtdNew()
	defer C.rpmtdFree(td)

	if C.headerGet(hdr.c_header, C.int(tag), td, C.HEADERGET_EXT|C.HEADERGET_MINMEM) == 0 {
		return []string{}, errors.New("undefined tag value")
	}
	total := uint32(C.rpmtdCount(td))

	result := make([]string, 0, total)

	for i := 0; i < int(total); i++ {
		cItem := C.rpmtdNextString(td)
		if cItem == nil {
			return result, errors.New("item is nil")
		}

		result = append(result, C.GoString(cItem))
	}
	C.rpmtdFreeData(td)

	return result, nil
}

// GetStringMap (headerGet/rpmtdSetIndex/rpmtdGetString/rpmtdFreeData in RPM)
// builds a map by pairing two parallel string tags from the header: keyTag
// provides the keys, tag provides the values. Values are matched to keys by
// their position (index) within the tag data. It returns an empty map and an
// error if either tag is missing or has no usable data.
//
// A typical use is pairing RPMTAG_HEADERI18NTABLE (keys) with RPMTAG_SUMMARY or a
// similar value tag, so that callers get a name -> value lookup in one call.
func (hdr *Header) GetStringMap(keyTag RpmTag, tag RpmTag) (map[string]string, error) {
	keytd := C.rpmtdNew()
	defer C.rpmtdFree(keytd)

	td := C.rpmtdNew()
	defer C.rpmtdFree(td)

	if C.headerGet(hdr.c_header, C.int(keyTag), keytd, C.HEADERGET_MINMEM) == 0 {
		return map[string]string{}, errors.New("can not get keys by tag")
	}

	if C.headerGet(hdr.c_header, C.int(tag), td, C.HEADERGET_RAW|C.HEADERGET_MINMEM) == 0 {
		return map[string]string{}, errors.New("can not get values by tag")
	}

	result := make(map[string]string)

	for i := C.int32_t(0); i < C.int32_t(C.rpmtdCount(keytd)); i++ {
		C.rpmtdSetIndex(keytd, i)
		C.rpmtdSetIndex(td, i)

		key := C.GoString(C.rpmtdGetString(keytd))
		if key == "" {
			continue
		}

		result[key] = C.GoString(C.rpmtdGetString(td))
	}

	C.rpmtdFreeData(keytd)
	C.rpmtdFreeData(td)

	return result, nil
}

// GetNumber (headerGetNumber in RPM) returns a simple number tag from header.
func (hdr *Header) GetNumber(tag RpmTag) int64 {
	return int64(C.headerGetNumber_grapper(hdr.c_header, C.int(tag)))
}

// IsEntry (headerIsEntry in RPM) checks if tag exists in header.
// Returns true on success, false on failure.
func (hdr *Header) IsEntry(tag RpmTag) bool {
	return int(C.headerIsEntry_grapper(hdr.c_header, C.int(tag))) == 1
}

// GetDependencies (headerGet/rpmtdNextString/rpmtdNextUint32 in RPM)
// reads three parallel header tags — dependency names (nameTag), versions
// (verTag) and sense/relation flags (flagTag) — and zips them into a slice of
// {Name, Operator, Version} entries. Entries carrying the RPMSENSE_RPMLIB
// flag (internal rpmlib(...) dependencies) are filtered out of the result.
//
// Typical tags are RPMTAG_REQUIRENAME/REQUIREVERSION/REQUIREFLAGS for
// Requires, and the PROVIDES/PROVIDESVERSION/PROVIDESFLAGS equivalents.
// The parallel tags are expected to have the same length; entries with a
// missing version or flag are still emitted, with an empty Version or
// Operator respectively.
func (hdr *Header) GetDependencies(nameTag, verTag, flagTag RpmTag) ([]struct{ Name, Operator, Version string }, error) {
	tdNames := C.rpmtdNew()
	defer C.rpmtdFree(tdNames)
	tdVers := C.rpmtdNew()
	defer C.rpmtdFree(tdVers)
	tdFlags := C.rpmtdNew()
	defer C.rpmtdFree(tdFlags)

	if C.headerGet(hdr.c_header, C.int(nameTag), tdNames, C.HEADERGET_MINMEM) == 0 {
		return make([]struct{ Name, Operator, Version string }, 0), nil
	}
	defer C.rpmtdFreeData(tdNames)

	C.headerGet(hdr.c_header, C.int(verTag), tdVers, C.HEADERGET_MINMEM)
	defer C.rpmtdFreeData(tdVers)

	C.headerGet(hdr.c_header, C.int(flagTag), tdFlags, C.HEADERGET_MINMEM)
	defer C.rpmtdFreeData(tdFlags)

	n := C.rpmtdCount(tdNames)
	if C.rpmtdCount(tdVers) != n || C.rpmtdCount(tdFlags) != n {
		return nil, errors.New("dependency tag count mismatch")
	}

	result := make([]struct{ Name, Operator, Version string }, 0, int(n))

	for i := C.int32_t(0); i < C.int32_t(n); i++ {
		C.rpmtdSetIndex(tdNames, i)
		C.rpmtdSetIndex(tdVers, i)
		C.rpmtdSetIndex(tdFlags, i)

		cName := C.rpmtdGetString(tdNames)
		if cName == nil {
			continue
		}
		name := C.GoString(cName)

		var ver string
		if cVer := C.rpmtdGetString(tdVers); cVer != nil {
			ver = C.GoString(cVer)
		}

		var flags uint32
		if pFlag := C.rpmtdGetUint32(tdFlags); pFlag != nil {
			flags = uint32(*pFlag)
		}

		if (flags & C.RPMSENSE_RPMLIB) != 0 {
			continue
		}

		result = append(result, struct{ Name, Operator, Version string }{
			Name:     name,
			Operator: formatSenseFlags(flags),
			Version:  ver,
		})
	}

	return result, nil
}

func formatSenseFlags(flags uint32) string {
	var op strings.Builder
	if (flags & C.RPMSENSE_LESS) != 0 {
		op.WriteByte('<')
	}
	if (flags & C.RPMSENSE_GREATER) != 0 {
		op.WriteByte('>')
	}
	if (flags & C.RPMSENSE_EQUAL) != 0 {
		op.WriteByte('=')
	}
	return op.String()
}
