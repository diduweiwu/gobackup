package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"ibackup/internal/backup/repo"
	"ibackup/internal/store"
)

// click presses what is named, and draws what follows.
func click(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("click %q: %v", name, err)
	}
	tt.Frame()
}

// below is a point in the sources card, under its title, where files are dropped.
func below(t *testing.T, tt *ui.Tester, title string) (x, y float32) {
	t.Helper()
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("%q is not on the page", title)
	}
	return r.X + 120, r.Y + 55
}

// job is the one job of the app, set up as a user would: a folder of files
// and a disk to keep them on.
func oneJob(t *testing.T) (a *app, f *fake, folder, dest string) {
	t.Helper()
	a, f, root := newTestApp(t)
	folder = filepath.Join(root, "Documents", "项目")
	put(t, filepath.Join(folder, "a.txt"), "alpha\n")
	put(t, filepath.Join(folder, "sub", "b.txt"), "beta\n")
	dest = filepath.Join(root, "Disk")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	a.newJob()
	job := a.store.Jobs()[0]
	a.addSources(job, []string{folder})
	a.setDest(job, dest)
	return a, f, folder, dest
}

func TestNewJobTakesWhatIsDroppedOnIt(t *testing.T) {
	a, f, root := newTestApp(t)
	tt := tester(a)
	click(t, tt, "新建备份任务")
	jobs := a.store.Jobs()
	if len(jobs) != 1 || a.page != jobs[0].ID {
		t.Fatalf("%d jobs, page %q", len(jobs), a.page)
	}
	job := jobs[0]

	folder := filepath.Join(root, "Documents")
	put(t, filepath.Join(folder, "a.txt"), "alpha\n")
	inside := filepath.Join(folder, "a.txt")
	file := filepath.Join(root, "b.txt")
	put(t, file, "beta\n")
	click(t, tt, "内容列表")
	x, y := below(t, tt, "备份内容")
	if !tt.DropFiles(x, y, folder, inside, file) {
		t.Fatal("the card did not take the files")
	}
	tt.Frame()
	// The file in the folder is backed up with it, not once more on its own.
	if len(job.Sources) != 2 {
		t.Fatalf("%d sources after a drop, want 2", len(job.Sources))
	}
	if !tt.HasText(filepath.Base(folder)) || !tt.HasText("b.txt") {
		t.Errorf("the sources are not listed: %q", tt.Texts())
	}
	// What it has is not added again, nor a file below a folder it has.
	a.watch(job)
	tt.Frame()
	tt.DropFiles(x, y, folder, file, filepath.Join(folder, "a.txt"))
	tt.Frame()
	if len(job.Sources) != 2 {
		t.Errorf("%d sources after dropping the same, want 2", len(job.Sources))
	}
	// A folder that holds a source it had takes its place.
	lone := filepath.Join(root, "Notes", "n.txt")
	put(t, lone, "note\n")
	tt.DropFiles(x, y, lone)
	tt.Frame()
	if len(job.Sources) != 3 {
		t.Fatalf("%d sources, want the lone file added", len(job.Sources))
	}
	tt.DropFiles(x, y, filepath.Dir(lone))
	tt.Frame()
	if len(job.Sources) != 3 || !contains(job.Sources, filepath.Dir(lone)) || contains(job.Sources, lone) {
		t.Errorf("sources %v, want the folder that holds the lone file in its place", job.Sources)
	}

	// The dialog of the system adds files too.
	f.files = []string{file, filepath.Join(root, "new.txt")}
	a.pickSources(job, true)
	if len(job.Sources) != 4 {
		t.Errorf("%d sources after the file dialog, want 4", len(job.Sources))
	}

	// Taking one out is kept.
	click(t, tt, "移除 b.txt")
	if len(job.Sources) != 3 {
		t.Errorf("%d sources after removing one, want 3", len(job.Sources))
	}
	again, err := store.Open(filepath.Join(root, "data", "jobs.db"))
	if err != nil || len(again.Jobs()) != 1 || len(again.Jobs()[0].Sources) != 3 {
		t.Errorf("on the disk: %v, %v", again.Jobs(), err)
	}
	_ = f
}

