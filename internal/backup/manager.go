package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gigabytegrove/calden/internal/dbconfig"
)

const (
	Product            = "CalDen"
	FormatVersion      = 1
	PendingRestoreName = ".calden-restore-v2-pending.tar.gz"
	LegacyPendingRestoreName = ".calden-restore-pending.tar.gz"
	RestoreResultName  = ".calden-restore-result.json"
)

type Manager struct {
	DataDir string
	Version string
}

type Manifest struct {
	FormatVersion int       `json:"format_version"`
	Product       string    `json:"product"`
	Version       string    `json:"version"`
	CreatedAt     time.Time `json:"created_at"`
	DatabaseFile  string    `json:"database_file"`
}

type RestoreStatus struct {
	Pending   bool           `json:"pending"`
	Last      map[string]any `json:"last,omitempty"`
	Backups   []SavedBackup  `json:"backups"`
}

type SavedBackup struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

func New(dataDir, version string) *Manager {
	return &Manager{DataDir: dataDir, Version: version}
}

func (m *Manager) CreateBundle(ctx context.Context) (string, string, error) {
	dsn,err:=dbconfig.URL();if err!=nil{return "","",err}
	return m.createBundle(ctx,dsn)
}

func (m *Manager) createBundle(ctx context.Context,dsn string) (string, string, error) {
	if err := os.MkdirAll(filepath.Join(m.DataDir, "backups"), 0700); err != nil {
		return "", "", err
	}
	work, err := os.MkdirTemp(m.DataDir, ".backup-work-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(work)

	dumpPath := filepath.Join(work, "calden.dump")
	if err := dumpDatabaseURL(ctx, dsn, dumpPath); err != nil {
		return "", "", err
	}

	filename := "calden-backup-" + time.Now().UTC().Format("20060102-150405.000000000") + ".tar.gz"
	bundlePath := filepath.Join(m.DataDir, "backups", filename)
	tempPath := bundlePath + ".tmp"
	defer os.Remove(tempPath)

	file, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", "", err
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	closeAll := func(primary error) error {
		tarErr := tw.Close()
		gzipErr := gz.Close()
		fileErr := file.Close()
		if primary != nil {
			return primary
		}
		if tarErr != nil {
			return tarErr
		}
		if gzipErr != nil {
			return gzipErr
		}
		return fileErr
	}

	manifest := Manifest{
		FormatVersion: FormatVersion,
		Product:       Product,
		Version:       m.Version,
		CreatedAt:     time.Now().UTC(),
		DatabaseFile:  "calden.dump",
	}
	body, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		_ = closeAll(err)
		return "", "", err
	}
	if err := addBytes(tw, "manifest.json", body, 0600); err != nil {
		_ = closeAll(err)
		return "", "", err
	}
	if err := addFile(tw, dumpPath, "calden.dump"); err != nil {
		_ = closeAll(err)
		return "", "", err
	}

	for _, name := range []string{".jwt-secret", ".calden-update-preferences.json"} {
		path := filepath.Join(m.DataDir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			if err := addFile(tw, path, filepath.ToSlash(filepath.Join("data", name))); err != nil {
				_ = closeAll(err)
				return "", "", err
			}
		}
	}
	uploads := filepath.Join(m.DataDir, "uploads")
	if info, err := os.Stat(uploads); err == nil && info.IsDir() {
		if err := addTree(tw, uploads, "data/uploads"); err != nil {
			_ = closeAll(err)
			return "", "", err
		}
	}

	if err := closeAll(nil); err != nil {
		_ = os.Remove(tempPath)
		return "", "", err
	}
	if err := os.Rename(tempPath, bundlePath); err != nil {
		_ = os.Remove(tempPath)
		return "", "", err
	}
	return bundlePath, filename, nil
}

func (m *Manager) ValidateAndStage(source io.Reader, maxBytes int64) (Manifest, error) {
	if err := os.MkdirAll(m.DataDir, 0700); err != nil {
		return Manifest{}, err
	}
	temp, err := os.CreateTemp(m.DataDir, ".restore-upload-*.tar.gz")
	if err != nil {
		return Manifest{}, err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)

	written, copyErr := io.Copy(temp, io.LimitReader(source, maxBytes+1))
	closeErr := temp.Close()
	if copyErr != nil {
		return Manifest{}, copyErr
	}
	if closeErr != nil {
		return Manifest{}, closeErr
	}
	if written > maxBytes {
		return Manifest{}, errors.New("backup exceeds restore upload limit")
	}

	manifest, dumpPath, err := validateBundle(tempPath, m.DataDir)
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(filepath.Dir(dumpPath))
	if err := validateDump(dumpPath); err != nil {
		return Manifest{}, fmt.Errorf("database backup is invalid: %w", err)
	}

	pending := filepath.Join(m.DataDir, PendingRestoreName)
	if _, err := os.Lstat(filepath.Join(m.DataDir, LegacyPendingRestoreName)); !errors.Is(err, os.ErrNotExist) {
		return Manifest{}, errors.New("cancel the previously staged legacy restore first")
	}
	if err := os.Rename(tempPath, pending); err != nil {
		return Manifest{}, err
	}
	_ = os.Remove(filepath.Join(m.DataDir, RestoreResultName))
	return manifest, nil
}

