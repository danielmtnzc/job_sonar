//go:build linux

// Linux: window, installation and uninstaller.
package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Without a window of its own the program ends when the page stops calling for this long.
const idleLimit = 3 * time.Minute

func home() string { h, _ := os.UserHomeDir(); return h }

// dataHome is ~/.local/share, or what the desktop says.
func dataHome() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(home(), ".local", "share")
}

func dataDir() string     { return filepath.Join(dataHome(), "JobSonar") }
func programPath() string { return filepath.Join(home(), ".local", "bin", "jobsonar") }
func entryPath() string   { return filepath.Join(dataHome(), "applications", "jobsonar.desktop") }
func iconPath() string {
	return filepath.Join(dataHome(), "icons", "hicolor", "256x256", "apps", "jobsonar.png")
}

// Chromium installed as a snap cannot write in hidden folders, only in its own.
func snapProfile() string { return filepath.Join(home(), "snap", "chromium", "common", "JobSonar") }

func downloadsDir() string {
	if out, err := exec.Command("xdg-user-dir", "DOWNLOAD").Output(); err == nil {
		if d := strings.TrimSpace(string(out)); filepath.IsAbs(d) {
			return d
		}
	}
	return home()
}

// fallbackPaths: a program opened from the menu does not get the PATH of the terminal.
func fallbackPaths(name string) []string {
	h := home()
	var p []string
	for _, d := range []string{".local/bin", ".npm-global/bin", ".claude/local", ".bun/bin", ".volta/bin"} {
		p = append(p, filepath.Join(h, d, name))
	}
	nvm, _ := filepath.Glob(filepath.Join(h, ".nvm/versions/node/*/bin", name))
	sort.Slice(nvm, func(i, j int) bool { return modTime(nvm[i]).After(modTime(nvm[j])) })
	p = append(p, nvm...)
	return append(p, "/usr/local/bin/"+name, "/snap/bin/"+name)
}

func modTime(p string) time.Time {
	if i, err := os.Stat(p); err == nil {
		return i.ModTime()
	}
	return time.Time{}
}

func command(ctx context.Context, exe string, args []string) *exec.Cmd {
	c := exec.CommandContext(ctx, exe, args...)
	// Tools installed with npm need the "node" that sits next to them.
	c.Env = append(os.Environ(), "PATH="+filepath.Dir(exe)+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Cancelling also ends whatever the tool started.
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	return c
}

// spawn starts a program that keeps running on its own.
func spawn(dir, exe string, args ...string) error {
	c := exec.Command(exe, args...)
	c.Dir = dir
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

func openConsole(exe string, args []string, dir string) error {
	for _, t := range [][]string{{"x-terminal-emulator", "-e"}, {"gnome-terminal", "--"}, {"ptyxis", "--"}, {"konsole", "-e"}, {"xfce4-terminal", "-x"}, {"xterm", "-e"}} {
		if term, err := exec.LookPath(t[0]); err == nil {
			path := "PATH=" + filepath.Dir(exe) + ":" + os.Getenv("PATH")
			return spawn(dir, term, append([]string{t[1], "env", path, exe}, args...)...)
		}
	}
	return fmt.Errorf("No encuentro un terminal. Abre uno y ejecuta: %s %s", exe, strings.Join(args, " "))
}

func openURL(u string) {
	if err := spawn("", "xdg-open", u); err != nil {
		fmt.Println("Abre esta dirección:", u)
	}
}

// windowCommand opens the app without tabs or address bar, or returns nil if no browser can do it.
func windowCommand(url, dir string) *exec.Cmd {
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
		exe, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		profile := filepath.Join(dir, "ventana")
		if real, _ := filepath.EvalSymlinks(exe); strings.HasPrefix(exe, "/snap/") || real == "/usr/bin/snap" {
			profile = snapProfile()
		}
		return exec.Command(exe, "--app="+url, "--user-data-dir="+profile, "--class=JobSonar",
			"--no-first-run", "--no-default-browser-check", "--disable-background-mode", "--window-size=1280,820")
	}
	return nil
}

// ask shows a yes/no question. ok is false when there is no way to ask.
func ask(text string) (yes, ok bool) {
	if _, err := exec.LookPath("zenity"); err == nil {
		return exec.Command("zenity", "--question", "--no-markup", "--title=JobSonar", "--width=360", "--text="+text).Run() == nil, true
	}
	if _, err := exec.LookPath("kdialog"); err == nil {
		return exec.Command("kdialog", "--title", "JobSonar", "--yesno", text).Run() == nil, true
	}
	if i, err := os.Stdin.Stat(); err == nil && i.Mode()&os.ModeCharDevice != 0 {
		fmt.Printf("%s [s/N] ", text)
		var answer string
		fmt.Scanln(&answer)
		return strings.EqualFold(answer, "s"), true
	}
	return false, false
}

func tell(text string) {
	fmt.Println(text)
	if _, err := exec.LookPath("zenity"); err == nil {
		exec.Command("zenity", "--info", "--no-markup", "--title=JobSonar", "--width=360", "--text="+text).Run()
	} else if _, err := exec.LookPath("kdialog"); err == nil {
		exec.Command("kdialog", "--title", "JobSonar", "--msgbox", text).Run()
	}
}

// installFiles copies the program and adds it to the applications menu (current user only).
func installFiles(self string) error {
	program, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	icon, err := web.ReadFile("web/icono.png")
	if err != nil {
		return err
	}
	// The path is quoted as the menu expects, whatever the user folder is called.
	q := `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(programPath()) + `"`
	entry := "[Desktop Entry]\nType=Application\nName=JobSonar\nComment=Busca ofertas de empleo con tu IA\n" +
		"Exec=" + q + "\nIcon=jobsonar\nTerminal=false\nCategories=Office;\nStartupWMClass=JobSonar\nActions=Desinstalar;\n\n" +
		"[Desktop Action Desinstalar]\nName=Desinstalar JobSonar\nExec=" + q + " --uninstall\n"
	for path, f := range map[string]struct {
		data []byte
		mode os.FileMode
	}{programPath(): {program, 0o755}, iconPath(): {icon, 0o644}, entryPath(): {[]byte(entry), 0o644}} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		// Written aside and renamed: a running program cannot be overwritten.
		if err := os.WriteFile(path+".new", f.data, f.mode); err != nil {
			return err
		}
		if err := os.Rename(path+".new", path); err != nil {
			return err
		}
	}
	return nil
}