func TestBackupThenRestorePutsTheFilesBack(t *testing.T) {
	a, f, folder, dest := oneJob(t)
	job := a.store.Jobs()[0]
	tt := tester(a)
	click(t, tt, "立即备份")

	if len(a.snaps[job.ID]) != 1 || a.busy(job.ID) {
		t.Fatalf("%d snapshots, busy %v", len(a.snaps[job.ID]), a.busy(job.ID))
	}
	click(t, tt, "备份记录")
	if !tt.HasText("恢复…") {
		t.Errorf("the version is not in the history: %q", tt.Texts())
	}
	if !repo.Exists(job.Repo()) {
		t.Error("nothing was written to the disk")
	}

	// The files change on the computer, and one is lost.
	os.Remove(filepath.Join(folder, "a.txt"))
	put(t, filepath.Join(folder, "sub", "b.txt"), "changed here\n")
	click(t, tt, "恢复…")
	if !tt.HasText("目标位置已经有 1 个同名的文件") {
		t.Fatalf("the conflict is not reported: %q", tt.Texts())
	}
	// Keeping what is there brings back only the lost file.
	click(t, tt, "开始恢复")
	if !tt.HasText("恢复完成") {
		t.Fatalf("no result: %q", tt.Texts())
	}
	click(t, tt, "完成")
	if read(t, filepath.Join(folder, "a.txt")) != "alpha\n" || read(t, filepath.Join(folder, "sub", "b.txt")) != "changed here\n" {
		t.Error("keeping the files there changed one of them")
	}

	// Overwriting puts the backup's file back, and takes the old one to the trash.
	click(t, tt, "恢复…")
	click(t, tt, "用备份覆盖")
	click(t, tt, "开始恢复")
	click(t, tt, "完成")
	if read(t, filepath.Join(folder, "sub", "b.txt")) != "beta\n" {
		t.Error("the file was not overwritten with the backup's")
	}
	if len(f.trashed) != 1 || f.trashed[0] != filepath.Join(folder, "sub", "b.txt") {
		t.Errorf("trashed %v, want b.txt", f.trashed)
	}
	if a.restore != nil {
		t.Error("the dialog is still open")
	}
	_ = dest
}