func (m *Manager) CancelPending() error {
 if _,err:=os.Lstat(filepath.Join(m.DataDir,restoreJournalName));!errors.Is(err,os.ErrNotExist){return errors.New("restore recovery is in progress")}
 for _,name:=range []string{PendingRestoreName,LegacyPendingRestoreName}{
  if err:=os.Remove(filepath.Join(m.DataDir,name));err!=nil&&!errors.Is(err,os.ErrNotExist){return err}
 }
 return nil
}

func (m *Manager) Status() RestoreStatus {
	status := RestoreStatus{Backups: []SavedBackup{}}
	for _,name:=range []string{PendingRestoreName,LegacyPendingRestoreName,restoreJournalName}{
		if _,err:=os.Lstat(filepath.Join(m.DataDir,name));!errors.Is(err,os.ErrNotExist){status.Pending=true}
	}
	if body, err := os.ReadFile(filepath.Join(m.DataDir, RestoreResultName)); err == nil {
		_ = json.Unmarshal(body, &status.Last)
	}
	entries, _ := os.ReadDir(filepath.Join(m.DataDir, "backups"))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".tar.gz") && !strings.HasSuffix(entry.Name(), ".dump") {
			continue
		}
		if info, err := entry.Info(); err == nil {
			status.Backups = append(status.Backups, SavedBackup{Name: entry.Name(), Size: info.Size(), CreatedAt: info.ModTime().UTC()})
		}
	}
	sort.Slice(status.Backups, func(i, j int) bool { return status.Backups[i].CreatedAt.After(status.Backups[j].CreatedAt) })
	return status
}


func (m *Manager) SavedPath(name string) (string, error) {
	name = strings.TrimSpace(name)
	if filepath.Base(name) != name { return "", errors.New("invalid backup name") }
	if name == "" || name == "." || name == ".." {
		return "", errors.New("invalid backup name")
	}
	if !strings.HasSuffix(name, ".tar.gz") && !strings.HasSuffix(name, ".dump") {
		return "", errors.New("invalid backup name")
	}
	path := filepath.Join(m.DataDir, "backups", name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("backup is not a file")
	}
	return path, nil
}