// removeFiles deletes the data, the program and the menu entry.
func removeFiles() error {
	if !filepath.IsAbs(dataDir()) || !filepath.IsAbs(programPath()) { // never delete relative to the current folder
		return fmt.Errorf("no se ha podido localizar tu carpeta personal")
	}
	for _, d := range []string{dataDir(), snapProfile()} {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	for _, f := range []string{entryPath(), iconPath(), programPath()} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// install offers to copy the program. True means: exit, the installed copy runs.
func install(self string) bool {
	if self == programPath() {
		return false
	}
	text := "¿Instalar JobSonar en este equipo?\n\nAparecerá en el menú de aplicaciones."
	if installed, err := os.ReadFile(programPath()); err == nil {
		if mine, err := os.ReadFile(self); err == nil && bytes.Equal(mine, installed) {
			return spawn("", programPath()) == nil
		}
		text = "¿Actualizar la versión instalada de JobSonar con esta versión?\n\nTus datos se conservan."
	}
	if yes, _ := ask(text); !yes {
		return false
	}
	if err := installFiles(self); err != nil {
		tell("No se pudo instalar: " + err.Error())
		return false
	}
	return spawn("", programPath()) == nil
}

// lock returns the open lock file if no other JobSonar is running.
func lock(dir string) (*os.File, bool) {
	f, err := os.OpenFile(filepath.Join(dir, "abierta"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, true
	}
	return f, syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}

// running instance: its process number and address, as written in the lock file.
func other(f *os.File) (pid int, url string) {
	b := make([]byte, 200)
	n, _ := f.ReadAt(b, 0)
	fmt.Sscan(string(b[:n]), &pid, &url)
	return pid, url
}

func uninstall() {
	yes, ok := ask("¿Desinstalar JobSonar?\n\nSe borrarán el programa y TODOS tus datos: CV, preferencias y ofertas.\nNo se puede deshacer.")
	if !ok {
		tell("Para desinstalar, ejecuta en un terminal: " + programPath() + " --uninstall")
		return
	}
	if !yes {
		return
	}
	// Close the app first, so it does not write its data again.
	if _, err := os.Stat(dataDir()); err == nil {
		if f, free := lock(dataDir()); !free {
			if pid, _ := other(f); pid > 1 {
				syscall.Kill(pid, syscall.SIGTERM)
			}
			for i := 0; i < 40; i++ {
				if _, free = lock(dataDir()); free {
					break
				}
				time.Sleep(250 * time.Millisecond)
			}
			if !free {
				tell("Cierra JobSonar y vuelve a desinstalar.")
				return
			}
			time.Sleep(time.Second)
		}
	}
	if err := removeFiles(); err != nil {
		tell("No se ha podido borrar todo: " + err.Error())
		return
	}
	tell("JobSonar se ha desinstalado y tus datos se han borrado.")
}

// waitIdle returns when the page has not called for a while.
func waitIdle(a *app, limit time.Duration) {
	a.seen.Store(time.Now().UnixNano())
	for time.Since(time.Unix(0, a.seen.Load())) < limit {
		time.Sleep(min(time.Second, limit/10))
	}
}

func main() {
	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	switch arg {
	case "--uninstall":
		uninstall()
		return
	case "--servir": // development: only the server, no window
		a, err := serve(os.Args[2])
		if err != nil {
			panic(err)
		}
		fmt.Println("http://" + a.host + "/")
		select {}
	}
	self, err := os.Executable()
	if err != nil {
		tell(err.Error())
		return
	}
	if install(self) {
		return
	}
	dir := dataDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		tell(err.Error())
		return
	}
	f, free := lock(dir)
	if !free { // already open: show it again
		if _, url := other(f); url != "" {
			if c := windowCommand(url, dir); c != nil {
				c.Start()
			} else {
				openURL(url)
			}
		}
		return
	}
	a, err := serve(dir)
	if err != nil {
		tell(err.Error())
		return
	}
	url := "http://" + a.host + "/"
	if f != nil {
		f.Truncate(0)
		f.WriteAt([]byte(fmt.Sprintf("%d %s\n", os.Getpid(), url)), 0)
		defer f.Close()
	}

	done := make(chan struct{})
	window := windowCommand(url, dir)
	if window != nil && window.Start() != nil {
		window = nil
	}
	go func() {
		started := time.Now()
		if window != nil {
			window.Wait()
		}
		// No window of its own, or it closed at once: use the normal browser.
		if window == nil || time.Since(started) < 3*time.Second {
			openURL(url)
			waitIdle(a, idleLimit)
		}
		close(done)
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	select {
	case <-done:
	case <-stop:
		if window != nil && window.Process != nil {
			window.Process.Signal(syscall.SIGTERM)
		}
	}
	a.stop()
}