func TestRestoreAsksWhereAFolderWhoseDiskIsGoneGoes(t *testing.T) {
	a, f, root := newTestApp(t)
	folder := filepath.Join(root, "DiskA", "Projects")
	put(t, filepath.Join(folder, "a.txt"), "alpha\n")
	dest := filepath.Join(root, "Backups")
	os.MkdirAll(dest, 0o755)
	a.newJob()
	job := a.store.Jobs()[0]
	a.addSources(job, []string{folder})
	a.setDest(job, dest)
	a.startBackup(job)
	snap := a.snaps[job.ID][0]

	// The disk is gone, and nothing can be made where it was.
	if err := os.RemoveAll(filepath.Join(root, "DiskA")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(root, 0o755)

	tt := tester(a)
	a.openRestore(job, snap)
	tt.Frame()
	if !tt.HasText("原来的磁盘现在不在") {
		t.Fatalf("not asked for a place: %q", tt.Texts())
	}
	start, _ := tt.Access("开始恢复")
	if !start.Disabled {
		t.Error("the restore can start without a place for the folder")
	}
	// A folder is chosen for it.
	place := filepath.Join(t.TempDir(), "找回来的")
	f.folder = place
	click(t, tt, "选择…")
	if !tt.HasText("找回来的") {
		t.Errorf("the chosen place is not shown: %q", tt.Texts())
	}
	click(t, tt, "开始恢复")
	click(t, tt, "完成")
	if read(t, filepath.Join(place, "Projects", "a.txt")) != "alpha\n" {
		t.Error("the folder was not restored, with its name, into the chosen one")
	}
}

func TestDestPickerOffersTheDisks(t *testing.T) {
	a, _, _ := newTestApp(t)
	a.newJob()
	job := a.store.Jobs()[0]
	a.loadVolumes()
	tt := tester(a)
	click(t, tt, "备份位置")
	click(t, tt, "更改…")
	if a.dest == nil {
		t.Fatal("the picker did not open")
	}
	click(t, tt, "使用")
	if a.dest != nil || job.Dest == "" {
		t.Errorf("picker %v, dest %q", a.dest, job.Dest)
	}
	if _, err := os.Stat(job.Dest); err != nil {
		t.Errorf("the disk chosen is not there: %v", err)
	}
	// A folder of the user's own.
	a.dest = &destPicker{job: job, open: true}
	tt.Frame()
	click(t, tt, "选择其他文件夹…")
	click(t, tt, "取消")
	if a.dest != nil {
		t.Error("the picker is still open after cancel")
	}
}

func TestImportFromADisk(t *testing.T) {
	a, _, folder, dest := oneJob(t)
	a.startBackup(a.store.Jobs()[0])

	// Another computer has the disk.
	other, f, _ := newTestApp(t)
	f.folder = dest
	other.importFromDisk()
	jobs := other.store.Jobs()
	if len(jobs) != 1 {
		t.Fatalf("%d jobs imported, want 1", len(jobs))
	}
	if jobs[0].Dest != dest || len(jobs[0].Sources) != 1 || jobs[0].Sources[0].Path != folder {
		t.Errorf("imported %+v", jobs[0])
	}
	if other.page != jobs[0].ID {
		t.Errorf("page %q, want the imported job shown", other.page)
	}
	// Its versions are there, with the files where they came from.
	other.refresh(jobs[0].ID)
	if len(other.snaps[jobs[0].ID]) != 1 {
		t.Errorf("%d snapshots after the import", len(other.snaps[jobs[0].ID]))
	}
}

func TestAppearanceIsKept(t *testing.T) {
	a, f, root := newTestApp(t)
	a.page = pageSettings
	tt := tester(a)
	click(t, tt, "深色")
	if a.store.Settings().Appearance != store.AppearanceDark || len(f.looks) != 1 || f.looks[0] != "dark" {
		t.Errorf("appearance %q, set %v", a.store.Settings().Appearance, f.looks)
	}
	click(t, tt, "跟随系统")
	if a.store.Settings().Appearance != store.AppearanceSystem || f.looks[len(f.looks)-1] != "system" {
		t.Errorf("appearance %q, set %v", a.store.Settings().Appearance, f.looks)
	}
	again, _ := store.Open(filepath.Join(root, "data", "jobs.db"))
	if again.Settings().Appearance != store.AppearanceSystem {
		t.Errorf("on the disk: %q", again.Settings().Appearance)
	}
}

func TestRemovingAJobAsksFirst(t *testing.T) {
	a, _, _, _ := oneJob(t)
	a.startBackup(a.store.Jobs()[0])
	job := a.store.Jobs()[0]
	repo := job.Repo()
	tt := tester(a)
	click(t, tt, "更多操作")
	t.Logf("menu: %q", tt.Menu())
	if err := tt.ChooseMenuItem("移除任务…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.confirm == nil {
		t.Fatal("nothing was asked")
	}
	click(t, tt, "移除并删除备份文件")
	if len(a.store.Jobs()) != 0 || a.page != "" {
		t.Errorf("%d jobs left, page %q", len(a.store.Jobs()), a.page)
	}
	if _, err := os.Stat(repo); !os.IsNotExist(err) {
		t.Errorf("the backup files are still there (%v)", err)
	}
	if !tt.HasText("把重要的文件,原样备份") {
		t.Errorf("the welcome page is not back: %q", tt.Texts())
	}
}

// The disks a job can be backed up to, and the files in the way of a
// restore, are listed whole in their dialogs: every line of a row ends
// above the dialog's buttons.
func TestDialogRowsAreWhole(t *testing.T) {
	a, _, _, _ := oneJob(t)
	job := a.store.Jobs()[0]
	a.startBackup(job)
	a.loadVolumes()
	if len(a.volumes) == 0 {
		t.Skip("this computer lists no disk")
	}
	tt := tester(a)

	// Both lines of a disk, above the buttons.
	a.dest = &destPicker{job: job, open: true}
	tt.Frame()
	// The line under a disk's name tells its room: "/ 可用 1.7 TB,共 1.8 TB".
	room := textWith(t, tt, a.volumes[0].Path+"可用")
	browse, _ := tt.Find("选择其他文件夹…")
	if r, ok := tt.Find(room); !ok || r.Y+r.H > browse.Y {
		t.Errorf("%q ends at %v, the buttons start at %v", room, r, browse.Y)
	}

	// What is there and what the snapshot holds, above the buttons.
	put(t, filepath.Join(job.Sources[0].Path, "a.txt"), "changed here\n")
	a.dest = nil
	a.openRestore(job, a.snaps[job.ID][0])
	tt.Frame()
	again := textWith(t, tt, "现有 ")
	start, _ := tt.Find("开始恢复")
	if r, ok := tt.Find(again); !ok || r.Y+r.H > start.Y {
		t.Errorf("%q ends at %v, the buttons start at %v", again, r, start.Y)
	}
}

// textWith returns the first text on the page that starts with start.
func textWith(t *testing.T, tt *ui.Tester, start string) string {
	t.Helper()
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, start) {
			return s
		}
	}
	t.Fatalf("no text starts with %q: %q", start, tt.Texts())
	return ""
}

