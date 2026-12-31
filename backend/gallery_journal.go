package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// A private durable intent plus a marker in the business transaction resolves
// the crash window between a filesystem rename and SQLite commit.
type galleryOperation struct {
	ID        string `json:"id"`
	Root      string `json:"root"`
	Source    string `json:"source"`
	Target    string `json:"target"`
	Kind      string `json:"kind"`
	Size      int64  `json:"size"`
	Modified  int64  `json:"modified"`
	Directory bool   `json:"directory"`
}

func (store *Store) galleryJournal() string {
	return filepath.Join(store.dir, "gallery-operation.json")
}

func (store *Store) prepareGalleryOperation(root, source, target, kind string) galleryOperation {
	if store.fileRevision == 0 {
		fail(500, "文件操作必须通过业务事务提交")
	}
	scope, err := openGalleryRoot(checkedPath(root, root))
	must(err)
	defer scope.Close()
	info, err := scope.Lstat(source)
	must(err)
	if info.Mode()&os.ModeSymlink != 0 {
		fail(403, "不支持链接文件或目录")
	}
	op := galleryOperation{ID: randomID(16), Root: root, Source: source, Target: target, Kind: kind, Size: info.Size(), Modified: info.ModTime().UnixNano(), Directory: info.IsDir()}
	if _, err = os.Stat(store.galleryJournal()); !os.IsNotExist(err) {
		fail(409, "上一次文件操作尚未恢复")
	}
	must(syncDirectory(filepath.Join(root, filepath.Dir(source))))
	must(writeAtomic(store.galleryJournal(), []byte(jsonText(op))))
	return op
}

func (store *Store) recoverGalleryOperation() error {
	raw, err := os.ReadFile(store.galleryJournal())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var op galleryOperation
	if json.Unmarshal(raw, &op) != nil || !match(`^[a-f0-9]{32}$`, op.ID) || !filepath.IsAbs(op.Root) || !filepath.IsLocal(op.Source) || !filepath.IsLocal(op.Target) || op.Source == "." || op.Target == "." || op.Source == op.Target || filepath.Dir(op.Source) != filepath.Dir(op.Target) || (op.Kind != "create" && op.Kind != "rename" && op.Kind != "delete") {
		return errors.New("文件操作恢复记录无效")
	}
	// Recovery is fail-closed when the mount or a path was replaced by a link.
	if e := catch(func() { checkedPath(op.Root, op.Root) }); e != nil {
		return fmt.Errorf("文件根目录无法安全恢复: %v", e)
	}
	scope, err := openGalleryRoot(op.Root)
	if err != nil {
		return err
	}
	defer scope.Close()
	for _, rel := range []string{op.Source, op.Target} {
		parent := filepath.Join(op.Root, filepath.Dir(rel))
		if e := catch(func() { checkedPath(op.Root, parent) }); e != nil {
			return fmt.Errorf("文件父目录无法安全恢复: %v", e)
		}
	}
	var committed int
	if err = store.db.QueryRow("SELECT count(*) FROM app_file_commits WHERE id=?", op.ID).Scan(&committed); err != nil {
		return err
	}
	source, se := scope.Lstat(op.Source)
	target, te := scope.Lstat(op.Target)
	if se != nil && !os.IsNotExist(se) {
		return se
	}
	if te != nil && !os.IsNotExist(te) {
		return te
	}
	if source != nil && source.Mode()&os.ModeSymlink != 0 || target != nil && target.Mode()&os.ModeSymlink != 0 {
		return errors.New("恢复路径被替换为链接")
	}
	matches := func(info os.FileInfo) bool {
		return info != nil && info.IsDir() == op.Directory && info.ModTime().UnixNano() == op.Modified && (op.Directory || info.Size() == op.Size)
	}
	if committed == 0 {
		if source != nil && !matches(source) {
			return errors.New("恢复源文件已被外部替换，保留现场待人工核对")
		}
		if source == nil && target != nil {
			if !matches(target) {
				return errors.New("恢复目标已被外部修改，请人工核对；未覆盖任何文件")
			}
			if err = renameGalleryEntry(scope, op.Target, op.Source); err != nil {
				return err
			}
		} else if source == nil {
			return errors.New("待恢复文件已丢失，请检查挂载和外部修改")
		}
		if op.Kind == "create" {
			info, e := scope.Lstat(op.Source)
			if e != nil {
				return e
			}
			if !matches(info) {
				return errors.New("暂存文件已被外部修改，保留待人工核对")
			}
			if err = scope.Remove(op.Source); err != nil {
				return err
			}
		}
	} else if op.Kind == "delete" && target != nil {
		if !matches(target) {
			return errors.New("待清理文件被外部修改，保留待人工核对")
		}
		if err = scope.Remove(op.Target); err != nil {
			return err
		}
	}
	if err = syncDirectory(filepath.Join(op.Root, filepath.Dir(op.Source))); err != nil {
		return err
	}
	if err = os.Remove(store.galleryJournal()); err != nil {
		return err
	}
	if err = syncDirectory(store.dir); err != nil {
		return err
	}
	_, err = store.db.Exec("DELETE FROM app_file_commits WHERE id=?", op.ID)
	return err
}
