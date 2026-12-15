package agentinstall

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// maxUnpacked is far over a Node release: an archive past it is not one.
const maxUnpacked = 1 << 30

// unpack writes into dir the contents of archive's one top folder or, when it
// is flat, of archive itself. Everything goes through an os.Root, so no name
// and no link in it reaches outside.
func unpack(archive, dir string, flat bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	u := unpacker{root: root, left: maxUnpacked, flat: flat}
	if strings.HasSuffix(archive, ".zip") {
		return u.zip(archive)
	}
	return u.tarGz(archive)
}

type unpacker struct {
	root *os.Root
	left int64
	flat bool
}

// inner drops the archive's top folder, where it has one. "" is that folder
// itself.
func (u *unpacker) inner(name string) (string, error) {
	rest := strings.TrimSuffix(name, "/")
	if !u.flat {
		_, rest, _ = strings.Cut(rest, "/")
	}
	if rest == "" {
		return "", nil
	}
	if !filepath.IsLocal(filepath.FromSlash(rest)) {
		return "", fmt.Errorf("the archive names %q, outside its own folder", name)
	}
	return filepath.FromSlash(rest), nil
}

func (u *unpacker) file(name string, mode os.FileMode, content io.Reader) error {
	if err := u.root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if mode&0o111 != 0 {
		perm = 0o755
	}
	out, err := u.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(content, u.left+1))
	if closed := out.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	if u.left -= n; u.left < 0 {
		return errors.New("the archive is too large")
	}
	return nil
}

func (u *unpacker) zip(archive string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, entry := range reader.File {
		name, err := u.inner(entry.Name)
		if err != nil {
			return err
		}
		if name == "" || entry.FileInfo().IsDir() {
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("the archive holds %q, which is not a plain file", entry.Name)
		}
		content, err := entry.Open()
		if err != nil {
			return err
		}
		err = u.file(name, entry.Mode(), content)
		content.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (u *unpacker) tarGz(archive string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	plain, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer plain.Close()
	reader := tar.NewReader(plain)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name, err := u.inner(header.Name)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		switch header.Typeflag {
		case tar.TypeDir:
			err = u.root.MkdirAll(name, 0o755)
		case tar.TypeReg:
			err = u.file(name, header.FileInfo().Mode(), reader)
		case tar.TypeSymlink:
			// Node's npm and npx are links beside it.
			target := header.Linkname
			if path.IsAbs(target) || !filepath.IsLocal(filepath.Join(filepath.Dir(name), filepath.FromSlash(target))) {
				return fmt.Errorf("the archive links %q outside its own folder", header.Name)
			}
			if err = u.root.MkdirAll(filepath.Dir(name), 0o755); err == nil {
				err = u.root.Symlink(target, name)
			}
		default:
			err = fmt.Errorf("the archive holds %q, which is not a file, folder or link", header.Name)
		}
		if err != nil {
			return err
		}
	}
}