// lastToast is the last message the view has not shown yet.
func lastToast(t *testing.T, a *app) string {
	t.Helper()
	if len(a.toasts) == 0 {
		t.Fatal("nothing was said")
	}
	return a.toasts[len(a.toasts)-1]
}

func TestExportingTheListsAndImportingThemElsewhere(t *testing.T) {
	a, f, folder, dest := oneJob(t)
	job := a.store.Jobs()[0]
	exported := filepath.Join(t.TempDir(), "iBackup 备份列表"+store.ExportExt)

	// A dialog canceled writes nothing.
	a.exportList()
	if _, err := os.Stat(exported); !os.IsNotExist(err) {
		t.Fatalf("a canceled export wrote the file (%v)", err)
	}
	// An app with nothing to export says so.
	empty, _, _ := newTestApp(t)
	empty.exportList()
	if lastToast(t, empty) != "还没有可以导出的任务" {
		t.Errorf("an empty app says %q", lastToast(t, empty))
	}

	// The name the dialog gives is used; without an extension, the export's is added.
	f.save = strings.TrimSuffix(exported, store.ExportExt)
	a.exportList()
	if data, err := os.ReadFile(exported); err != nil || len(data) == 0 {
		t.Fatalf("the export: %v, %d bytes", err, len(data))
	}
	if lastToast(t, a) != "导出了 1 个任务" {
		t.Errorf("after exporting: %q", lastToast(t, a))
	}

	// Another computer imports it from the settings page, and has the job
	// as it was, with what it backs up and where.
	other, f2, _ := newTestApp(t)
	f2.file = exported
	other.page = pageSettings
	tt := tester(other)
	click(t, tt, "导入…")
	jobs := other.store.Jobs()
	if len(jobs) != 1 || jobs[0].ID != job.ID || jobs[0].Dest != dest || len(jobs[0].Sources) != 1 || jobs[0].Sources[0].Path != folder {
		t.Fatalf("what came of the import: %+v", jobs)
	}
	if other.page != job.ID {
		t.Errorf("the page is %q, want the job that came", other.page)
	}
	// It is still there the next day.
	again, err := store.Open(other.store.Path())
	if err != nil || len(again.Jobs()) != 1 || len(again.Jobs()[0].Sources) != 1 {
		t.Errorf("on the disk: %v, %+v", err, again.Jobs())
	}
	// Importing the same again adds nothing, and says why.
	other.importList()
	if len(other.store.Jobs()) != 1 || lastToast(t, other) != "这些任务已经在列表里了" {
		t.Errorf("%d jobs, said %q", len(other.store.Jobs()), lastToast(t, other))
	}
	// A file that is not one an export wrote is refused.
	notes := filepath.Join(t.TempDir(), "notes.txt")
	put(t, notes, "not a list")
	f2.file = notes
	other.importList()
	if lastToast(t, other) != store.ErrNotAList.Error() {
		t.Errorf("a file that is not a list: %q", lastToast(t, other))
	}
}

