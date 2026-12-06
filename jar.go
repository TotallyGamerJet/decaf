// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"archive/zip"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"strings"
)

// JARLimits bounds the resources a JAR file may take. A zero field takes
// its default.
type JARLimits struct {
	// MaxArchiveSize is the largest archive, in bytes, that OpenJAR
	// accepts and ReadJAR reads. Default 256 MiB.
	MaxArchiveSize int64
	// MaxEntries is the most entries an archive may have. Default 65536.
	MaxEntries int
	// MaxEntrySize is the largest uncompressed size of one entry; opening
	// a larger one fails. Default 16 MiB, Limits.MaxClassFileSize's
	// default.
	MaxEntrySize int64
	// MaxTotalSize is the largest sum of the uncompressed sizes of all
	// entries, which bounds what reading the archive can produce however
	// well it compresses. Default 1 GiB.
	MaxTotalSize int64
	// MaxArchives is the most archives JARClassPath opens following
	// Class-Path attributes. Default 64.
	MaxArchives int
}

func (l JARLimits) withDefaults() JARLimits {
	if l.MaxArchiveSize <= 0 {
		l.MaxArchiveSize = 256 << 20
	}
	if l.MaxEntries <= 0 {
		l.MaxEntries = 65536
	}
	if l.MaxEntrySize <= 0 {
		l.MaxEntrySize = 16 << 20
	}
	if l.MaxTotalSize <= 0 {
		l.MaxTotalSize = 1 << 30
	}
	if l.MaxArchives <= 0 {
		l.MaxArchives = 64
	}
	return l
}

// A JAR is an opened Java archive. It is an fs.FS of the archive's entries,
// to put on a class path, and holds the archive's manifest.
//
// The VM does not check JAR signatures: signature files are entries like
// any other.
type JAR struct {
	zr       *zip.Reader
	limits   JARLimits
	manifest *Manifest
}

// OpenJAR opens the JAR (zip) archive of the given size read from r, which
// must stay readable while the JAR is used. It checks the archive against
// limits and parses its manifest, META-INF/MANIFEST.MF, if it has one.
func OpenJAR(r io.ReaderAt, size int64, limits JARLimits) (*JAR, error) {
	limits = limits.withDefaults()
	if size > limits.MaxArchiveSize {
		return nil, fmt.Errorf("decaf: JAR of %d bytes is larger than %d", size, limits.MaxArchiveSize)
	}
	zr, err := zip.NewReader(r, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		// An insecure name, such as one with "..", cannot be opened
		// through fs.FS, so the rest of the archive is still usable.
		return nil, fmt.Errorf("decaf: JAR: %w", err)
	}
	if len(zr.File) > limits.MaxEntries {
		return nil, fmt.Errorf("decaf: JAR has %d entries, more than %d", len(zr.File), limits.MaxEntries)
	}
	var total uint64
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if total > uint64(limits.MaxTotalSize) {
			return nil, fmt.Errorf("decaf: JAR entries total more than %d bytes", limits.MaxTotalSize)
		}
	}
	j := &JAR{zr: zr, limits: limits, manifest: &Manifest{}}
	data, err := fs.ReadFile(j, "META-INF/MANIFEST.MF")
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("decaf: JAR manifest: %w", err)
	default:
		if j.manifest, err = ParseManifest(data); err != nil {
			return nil, err
		}
	}
	return j, nil
}

