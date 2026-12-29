//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// migrate moves the data of "Mis Ofertas" (the old name) here and removes that installation.
// False means the old app is still open and nothing was touched.
func migrate(local string) bool {
	if !filepath.IsAbs(local) {
		return true
	}
	old, dir := filepath.Join(local, "MisOfertas"), filepath.Join(local, "JobSonar")
	if !exists(old) || exists(filepath.Join(dir, "datos.json")) {
		return true
	}
	cls, _ := windows.UTF16PtrFromString("webview")
	title, _ := windows.UTF16PtrFromString("Mis Ofertas")
	if h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title))); h != 0 {
		msg("Mis Ofertas ahora se llama JobSonar.\n\nCierra Mis Ofertas y vuelve a abrir JobSonar para conservar tus datos.", windows.MB_ICONINFORMATION)
		return false
	}
	os.Remove(dir) // only succeeds if it is empty
	if err := os.Rename(old, dir); err != nil {
		msg("No se han podido traer tus datos de Mis Ofertas. Cierra Mis Ofertas y vuelve a abrir JobSonar.\n\n"+err.Error(), windows.MB_ICONWARNING)
		return false
	}
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`foreach($d in [Environment]::GetFolderPath('Desktop'),[Environment]::GetFolderPath('Programs')){foreach($n in 'Mis Ofertas.lnk','Desinstalar Mis Ofertas.lnk'){$f=Join-Path $d $n;if(Test-Path $f){Remove-Item $f}}}`)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
	c.Run()
	registry.DeleteKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\MisOfertas`)
	os.RemoveAll(filepath.Join(local, "Programs", "MisOfertas"))
	return true
}
