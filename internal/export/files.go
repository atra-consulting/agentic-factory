package export

import (
	"archive/tar"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

// MaxFile is the largest file a content rule reads.
const MaxFile = 1_000_000

// File is one regular file of a tarball, top folder dropped.
type File struct {
	Name string
	Data []byte
}

// ReadFiles returns the regular files of a GitHub tarball, each up to MaxFile
// bytes, and the names it leaves out: links, other non-files and larger files.
// A rule that reads file content must fail those, never pass them. Both lists
// are untrusted; nothing is written. A later entry of one name replaces the
// data of the first, in its place.
func ReadFiles(tarPath string) (files []File, skipped, links []string, err error) {
	file, err := os.Open(tarPath)
	if err != nil {
		return nil, nil, nil, err
	}
	defer file.Close()
	source := &counter{r: file}
	reader := tar.NewReader(source)
	at, total := map[string]int{}, int64(0)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			if source.n == 0 {
				return nil, nil, nil, errors.New("empty file")
			}
			slices.SortFunc(skipped, pycompat.ComparePaths) // Python's order
			slices.SortFunc(links, pycompat.ComparePaths)
			return files, skipped, links, nil
		}
		if err != nil {
			return nil, nil, nil, err
		}
		if header.Typeflag == tar.TypeXGlobalHeader {
			// Python applies these records to every entry. GitHub sends the
			// commit as a comment, and nothing else.
			for key := range header.PAXRecords {
				if key != "comment" {
					return nil, nil, nil, errors.New("global header " + key)
				}
			}
			continue
		}
		p := parts(header.Name)
		if strings.HasPrefix(header.Name, "/") { // PurePosixPath counts the root
			p = append([]string{"/"}, p...)
		}
		if header.Typeflag == tar.TypeDir || len(p) < 2 {
			continue
		}
		name := strings.Join(p[1:], "/")
		if header.Typeflag == tar.TypeSymlink || header.Typeflag == tar.TypeLink {
			links = append(links, name)
		}
		regular := header.Typeflag == tar.TypeReg || header.Typeflag == tar.TypeCont ||
			header.Typeflag == tar.TypeGNUSparse
		if !regular || header.Size > MaxFile {
			skipped = append(skipped, name)
			continue
		}
		if total += header.Size; total > maxBytes {
			return nil, nil, nil, errors.New("too large")
		}
		data, err := io.ReadAll(reader)
		if err != nil {
			return nil, nil, nil, err
		}
		if i, ok := at[name]; ok {
			files[i].Data = data
			continue
		}
		at[name] = len(files)
		files = append(files, File{name, data})
	}
}