// ReadJAR reads the JAR file name from fsys and opens it.
func ReadJAR(fsys fs.FS, name string, limits JARLimits) (*JAR, error) {
	limits = limits.withDefaults()
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read only
	data, err := io.ReadAll(io.LimitReader(f, limits.MaxArchiveSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limits.MaxArchiveSize {
		return nil, fmt.Errorf("decaf: JAR %s is larger than %d bytes", name, limits.MaxArchiveSize)
	}
	j, err := OpenJAR(bytes.NewReader(data), int64(len(data)), limits)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return j, nil
}

// Open opens an entry of the archive, as fs.FS. An entry larger than
// JARLimits.MaxEntrySize cannot be opened.
func (j *JAR) Open(name string) (fs.File, error) {
	f, err := j.zr.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close() //nolint:errcheck // read only
		return nil, err
	}
	if !info.IsDir() && info.Size() > j.limits.MaxEntrySize {
		f.Close() //nolint:errcheck // read only
		return nil, &fs.PathError{Op: "open", Path: name,
			Err: fmt.Errorf("decaf: JAR entry of %d bytes is larger than %d", info.Size(), j.limits.MaxEntrySize)}
	}
	return f, nil
}

// Manifest returns the archive's manifest, empty if it has none.
func (j *JAR) Manifest() *Manifest { return j.manifest }

// MainClass returns the binary name of the class whose main method runs
// the application, from the manifest's Main-Class attribute, or "".
func (j *JAR) MainClass() string { return strings.TrimSpace(j.manifest.Main.Get("Main-Class")) }

// ClassPath returns the manifest's Class-Path attribute: URLs, relative to
// the archive's location, of more JARs and directories (those ending in
// "/") for the class path.
func (j *JAR) ClassPath() []string { return strings.Fields(j.manifest.Main.Get("Class-Path")) }

// JARClassPath opens the JAR file name in fsys and, following the
// Class-Path attributes of its manifest and theirs, the archives and
// directories they name, as java -jar does. It returns the class path,
// the JAR first and then what it names, depth first, each once, and the
// JAR itself for its manifest. Like the JDK, it skips Class-Path entries
// that do not exist or are not relative paths within fsys; an entry that
// exists but is not a valid archive is an error.
func JARClassPath(fsys fs.FS, name string, limits JARLimits) ([]fs.FS, *JAR, error) {
	limits = limits.withDefaults()
	main, err := ReadJAR(fsys, name, limits)
	if err != nil {
		return nil, nil, err
	}
	var path []fs.FS
	seen := map[string]bool{name: true}
	archives := 1
	var follow func(j *JAR, at string) error
	follow = func(j *JAR, at string) error {
		path = append(path, j)
		for _, ref := range j.ClassPath() {
			target, ok := resolveClassPathURL(at, ref)
			if !ok || seen[target] {
				continue
			}
			seen[target] = true
			if strings.HasSuffix(ref, "/") {
				dir, err := fs.Sub(fsys, strings.TrimSuffix(target, "/"))
				if err != nil {
					continue
				}
				if _, err := fs.Stat(fsys, strings.TrimSuffix(target, "/")); err != nil {
					continue
				}
				path = append(path, dir)
				continue
			}
			if _, err := fs.Stat(fsys, target); err != nil {
				continue
			}
			if archives++; archives > limits.MaxArchives {
				return fmt.Errorf("decaf: Class-Path names more than %d archives", limits.MaxArchives)
			}
			next, err := ReadJAR(fsys, target, limits)
			if err != nil {
				return err
			}
			if err := follow(next, target); err != nil {
				return err
			}
		}
		return nil
	}
	if err := follow(main, name); err != nil {
		return nil, nil, err
	}
	return path, main, nil
}

// resolveClassPathURL resolves a Class-Path URL against the file at, both
// within one fs.FS. It reports false for absolute URLs and paths outside
// the file system.
func resolveClassPathURL(at, ref string) (string, bool) {
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || strings.HasPrefix(u.Path, "/") || u.Path == "" {
		return "", false
	}
	p := path.Join(path.Dir(at), u.Path)
	if !fs.ValidPath(p) || p == "." {
		return "", false
	}
	if strings.HasSuffix(u.Path, "/") {
		p += "/"
	}
	return p, true
}

// A Manifest is a JAR manifest: the main attributes, which describe the
// archive, and per-entry sections of attributes, keyed by their Name
// attribute.
type Manifest struct {
	Main     Attributes
	Sections map[string]Attributes
}

// Attributes are the attributes of a manifest section. Names are
// case-insensitive: use Get to look one up.
type Attributes map[string]string

// Get returns the value of the attribute name, or "".
func (a Attributes) Get(name string) string {
	if v, ok := a[name]; ok {
		return v
	}
	for k, v := range a {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// ParseManifest parses a JAR manifest (the JAR File Specification): sections
// of "Name: value" lines separated by blank lines, continuation lines
// starting with a space, and lines ending in CR LF, LF or CR.
func ParseManifest(data []byte) (*Manifest, error) {
	m := &Manifest{Main: Attributes{}}
	section := m.Main // the attributes being read
	main := true
	name := "" // the attribute a continuation line continues
	end := func() error {
		if len(section) == 0 {
			return nil // more blank lines
		}
		if !main {
			entry := section.Get("Name")
			if entry == "" {
				return errors.New("decaf: manifest section without a Name attribute")
			}
			if m.Sections == nil {
				m.Sections = map[string]Attributes{}
			}
			m.Sections[entry] = section
		}
		main = false
		section, name = Attributes{}, ""
		return nil
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, len(data)+1)
	sc.Split(scanManifestLines)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		switch {
		case line == "":
			if err := end(); err != nil {
				return nil, err
			}
		case line[0] == ' ':
			if name == "" {
				return nil, fmt.Errorf("decaf: manifest line %d: continuation without an attribute", n)
			}
			section[name] += line[1:]
		default:
			k, v, ok := strings.Cut(line, ": ")
			if !ok || !validAttributeName(k) {
				return nil, fmt.Errorf("decaf: manifest line %d: invalid header %q", n, line)
			}
			// A repeated attribute, in any case, keeps the last value.
			for old := range section {
				if strings.EqualFold(old, k) {
					delete(section, old)
				}
			}
			section[k], name = v, k
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if err := end(); err != nil {
		return nil, err
	}
	return m, nil
}

// scanManifestLines splits lines ending in CR LF, LF or CR.
func scanManifestLines(data []byte, atEOF bool) (int, []byte, error) {
	for i, c := range data {
		switch c {
		case '\n':
			return i + 1, data[:i], nil
		case '\r':
			if i+1 < len(data) {
				if data[i+1] == '\n' {
					return i + 2, data[:i], nil
				}
				return i + 1, data[:i], nil
			}
			if atEOF {
				return i + 1, data[:i], nil
			}
			return 0, nil, nil // see whether LF follows
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// validAttributeName reports whether s is a manifest attribute name:
// letters, digits, '-' and '_', starting with a letter or digit, at most
// 70 bytes.
func validAttributeName(s string) bool {
	if s == "" || len(s) > 70 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !alnum && (i == 0 || c != '-' && c != '_') {
			return false
		}
	}
	return true
}
