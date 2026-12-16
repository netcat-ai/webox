// Command webox-whatsnew records the bundled WeChat release as already seen.
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: webox-whatsnew VERSION_FILE HOME")
		os.Exit(2)
	}
	if err := update(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "webox-whatsnew:", err)
		os.Exit(1)
	}
}

func parseVersion(s string) ([]uint32, error) {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return nil, errors.New("expected a four-part WeChat version")
	}
	v := make([]uint32, 4)
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 32)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return nil, errors.New("invalid WeChat version component")
		}
		v[i] = uint32(n)
	}
	return v, nil
}

// Recognize only last_version (field 1) and optional last_commit_count
// (field 2). Leave other formats to the client, even on upgrades.
func receiptVersion(data []byte) ([]uint32, error) {
	unknown := errors.New("unrecognized whatsnew.dat")
	if len(data) < 2 || data[0] != 0x0a || int(data[1]) > len(data)-2 {
		return nil, unknown
	}
	end := 2 + int(data[1])
	if tail := data[end:]; len(tail) > 0 {
		count, n := binary.Uvarint(tail[1:])
		if tail[0] != 0x10 || n <= 0 || n != len(tail)-1 || count > math.MaxUint32 {
			return nil, unknown
		}
	}
	return parseVersion(string(data[2:end]))
}

func update(versionFile, home string) error {
	raw, err := os.ReadFile(versionFile)
	if err != nil {
		return err
	}
	version := strings.TrimSuffix(string(raw), "\n")
	current, err := parseVersion(version)
	if err != nil {
		return err
	}

	dir := home
	for _, name := range []string{"xwechat_files", "all_users"} {
		dir = filepath.Join(dir, name)
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", dir)
		}
	}

	path := filepath.Join(dir, "whatsnew.dat")
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Size() > 64 {
			return errors.New("unexpected whatsnew.dat type or size")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		prev, err := receiptVersion(data)
		if err != nil || slices.Compare(prev, current) >= 0 {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	// Four decimal uint32s fit in a one-byte protobuf length. The client
	// compares only last_version. Commit counts are specific to each build.
	data := append([]byte{0x0a, byte(len(version))}, version...)
	tmp, err := os.CreateTemp(dir, ".whatsnew-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
