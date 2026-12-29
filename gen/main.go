package main

import (
	"os"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	rs := winres.ResourceSet{}
	f, err := os.Open("web/icono.ico")
	check(err)
	icon, err := winres.LoadICO(f)
	check(err)
	check(rs.SetIcon(winres.ID(1), icon))
	rs.SetManifest(winres.AppManifest{DPIAwareness: winres.DPIPerMonitorV2, UseCommonControlsV6: true})
	v := version.Info{FileVersion: [4]uint16{1, 3, 0, 0}, ProductVersion: [4]uint16{1, 3, 0, 0}}
	check(v.Set(0x0c0a, version.FileDescription, "JobSonar"))
	check(v.Set(0x0c0a, version.ProductName, "JobSonar"))
	rs.SetVersionInfo(v)
	o, err := os.Create("rsrc_windows_amd64.syso")
	check(err)
	check(rs.WriteObject(o, winres.ArchAMD64))
	check(o.Close())
}
func check(err error) {
	if err != nil {
		panic(err)
	}
}
