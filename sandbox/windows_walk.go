// windows_walk.go: what the granted trees hold, before and after a run
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	stderrors "errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"github.com/agilira/go-errors"
	"golang.org/x/sys/windows"
)

// Two things a path-based grant cannot see, so the granted trees are
// walked:
//   - a file with more than one name (a hard link) has one set of
//     permissions for all of them: a grant reaching one name reaches the
//     file under every other. A file one of whose names is hidden,
//     read-only, protected, or in mounts that give different access is
//     kept from the run altogether, under every name; one whose names all
//     get the same access stays as granted;
//   - a program may give what it creates permissions of its own (any
//     AppContainer, everyone), which would outlive the run. What exists in
//     the writable mounts is noted before the run; whatever is new after
//     it gets plain inherited permissions back. A run whose process died
//     cannot be compared: the next sandbox strips every entry naming an
//     AppContainer from what it had writable.

// objectID is a file or directory, whatever its names.
type objectID struct{ volume, high, low uint32 }

// objectInfo is the object at path (not followed if a link), its number
// of names, and whether it is a reparse point.
func objectInfo(path string) (objectID, uint32, bool, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return objectID{}, 0, false, err
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return objectID{}, 0, false, err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		return objectID{}, 0, false, err
	}
	return objectID{fi.VolumeSerialNumber, fi.FileIndexHigh, fi.FileIndexLow}, fi.NumberOfLinks, fi.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
}

// maxObjects bounds what one run's mounts may hold: a walk is made of
// them before and after the run.
const maxObjects = 200_000

// scan is what the mounts hold before a run.
type scan struct {
	linked   []string          // files with more than one name, one of them restricted
	existing map[objectID]bool // what the writable mounts hold
	seen     int
	zones    zones
}

func scanMounts(grants []windowsGrant, protected []string) (scan, error) {
	s := scan{existing: map[objectID]bool{}, zones: zones{grants: grants, protected: protected}}
	for _, g := range grants {
		if g.closed {
			continue // what it shows are grants of their own
		}
		if err := s.walk(g); err != nil {
			return s, err
		}
	}
	return s, nil
}

func (s *scan) walk(g windowsGrant) error {
	return filepath.WalkDir(g.real, func(p string, d fs.DirEntry, err error) error {
		if err == nil {
			err = s.note(g, p, d)
		}
		if err != nil {
			return errors.Wrap(err, ErrGrant, "cannot read granted path "+p+": "+err.Error())
		}
		return nil
	})
}

func (s *scan) note(g windowsGrant, p string, d fs.DirEntry) error {
	if s.seen++; s.seen > maxObjects {
		return errors.New(ErrGrant, "the mounts hold too much to be granted (more than "+strconv.Itoa(maxObjects)+" objects)")
	}
	id, links, _, err := objectInfo(p)
	if err != nil {
		return err
	}
	if g.Writable {
		s.existing[id] = true
	}
	if !d.Type().IsRegular() || links < 2 {
		return nil
	}
	names, err := linkNames(p)
	if err != nil || s.zones.restricted(names) {
		s.linked = append(s.linked, p) // names unknown: kept, to be safe
	}
	return nil
}

// resetCreated gives back plain inherited permissions to what is in the
// roots and not in existing: what the run created. What cannot be reset
// is reported, and the rest still done.
func resetCreated(roots []string, existing map[objectID]bool) error {
	var errs []error
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
			if err == nil {
				err = resetOne(p, existing)
			}
			if err != nil && !stderrors.Is(err, fs.ErrNotExist) {
				errs = append(errs, errors.Wrap(err, ErrGrant, "cannot reset what the program made at "+p+": "+err.Error()))
			}
			return nil
		})
	}
	return stderrors.Join(errs...)
}

// resetOne resets p when the run made it, skipping reparse points so a
// junction planted inside a writable mount never resets a host target.
func resetOne(p string, existing map[objectID]bool) error {
	id, _, isReparse, err := objectInfo(p)
	if err != nil || isReparse || existing[id] {
		return err
	}
	return inheritOnly(p)
}