// The timeline at the top of the page of a job moves between its steps, by
// a click on a node, and with the arrows once one of them has the focus.
func TestTheTimelineMovesBetweenTheSteps(t *testing.T) {
	a, _, _, dest := oneJob(t)
	tt := tester(a)
	if !tt.HasText("名字会跟着备份一起记下来") {
		t.Errorf("the page does not start at the name: %q", tt.Texts())
	}
	click(t, tt, "内容列表")
	if !tt.HasText("1 项") {
		t.Errorf("the sources are not shown: %q", tt.Texts())
	}
	click(t, tt, "备份位置")
	if !tt.HasText(dest) {
		t.Errorf("the location is not shown: %q", tt.Texts())
	}
	click(t, tt, "备份记录")
	if !tt.HasText("还没有备份记录") {
		t.Errorf("the history is not shown: %q", tt.Texts())
	}
	// The arrows move from the step the click left the focus on.
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !tt.HasText("名字会跟着备份一起记下来") {
		t.Errorf("the arrows did not go round to the first step: %q", tt.Texts())
	}
}

// A location inside what a job backs up, or the other way round, is
// refused where the user makes it, and a backup of such lists is refused
// twice over.
func TestABackupLocationInsideTheSourcesIsRefused(t *testing.T) {
	a, _, root := newTestApp(t)
	a.newJob()
	job := a.store.Jobs()[0]
	folder := filepath.Join(root, "项目")
	put(t, filepath.Join(folder, "a.txt"), "alpha\n")
	a.addSources(job, []string{folder})

	// The location inside what is backed up is not taken.
	a.setDest(job, filepath.Join(folder, "备份"))
	if job.Dest != "" {
		t.Errorf("the location inside the sources was kept: %q", job.Dest)
	}
	if !strings.Contains(lastToast(t, a), "冲突") {
		t.Errorf("it was not said why: %q", lastToast(t, a))
	}

	// Somewhere else, and what is inside the location is not added.
	a.setDest(job, filepath.Join(root, "备份盘"))
	own := filepath.Join(root, "备份盘", "iBackup", job.ID, "objects", "ab", "x")
	put(t, own, "an old backup\n")
	a.addSources(job, []string{filepath.Join(root, "其他")})
	if len(job.Sources) != 2 {
		t.Fatalf("%d sources before the conflicting one, want 2", len(job.Sources))
	}
	a.addSources(job, []string{own})
	if len(job.Sources) != 2 {
		t.Errorf("%d sources after adding a file of the backup itself, want 2", len(job.Sources))
	}
	if !strings.Contains(lastToast(t, a), "冲突") {
		t.Errorf("it was not said why: %q", lastToast(t, a))
	}

	// The lists can still disagree, as an imported list can: then the
	// button says why it is off, and a backup is refused once more.
	job.Dest = filepath.Join(folder, "备份")
	a.saved(a.store.Put(job))
	tt := tester(a)
	if run, ok := tt.Access("立即备份"); !ok || !run.Disabled {
		t.Error("the button is on while the location is inside the sources")
	}
	a.startBackup(job)
	if !strings.Contains(lastToast(t, a), "冲突") || a.busy(job.ID) {
		t.Errorf("the backup started: %q", lastToast(t, a))
	}
	if len(a.snaps[job.ID]) != 0 {
		t.Errorf("%d snapshots after a refused backup", len(a.snaps[job.ID]))
	}
}

