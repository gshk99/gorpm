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

func (hdr *Header) GetStringArray(tag RpmTag) ([]string, error) {
	td := C.rpmtdNew()
	defer func() {
		C.rpmtdFree(td)
	}()

	if C.headerGet(hdr.c_header, C.int(tag), td, C.HEADERGET_EXT|C.HEADERGET_MINMEM) == 0 {
		return []string{}, errors.New("undefined tag value")
	}
	total := uint32(C.rpmtdCount(td))

	result := make([]string, 0, total)

	for i := 0; i < int(total); i++ {
		cItem := C.rpmtdNextString(td)
		if cItem == nil {
			break
		}

		result = append(result, C.GoString(cItem))
	}
	C.rpmtdFreeData(td)

	return result, nil
}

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

	keyTotal := int(C.rpmtdCount(keytd))
	for i := 0; i < keyTotal; i++ {
		key := C.GoString(C.rpmtdNextString(keytd))
		idx := C.rpmtdGetIndex(keytd)

		if C.rpmtdSetIndex(td, idx) == idx {
			value := C.GoString(C.rpmtdGetString(td))
			result[key] = value
		}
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

	result := make([]struct{ Name, Operator, Version string }, 0)
	for {
		cName := C.rpmtdNextString(tdNames)
		if cName == nil {
			break
		}
		name := C.GoString(cName)
		var ver string
		if cVer := C.rpmtdNextString(tdVers); cVer != nil {
			ver = C.GoString(cVer)
		}

		var flags uint32
		if pFlag := C.rpmtdNextUint32(tdFlags); pFlag != nil {
			flags = uint32(*pFlag)
		}

		if (flags & C.RPMSENSE_RPMLIB) != 0 {
			continue
		}

		item := struct{ Name, Operator, Version string }{
			Name:     name,
			Operator: formatSenseFlags(flags),
			Version:  ver,
		}

		result = append(result, item)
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