// stripContainers removes every entry naming an AppContainer or a
// capability (S-1-15-…), but those of the runs in keep, from what is in
// the roots.
func stripContainers(roots []string, keep map[string]bool) error {
	var errs []error
	for _, root := range roots {
		errs = append(errs, filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			return dropContainerEntries(p, keep)
		}))
	}
	return stderrors.Join(errs...)
}

// inheritOnly makes path's permissions plain inheritance from its folder:
// no entry of its own, not protected. A path that has none already, or is
// a reparse point, is left alone.
// emptyDACL is a DACL with no entry.
func emptyDACL() (*windows.ACL, error) {
	sd, err := windows.SecurityDescriptorFromString("D:")
	if err != nil {
		return nil, err
	}
	empty, _, err := sd.DACL()
	if err == nil && empty == nil {
		err = stderrors.New("no DACL")
	}
	return empty, err
}

func inheritOnly(path string) error {
	own, err := hasOwnEntries(path)
	if err != nil || !own {
		return err
	}
	empty, err := emptyDACL()
	if err != nil {
		return errors.Wrap(err, ErrGrant, "cannot reset the permissions of "+path+": "+err.Error())
	}
	h, isReparse, err := openSecurityHandle(path, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		if stderrors.Is(err, windows.ERROR_FILE_NOT_FOUND) || stderrors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return nil
		}
		return errors.Wrap(err, ErrGrant, "cannot reset the permissions of "+path+": "+err.Error())
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if isReparse {
		return nil
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, empty, nil); err != nil {
		return errors.Wrap(err, ErrGrant, "cannot reset the permissions of "+path+": "+err.Error())
	}
	return nil
}

// hasOwnEntries says whether path's DACL is protected or holds an entry
// of its own (not inherited); false for reparse points.
func hasOwnEntries(path string) (bool, error) {
	sd, dacl, err := daclOf(path)
	if err != nil || sd == nil {
		return false, err
	}
	if control, _, err := sd.Control(); err != nil || control&windows.SE_DACL_PROTECTED != 0 || dacl == nil {
		return true, nil
	}
	own := false
	err = eachACE(dacl, func(ace *windows.ACCESS_ALLOWED_ACE) {
		own = own || ace.Header.AceFlags&windows.INHERITED_ACE == 0
	})
	return own, err
}

// dropContainerEntries removes path's own entries naming an AppContainer
// or a capability, keeping the rest and the protection as they are.
func dropContainerEntries(path string, keep map[string]bool) error {
	_, dacl, err := daclOf(path)
	if err != nil || dacl == nil {
		return nil
	}
	sids, err := containerSIDs(dacl, keep, false)
	if err != nil {
		return err
	}
	for _, sid := range sids {
		if err := revoke(path, sid); err != nil {
			return err
		}
	}
	return nil
}

func daclOf(path string) (*windows.SECURITY_DESCRIPTOR, *windows.ACL, error) {
	h, isReparse, err := openSecurityHandle(path, windows.READ_CONTROL)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if isReparse {
		return nil, nil, nil
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, nil, err
	}
	dacl, _, err := sd.DACL()
	return sd, dacl, err
}

func eachACE(acl *windows.ACL, fn func(*windows.ACCESS_ALLOWED_ACE)) error {
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return err
		}
		fn(ace)
	}
	return nil
}

// containerSIDs are the AppContainer and capability SIDs (S-1-15-…) that
// acl's ACCESS_ALLOWED/ACCESS_DENIED entries name, excluding those in keep.
func containerSIDs(acl *windows.ACL, keep map[string]bool, includeInherited bool) ([]*windows.SID, error) {
	var sids []*windows.SID
	err := eachACE(acl, func(ace *windows.ACCESS_ALLOWED_ACE) {
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE && ace.Header.AceType != windows.ACCESS_DENIED_ACE_TYPE {
			return
		}
		if !includeInherited && ace.Header.AceFlags&windows.INHERITED_ACE != 0 {
			return
		}
		// #nosec G103 -- the SID an ACCESS_ALLOWED/DENIED ACE holds, as Windows lays it out
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		s := sid.String()
		if !strings.HasPrefix(s, "S-1-15-") || keep[s] {
			return
		}
		if c, err := sid.Copy(); err == nil {
			sids = append(sids, c)
		}
	})
	return sids, err
}