// The page of a job takes the width of the window, and the button that
// backs it up stays at the bottom while what is above it scrolls.
func TestThePageFitsTheWindowAndTheButtonStaysAtTheBottom(t *testing.T) {
	a, f, root := newTestApp(t)
	a.newJob()
	job := a.store.Jobs()[0]
	a.setDest(job, filepath.Join(root, "备份盘"))
	var folders []string
	for i := range 12 {
		folder := filepath.Join(root, fmt.Sprintf("文件夹%d", i))
		put(t, filepath.Join(folder, "a.txt"), "x\n")
		folders = append(folders, folder)
	}
	f.files = folders
	a.pickSources(job, true)
	if len(job.Sources) != 12 {
		t.Fatalf("%d sources, want 12", len(job.Sources))
	}
	tt := tester(a)
	click(t, tt, "内容列表")

	addWide, ok := tt.Find("添加文件")
	if !ok {
		t.Fatalf("the sources card is not on the page: %q", tt.Texts())
	}
	run, _ := tt.Find("立即备份")
	tt.Move(run.X+10, run.Y+10)
	tt.Frame()
	if got := tt.Cursor(); got != ui.CursorPointer {
		t.Errorf("the cursor over the button is %v, want the pointer", got)
	}
	tt.SetSize(880, 620)
	tt.Frame()
	addNarrow, _ := tt.Find("添加文件")
	narrow, _ := tt.Find("立即备份")
	if addWide.X-addNarrow.X < 200 {
		t.Errorf("the card did not take the window's width: its right edge moved %.0f", addWide.X-addNarrow.X)
	}
	if addNarrow.X+addNarrow.W > 880 {
		t.Errorf("the card is wider than the window: %v", addNarrow)
	}
	if narrow.X+narrow.W > 880 || narrow.Y+narrow.H > 620 {
		t.Errorf("the button is out of the window: %v", narrow)
	}
	// The list of sources scrolls under the footer; the button stays.
	head, _ := tt.Find("备份内容")
	tt.Scroll(head.X+140, head.Y+30, 0, 480)
	tt.Frame()
	scrolled, _ := tt.Find("立即备份")
	if scrolled != narrow {
		t.Errorf("the button moved with the page: %v → %v", narrow, scrolled)
	}
	if _, ok := tt.Find(filepath.Base(folders[11])); !ok {
		t.Errorf("the last source did not scroll into view")
	}
}

// A new job opens with its name ready to type, and the pencil beside the
// name opens the same editing; canceling puts the name back.
func TestANewJobOpensItsNameForEditing(t *testing.T) {
	a, _, _ := newTestApp(t)
	tt := tester(a)
	click(t, tt, "新建备份任务")
	job := a.store.Jobs()[0]
	if a.renaming != job.ID {
		t.Fatalf("the new job did not open for editing: %q", a.renaming)
	}
	// The input has the focus: select what the name was, and type over it.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("工作资料")
	tt.Frame()
	if job.Name != "工作资料" {
		t.Fatalf("the typing did not reach the name: %q", job.Name)
	}
	if _, ok := tt.Access("完成"); !ok {
		t.Fatalf("nothing ends the editing: %q", tt.Texts())
	}
	click(t, tt, "完成")
	if a.renaming != "" || job.Name != "工作资料" {
		t.Fatalf("after finishing: editing %q, name %q", a.renaming, job.Name)
	}
	if again := a.store.Job(job.ID); again.Name != "工作资料" {
		t.Errorf("the name was not kept: %q", again.Name)
	}
	// The pencil beside the name opens the editing again; canceling puts
	// the name it had back.
	click(t, tt, "重命名")
	if a.renaming != job.ID {
		t.Fatalf("the pencil did not open the editing: %q", a.renaming)
	}
	tt.Type("又一个名字")
	tt.Frame()
	click(t, tt, "取消重命名")
	if a.renaming != "" || job.Name != "工作资料" {
		t.Errorf("after canceling: editing %q, name %q", a.renaming, job.Name)
	}
}

