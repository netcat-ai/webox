package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdate(t *testing.T) {
	const (
		native  = "\x0a\x094.1.13.29\x10\x9d\xba\x10"
		current = "\x0a\x094.1.13.29"
		future  = "\x0a\x084.1.14.1"
	)
	for _, tc := range []struct {
		name, version, before, want string
		wantErr                     bool
	}{
		{"fresh", "4.1.13.29", "", current, false},
		{"same native", "4.1.13.29", native, native, false},
		{"same minimal", "4.1.13.29", current, current, false},
		{"native upgrade", "4.1.14.1", native, future, false},
		{"minimal upgrade", "4.1.14.1", current, future, false},
		{"numeric upgrade", "4.1.13.29", "\x0a\x084.1.13.9", current, false},
		{"rollback", "4.1.9.1", native, native, false},
		{"invalid package", "4.2.1.0-1", native, native, true},
		{"overflow", "4.2.1.4294967296", current, current, true},
		{"unknown field", "4.1.14.1", native + "\x18\x01", native + "\x18\x01", true},
		{"truncated", "4.1.14.1", current + "\x10\x80", current + "\x10\x80", true},
		{"invalid length", "4.1.14.1", "\x0a\xff", "\x0a\xff", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			versionFile := filepath.Join(home, ".webox-version")
			path := filepath.Join(home, "xwechat_files", "all_users", "whatsnew.dat")
			if err := os.WriteFile(versionFile, []byte(tc.version+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if tc.before != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.before), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before, _ := os.Stat(path)
			if err := update(versionFile, home); (err != nil) != tc.wantErr {
				t.Fatalf("update error = %v, wantErr = %v", err, tc.wantErr)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != tc.want {
				t.Fatalf("receipt = %q, %v, want %q", got, err, tc.want)
			}
			after, err := os.Stat(path)
			if err != nil || after.Mode().Perm() != 0600 {
				t.Fatalf("unexpected receipt metadata: %v, %v", after, err)
			}
			if tc.before == tc.want && !os.SameFile(before, after) {
				t.Fatal("replaced an existing receipt unnecessarily")
			}
		})
	}
}

func TestSkipSymlinks(t *testing.T) {
	for _, name := range []string{"xwechat_files", "xwechat_files/all_users", "xwechat_files/all_users/whatsnew.dat"} {
		t.Run(name, func(t *testing.T) {
			home, target := t.TempDir(), t.TempDir()
			version := filepath.Join(home, ".webox-version")
			if err := os.WriteFile(version, []byte("4.1.14.1"), 0600); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(home, name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			if err := update(version, home); err == nil {
				t.Error("accepted symlink")
			}
			if dest, err := os.Readlink(path); err != nil || dest != target {
				t.Error("replaced symlink")
			}
			if files, err := os.ReadDir(target); err != nil || len(files) != 0 {
				t.Error("wrote through symlink")
			}
		})
	}
}
