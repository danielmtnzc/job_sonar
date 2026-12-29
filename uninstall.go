//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\JobSonar`

// register lists the program in Windows "Installed apps" (current user only).
func register(exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, v := range map[string]string{
		"DisplayName":     "JobSonar",
		"DisplayVersion":  version,
		"DisplayIcon":     exe + ",0",
		"InstallLocation": filepath.Dir(exe),
		"UninstallString": `"` + exe + `" --uninstall`,
	} {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	for _, name := range []string{"NoModify", "NoRepair"} {
		if err := k.SetDWordValue(name, 1); err != nil {
			return err
		}
	}
	return nil
}

func appWindow() uintptr {
	cls, _ := windows.UTF16PtrFromString("webview")
	title, _ := windows.UTF16PtrFromString("JobSonar")
	h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)))
	return h
}

// removeAll retries: the window's browser processes hold their files for a moment after closing.
func removeAll(dir string) (err error) {
	for i := 0; i < 20; i++ {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

func uninstall() {
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) { // never delete relative to the current folder
		msg("No se ha podido localizar la carpeta de datos.", windows.MB_ICONERROR)
		return
	}
	if msg("¿Desinstalar JobSonar?\n\nSe borrarán el programa y TODOS tus datos: CV, preferencias y ofertas.\nNo se puede deshacer.",
		windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2) != 6 {
		return
	}
	// Close the app first, so it does not write its data again.
	if h := appWindow(); h != 0 {
		user32.NewProc("PostMessageW").Call(h, 0x0010, 0, 0) // WM_CLOSE
		for i := 0; i < 40 && appWindow() != 0; i++ {
			time.Sleep(250 * time.Millisecond)
		}
		if appWindow() != 0 {
			msg("Cierra la ventana de JobSonar y vuelve a desinstalar.", windows.MB_ICONWARNING)
			return
		}
		time.Sleep(time.Second)
	}
	if err := removeAll(filepath.Join(local, "JobSonar")); err != nil {
		msg("No se han podido borrar todos los datos. Cierra JobSonar y vuelve a desinstalar.\n\n"+err.Error(), windows.MB_ICONERROR)
		return
	}
	links := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`foreach($d in [Environment]::GetFolderPath('Desktop'),[Environment]::GetFolderPath('Programs')){foreach($n in 'JobSonar.lnk','Desinstalar JobSonar.lnk'){$f=Join-Path $d $n;if(Test-Path $f){Remove-Item $f}}}`)
	links.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
	linkErr := links.Run()
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		linkErr = err
	}
	if linkErr != nil {
		msg("Tus datos se han borrado, pero puede quedar algún acceso directo. Puedes borrarlo a mano.", windows.MB_ICONWARNING)
	} else {
		msg("JobSonar se ha desinstalado y tus datos se han borrado.", windows.MB_ICONINFORMATION)
	}
	// A running program cannot delete itself: a hidden command does it just after this one ends.
	c := exec.Command(os.Getenv("ComSpec"))
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow,
		CmdLine: `cmd /d /v:on /c ping -n 4 127.0.0.1 >nul & rmdir /s /q "!MO_DIR!"`}
	c.Env = append(os.Environ(), "MO_DIR="+filepath.Join(local, "Programs", "JobSonar"))
	c.Dir = os.TempDir()
	c.Start()
}