func (m *Manager) DeleteSaved(name string) error {
	path, err := m.SavedPath(name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// ExtractRestore is also invoked by the immutable base image at startup.
// Revalidate the pending archive rather than trusting a previous upload check.
func ExtractRestore(path, work string) (Manifest, error) {
	info, err := os.Lstat(work)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return Manifest{}, errors.New("restore extraction directory must be private")
	}
	entries, err := os.ReadDir(work)
	if err != nil || len(entries) != 0 {
		return Manifest{}, errors.New("restore extraction directory must be empty")
	}
	file, err := os.Open(path)
	if err != nil { return Manifest{}, err }
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil { return Manifest{}, errors.New("file is not a gzip-compressed CalDen backup") }
	defer gz.Close()
	tr := tar.NewReader(gz)
	var manifest Manifest
	foundManifest, foundDump := false, false
	seen := make(map[string]bool)
	var total int64
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) { break }
		if err != nil { return Manifest{}, err }
		name := filepath.ToSlash(filepath.Clean(header.Name))
		if filepath.IsAbs(header.Name) || name == ".." || strings.HasPrefix(name, "../") ||
			strings.ContainsAny(header.Name, "\r\n") ||
			header.Size < 0 || total > (8<<30)-header.Size || len(seen) >= 100000 || seen[name] {
			return Manifest{}, fmt.Errorf("backup contains an unsafe, duplicate or oversized entry %q", header.Name)
		}
		total += header.Size
		seen[name] = true
		// Restore only the files CreateBundle actually exports. In particular
		// an uploaded archive may not write .calden-runtime, updater status,
		// backup queues, credentials from unrelated files, or executable paths.
		switch {
		case name == "manifest.json", name == "calden.dump",
			name == "data/.jwt-secret", name == "data/.calden-update-preferences.json":
			if header.Typeflag != tar.TypeReg { return Manifest{}, errors.New("backup metadata must be a regular file") }
		case name == "data", name == "data/uploads":
			if header.Typeflag != tar.TypeDir { return Manifest{}, errors.New("backup directory entry is not a directory") }
		case strings.HasPrefix(name, "data/uploads/"):
			if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir { return Manifest{}, errors.New("unsupported upload archive entry") }
		default:
			return Manifest{}, fmt.Errorf("backup contains unsupported entry %q", name)
		}
		if (name == "manifest.json" || name == "data/.jwt-secret" || name == "data/.calden-update-preferences.json") && header.Size > 1<<20 {
			return Manifest{}, errors.New("backup metadata is too large")
		}
		target := filepath.Join(work, name)
		if header.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(target, 0700); err != nil { return Manifest{}, err }
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil { return Manifest{}, err }
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil { return Manifest{}, err }
		n, copyErr := io.Copy(out, tr)
		closeErr := out.Close()
		if copyErr != nil { return Manifest{}, copyErr }
		if closeErr != nil { return Manifest{}, closeErr }
		if n != header.Size { return Manifest{}, errors.New("incomplete backup archive entry") }
		switch name {
		case "manifest.json":
			raw, err := os.ReadFile(target)
			if err != nil || json.Unmarshal(raw, &manifest) != nil { return Manifest{}, errors.New("backup manifest is invalid") }
			foundManifest = true
		case "calden.dump":
			foundDump = header.Size > 0
		}
	}
	// Consume the remainder to validate gzip checksum/trailer. Reject appended
	// non-padding archive data instead of silently accepting a second archive.
	tail, err := io.ReadAll(io.LimitReader(gz, (1<<20)+1))
	if err != nil || len(tail) > 1<<20 { return Manifest{}, errors.New("invalid backup gzip trailer") }
	for _, value := range tail {
		if value != 0 { return Manifest{}, errors.New("unexpected appended backup content") }
	}
	if !foundManifest || manifest.Product != Product || manifest.FormatVersion != FormatVersion {
		return Manifest{}, errors.New("file is not a supported CalDen backup")
	}
	if manifest.DatabaseFile != "calden.dump" || !foundDump { return Manifest{}, errors.New("CalDen database backup is missing") }
	return manifest, nil
}

func validateBundle(path, dataDir string) (Manifest, string, error) {
	work, err := os.MkdirTemp(dataDir, ".restore-validate-*")
	if err != nil { return Manifest{}, "", err }
	manifest, err := ExtractRestore(path, work)
	if err != nil {
		_ = os.RemoveAll(work)
		return Manifest{}, "", err
	}
	return manifest, filepath.Join(work, "calden.dump"), nil
}

func validateDump(path string) error {
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx,"pg_restore", "--list", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func dumpDatabase(ctx context.Context, destination string) error {
 dsn,err:=dbconfig.URL();if err!=nil{return err}
 return dumpDatabaseURL(ctx,dsn,destination)
}
func dumpDatabaseURL(ctx context.Context,dsn,destination string) error {
 cmd,cleanup,err:=dbconfig.Command(ctx,dsn,"pg_dump","--format=custom","--exclude-schema=calden_restore_control","--file="+destination)
 if err!=nil{return err};defer cleanup()
 // Do not return PostgreSQL connection strings or database content to logs.
 if err=cmd.Run();err!=nil{return fmt.Errorf("pg_dump failed: %w",err)}
 return os.Chmod(destination,0600)
}

func addFile(tw *tar.Writer, source, name string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = filepath.ToSlash(name)
	header.Mode = int64(info.Mode().Perm())
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(tw, file)
	return err
}

func addBytes(tw *tar.Writer, name string, body []byte, mode int64) error {
	header := &tar.Header{Name: filepath.ToSlash(name), Mode: mode, Size: int64(len(body)), ModTime: time.Now().UTC(), Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	_, err := tw.Write(body)
	return err
}

func addTree(tw *tar.Writer, sourceRoot, archiveRoot string) error {
	return filepath.Walk(sourceRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == sourceRoot {
			return nil
		}
		rel, err := filepath.Rel(sourceRoot, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(filepath.Join(archiveRoot, rel))
		if info.IsDir() {
			header, err := tar.FileInfoHeader(info, "")
			if err != nil {
				return err
			}
			header.Name = name + "/"
			header.Typeflag = tar.TypeDir
			return tw.WriteHeader(header)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return addFile(tw, path, name)
	})
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
