/* -*- mode:go; coding:utf-8; -*-
 * author: Eugene Zamriy <eugene@zamriy.info>
 * created: 2015-12-19
 * description: Mostly 1:1 bindings to the functions defined in rpmbuild.h.
 */

package rpm

/*
#cgo LDFLAGS: -lrpm -lrpmbuild
#include <rpm/rpmbuild.h>
#include <rpm/rpmspec.h>
*/
import "C"
import (
	"errors"
	"unsafe"
)

type RpmBuildFlag uint32

const (
	RPMBUILD_NONE          = RpmBuildFlag(C.RPMBUILD_NONE)
	RPMBUILD_PREP          = RpmBuildFlag(C.RPMBUILD_PREP)          // execute %prep
	RPMBUILD_BUILD         = RpmBuildFlag(C.RPMBUILD_BUILD)         // execute %build
	RPMBUILD_INSTALL       = RpmBuildFlag(C.RPMBUILD_INSTALL)       // execute install
	RPMBUILD_CHECK         = RpmBuildFlag(C.RPMBUILD_CHECK)         // execute %check
	RPMBUILD_CLEAN         = RpmBuildFlag(C.RPMBUILD_CLEAN)         // execute %clean
	RPMBUILD_FILECHECK     = RpmBuildFlag(C.RPMBUILD_FILECHECK)     // check %files manifest
	RPMBUILD_PACKAGESOURCE = RpmBuildFlag(C.RPMBUILD_PACKAGESOURCE) // create source package
	RPMBUILD_PACKAGEBINARY = RpmBuildFlag(C.RPMBUILD_PACKAGEBINARY) // create binary package(s)
	RPMBUILD_RMSOURCE      = RpmBuildFlag(C.RPMBUILD_RMSOURCE)      // remove source(s) and patch(s)
	RPMBUILD_RMBUILD       = RpmBuildFlag(C.RPMBUILD_RMBUILD)       // remove build sub-tree
	RPMBUILD_STRINGBUF     = RpmBuildFlag(C.RPMBUILD_STRINGBUF)     // internal use only
	RPMBUILD_RMSPEC        = RpmBuildFlag(C.RPMBUILD_RMSPEC)        // remove spec file
	RPMBUILD_FILE_FILE     = RpmBuildFlag(C.RPMBUILD_FILE_FILE)     // rpmSpecPkgGetSection: %files -f
	RPMBUILD_FILE_LIST     = RpmBuildFlag(C.RPMBUILD_FILE_LIST)     // rpmSpecPkgGetSection: %files
	RPMBUILD_POLICY        = RpmBuildFlag(C.RPMBUILD_POLICY)        // rpmSpecPkgGetSection: %policy
)

var RPMBUILD_NOBUILD = sanitizeRpmbuilNobuild() // don't execute or package

type Spec struct {
	rpmSpec C.rpmSpec
}

// SpecParse (rpmSpecParse in RPM) parses spec file into Spec structure.
func SpecParse(specFile string, specFlags RpmSpecFlag) *Spec {
	cSpecFile := C.CString(specFile)
	defer C.free(unsafe.Pointer(cSpecFile))
	rpmSpec := C.rpmSpecParse(cSpecFile, C.rpmSpecFlags(specFlags), nil)
	return &Spec{rpmSpec: rpmSpec}
}

// Free (rpmSpecFree in RPM) destroys Spec structure.
func (spec *Spec) Free() {
	C.rpmSpecFree(spec.rpmSpec)
}

// SourceHeader (rpmSpecSourceHeader in RPM) returns the header of the src-RPM
// that would be built from the spec file.
func (spec *Spec) SourceHeader() *Header {
	cHeader := C.rpmSpecSourceHeader(spec.rpmSpec)
	return &Header{c_header: cHeader}
}

// GetPackagesHeaders (rpmSpecPkgIterInit/rpmSpecPkgIterNext/rpmSpecPkgHeader in RPM)
// walks the spec file's package list and returns a map from package name to the
// header of the binary package that would be built. The returned headers are
// owned by the Spec and must not be freed by the caller.
func (spec *Spec) GetPackagesHeaders() map[string]*Header {
	headers := make(map[string]*Header)

	pkgIter := C.rpmSpecPkgIterInit(spec.rpmSpec)
	if pkgIter == nil {
		return headers
	}
	defer C.rpmSpecPkgIterFree(pkgIter)

	for {
		pkg := C.rpmSpecPkgIterNext(pkgIter)
		if pkg == nil {
			break
		}

		header := C.rpmSpecPkgHeader(pkg)
		c_str := C.headerGetString(header, C.RPMTAG_NAME)
		if c_str == nil {
			continue
		}

		headers[C.GoString(c_str)] = &Header{c_header: header}

	}

	return headers
}

// Sources (rpmSpecSrcIterInit/rpmSpecSrcIterNext/rpmSpecSrcFlags/rpmSpecSrcFilename in RPM)
// iterates over the sources declared in the spec file and returns a map from
// source number (as in %{SOURCE<N>}) to its filename. If fullPath is true,
// the returned filenames include the directory prefix as resolved by RPM
// (respecting %{_sourcedir} etc.); otherwise only the bare filenames are returned.
func (spec *Spec) Sources(fullPath bool) (map[int]string, error) {
	return spec.sources(fullPath, true)
}

// Patches (rpmSpecSrcIterInit/rpmSpecSrcIterNext/rpmSpecSrcFlags/rpmSpecSrcFilename in RPM)
// iterates over the patches declared in the spec file and returns a map from
// patch number (as in %{PATCH<N>}) to its filename. If fullPath is true,
// the returned filenames include the directory prefix as resolved by RPM
// (respecting %{_sourcedir} etc.); otherwise only the bare filenames are returned.
func (spec *Spec) Patches(fullPath bool) (map[int]string, error) {
	return spec.sources(fullPath, false)
}

// sources is the common implementation behind Sources and Patches: it walks
// the spec's source list, keeps only entries whose flags include either
// RPMBUILD_ISSOURCE (isSource == true) or RPMBUILD_ISPATCH (isSource == false),
// and collects their numbers and filenames into a map.
func (spec *Spec) sources(fullPath bool, isSource bool) (map[int]string, error) {
	iter := C.rpmSpecSrcIterInit(spec.rpmSpec)
	if iter == nil {
		return map[int]string{}, errors.New("source iterator init error")
	}
	defer C.rpmSpecSrcIterFree(iter)

	result := make(map[int]string)

	for {
		src := C.rpmSpecSrcIterNext(iter)
		if src == nil {
			break
		}

		want := C.rpmSourceFlags(C.RPMBUILD_ISPATCH)

		if isSource {
			want = C.rpmSourceFlags(C.RPMBUILD_ISSOURCE)
		}

		if (C.rpmSpecSrcFlags(src) & want) == 0 {
			continue
		}

		num := int(C.rpmSpecSrcNum(src))

		source := C.rpmSpecSrcFilename(src, cBool(fullPath))

		if source != nil {
			result[num] = C.GoString(source)
		}

	}

	return result, nil
}

func sanitizeRpmbuilNobuild() RpmBuildFlag {
	rpmbuildNobuild := C.RPMBUILD_NOBUILD
	if rpmbuildNobuild < 0 {
		return RpmBuildFlag(rpmbuildNobuild + (1 << 32))
	}
	return RpmBuildFlag(rpmbuildNobuild)
}

func cBool(expression bool) C.int {
	if expression {
		return 1
	}
	return 0
}
