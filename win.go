//go:build windows

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

const noWindow = 0x08000000

func modTime(p string) time.Time {
	if i, err := os.Stat(p); err == nil {
		return i.ModTime()
	}
	return time.Time{}
}

func downloadsDir() string {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
		return p
	}
	return os.Getenv("USERPROFILE")
}

func fallbackPaths(name string) []string {
	switch name {
	case "agy":
		return []string{filepath.Join(os.Getenv("LOCALAPPDATA"), `agy\bin\agy.exe`)}
	case "codex":
		// npm install first; otherwise the copy that comes with the desktop app, newest version first.
		found, _ := filepath.Glob(filepath.Join(os.Getenv("LOCALAPPDATA"), `OpenAI\Codex\bin\*\codex.exe`))
		sort.Slice(found, func(i, j int) bool { return modTime(found[i]).After(modTime(found[j])) })
		return append([]string{filepath.Join(os.Getenv("APPDATA"), `npm\codex.cmd`)}, found...)
	}
	return []string{filepath.Join(os.Getenv("USERPROFILE"), `.local\bin\claude.exe`), filepath.Join(os.Getenv("APPDATA"), `npm\claude.cmd`)}
}

func isScript(p string) bool {
	e := strings.ToLower(filepath.Ext(p))
	return e == ".cmd" || e == ".bat"
}

// quoted builds "exe" arg "arg with spaces". Every argument is a constant of this program.
func quoted(exe string, args []string) string {
	s := `"` + exe + `"`
	for _, a := range args {
		if strings.ContainsAny(a, " ,") {
			a = `"` + a + `"`
		}
		s += " " + a
	}
	return s
}

func command(ctx context.Context, exe string, args []string) *exec.Cmd {
	var c *exec.Cmd
	attr := &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
	if isScript(exe) {
		c = exec.CommandContext(ctx, os.Getenv("ComSpec"))
		attr.CmdLine = `cmd /d /s /c "` + quoted(exe, args) + `"`
	} else {
		c = exec.CommandContext(ctx, exe, args...)
	}
	c.SysProcAttr = attr
	// /T also ends the children of a .cmd launcher.
	c.Cancel = func() error {
		k := exec.Command("taskkill", "/T", "/F", "/PID", itoa(c.Process.Pid))
		k.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
		return k.Run()
	}
	return c
}

// openConsole starts the tool in its own visible window so the person can sign in.
func openConsole(exe string, args []string, dir string) error {
	return shellOpen(exe, strings.Join(args, " "), dir)
}

func shellOpen(file, args, dir string) error {
	f, _ := windows.UTF16PtrFromString(file)
	var a, d *uint16
	if args != "" {
		a, _ = windows.UTF16PtrFromString(args)
	}
	if dir != "" {
		d, _ = windows.UTF16PtrFromString(dir)
	}
	return windows.ShellExecute(0, nil, f, a, d, windows.SW_SHOWNORMAL)
}

func openURL(u string) { shellOpen(u, "", "") }

var user32 = windows.NewLazySystemDLL("user32.dll")

func msg(text string, flags uint32) int32 {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("JobSonar")
	r, _ := windows.MessageBox(0, t, c, flags)
	return r
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o755)
}

func shortcuts(target string) error {
	// Paths travel in environment variables, so no character in them is read as code.
	ps := `$s=New-Object -ComObject WScript.Shell; foreach($d in [Environment]::GetFolderPath('Desktop'),[Environment]::GetFolderPath('Programs')){$l=$s.CreateShortcut((Join-Path $d 'JobSonar.lnk'));$l.TargetPath=$env:MO_EXE;$l.IconLocation="$env:MO_EXE,0";$l.Save()}; $u=$s.CreateShortcut((Join-Path ([Environment]::GetFolderPath('Programs')) 'Desinstalar JobSonar.lnk'));$u.TargetPath=$env:MO_EXE;$u.Arguments='--uninstall';$u.Save()`
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	c.Env = append(os.Environ(), "MO_EXE="+target)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
	return c.Run()
}

// install offers to copy the program to the user's programs folder. True means: exit, the copy runs.
func install(self string, release func()) bool {
	dest := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "JobSonar", "JobSonar.exe")
	if strings.EqualFold(self, dest) {
		return false
	}
	// Same version already installed: just open that one.
	if a, err := os.ReadFile(self); err == nil {
		if b, err := os.ReadFile(dest); err == nil && bytes.Equal(a, b) {
			release()
			return exec.Command(dest).Start() == nil
		}
	}
	text := "¿Instalar JobSonar en este equipo?\n\nSe creará un icono en el escritorio y en el menú Inicio."
	if exists(dest) {
		text = "¿Actualizar la versión instalada de JobSonar con esta versión?\n\nTus datos se conservan."
	}
	if msg(text, windows.MB_YESNO|windows.MB_ICONQUESTION) != 6 {
		return false
	}
	err := os.MkdirAll(filepath.Dir(dest), 0o700)
	if err == nil {
		err = copyFile(self, dest)
	}
	if err == nil {
		err = shortcuts(dest)
	}
	if err == nil {
		err = register(dest)
	}
	if err == nil {
		release()
		err = exec.Command(dest).Start()
	}
	if err != nil {
		msg("No se pudo instalar: "+err.Error(), windows.MB_ICONERROR)
		return false
	}
	return true
}

func focusOther() {
	cls, _ := windows.UTF16PtrFromString("webview")
	title, _ := windows.UTF16PtrFromString("JobSonar")
	h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)))
	if h != 0 {
		user32.NewProc("ShowWindow").Call(h, 9)
		user32.NewProc("SetForegroundWindow").Call(h)
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--uninstall" {
		uninstall()
		return
	}
	self, err := os.Executable()
	if err != nil {
		msg(err.Error(), windows.MB_ICONERROR)
		return
	}
	if !migrate(os.Getenv("LOCALAPPDATA")) {
		return
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "JobSonar")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		msg(err.Error(), windows.MB_ICONERROR)
		return
	}
	// First run next to the old script version: keep its data.
	data := filepath.Join(dir, "datos.json")
	if old := filepath.Join(filepath.Dir(self), "datos.json"); !exists(data) && exists(old) {
		copyFile(old, data)
	}
	name, _ := windows.UTF16PtrFromString("Local\\JobSonarApp")
	mutex, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		focusOther()
		return
	}
	if install(self, func() { windows.CloseHandle(mutex) }) {
		return
	}
	a, err := serve(dir)
	if err != nil {
		msg(err.Error(), windows.MB_ICONERROR)
		return
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:      filepath.Join(dir, "ventana"),
		AutoFocus:     true,
		WindowOptions: webview2.WindowOptions{Title: "JobSonar", Width: 1280, Height: 820, IconId: 1, Center: true},
	})
	if w == nil {
		if msg("Falta un componente de Windows (Microsoft Edge WebView2).\n\n¿Abrir la página de descarga?", windows.MB_YESNO|windows.MB_ICONWARNING) == 6 {
			openURL("https://developer.microsoft.com/microsoft-edge/webview2/")
		}
		return
	}
	defer w.Destroy()
	w.Navigate("http://" + a.host + "/")
	w.Run()
	a.stop()
}