// Clearing a job's space deletes the versions unchecked in the dialog, and
// clears all of them at once, asked first.
func TestPruningDeletesChosenAndAllSnapshots(t *testing.T) {
	a, _, _, _ := richApp(t)
	job := a.store.Jobs()[0]
	if len(a.snaps[job.ID]) != 3 {
		t.Fatalf("%d snapshots, want 3", len(a.snaps[job.ID]))
	}
	tt := tester(a)
	click(t, tt, "备份记录")
	click(t, tt, "清理空间")
	if a.prune == nil {
		t.Fatal("the dialog did not open")
	}
	// A canceled dialog deletes nothing.
	click(t, tt, "取消")
	if a.prune != nil || len(a.snaps[job.ID]) != 3 {
		t.Fatalf("after canceling: dialog %v, %d snapshots", a.prune, len(a.snaps[job.ID]))
	}

	// One version unchecked in the list is the one that goes.
	was := newestID(t, a)
	click(t, tt, "清理空间")
	newest := "保留 " + when(a.snaps[job.ID][len(a.snaps[job.ID])-1].Time)
	click(t, tt, newest)
	click(t, tt, "删除所选 1 个版本")
	if a.prune != nil || len(a.snaps[job.ID]) != 2 {
		t.Fatalf("after deleting one: dialog %v, %d snapshots", a.prune, len(a.snaps[job.ID]))
	}
	for _, s := range a.snaps[job.ID] {
		if s.ID == was {
			t.Error("the newest version is still there")
		}
	}

	// Clearing everything asks first, then leaves none.
	click(t, tt, "清理空间")
	click(t, tt, "清空全部记录")
	if a.confirm == nil {
		t.Fatal("clearing everything was not asked")
	}
	click(t, tt, "删除全部")
	if a.confirm != nil || len(a.snaps[job.ID]) != 0 {
		t.Fatalf("after clearing all: asked %v, %d snapshots", a.confirm, len(a.snaps[job.ID]))
	}
}

// newestID is the id of the job's newest version.
func newestID(t *testing.T, a *app) string {
	t.Helper()
	job := a.store.Jobs()[0]
	snaps := a.snaps[job.ID]
	if len(snaps) == 0 {
		t.Fatal("no snapshots are left")
	}
	return snaps[len(snaps)-1].ID
}

// Sources in the user's home are stored below "~", so the list can carry
// them to another computer; a location inside them conflicts all the same,
// and the sizes are counted where "~" says. The compress choice is kept.
func TestSourcesInTheHomeAreStoredBelowTheTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a, f, _ := newTestApp(t)
	a.newJob()
	job := a.store.Jobs()[0]
	folder := filepath.Join(home, "docs", "项目")
	put(t, filepath.Join(folder, "a.txt"), "alpha\n")
	f.files = []string{folder, filepath.Join(folder, "a.txt")}
	a.pickSources(job, true)
	// The file of the folder came with the folder, stored below "~".
	if len(job.Sources) != 1 || job.Sources[0].Path != "~/docs/项目" {
		t.Fatalf("stored %+v", job.Sources)
	}
	// The location inside them is refused, by the stored form.
	a.setDest(job, filepath.Join(folder, "备份"))
	if job.Dest != "" {
		t.Errorf("the location inside the sources was kept: %q", job.Dest)
	}
	a.setDest(job, filepath.Join(home, "盘"))
	// The sizes are counted where "~" says.
	a.watch(job)
	if m := a.measures["~/docs/项目"]; !m.exists || m.files != 1 {
		t.Errorf("measured %+v", m)
	}
	// The compress choice is on the page of the location, and is kept.
	tt := tester(a)
	click(t, tt, "备份位置")
	click(t, tt, "压缩备份")
	if !job.Compress {
		t.Error("the choice did not reach the job")
	}
	again, err := store.Open(a.store.Path())
	if err != nil || len(again.Jobs()) != 1 || !again.Jobs()[0].Compress {
		t.Errorf("on the disk: %v, %+v", err, again.Jobs())
	}
}
