//go:build windows

package lifecycle

import (
	"errors"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// terminateJob kills every process of the job and waits up to three seconds
// for the active process count to reach zero.
func terminateJob(job windows.Handle) error {
	if err := windows.TerminateJobObject(job, 125); err != nil {
		return err
	}
	until := time.Now().Add(3 * time.Second)
	for {
		var stats [12]uint32
		if err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&stats[0])), uint32(unsafe.Sizeof(stats)), nil); err != nil {
			return err
		}
		if stats[10] == 0 {
			return nil
		}
		if !time.Now().Before(until) {
			return errors.New("worker tree termination unconfirmed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func runOwned(argv []string, cwd string, log *os.File, deadline time.Time, cancelled func() bool) (code int, err error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(job)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return 0, err
	}

	nulName, err := windows.UTF16PtrFromString("NUL")
	if err != nil {
		return 0, err
	}
	sa := windows.SecurityAttributes{InheritHandle: 1}
	sa.Length = uint32(unsafe.Sizeof(sa))
	nul, err := windows.CreateFile(nulName, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, &sa, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(nul)

	output := nul
	if log != nil {
		output = windows.Handle(log.Fd())
		if err = windows.SetHandleInformation(output, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return 0, err
		}
	}

	app, err := windows.UTF16PtrFromString(argv[0])
	if err != nil {
		return 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(argv))
	if err != nil {
		return 0, err
	}
	dir, err := windows.UTF16PtrFromString(cwd)
	if err != nil {
		return 0, err
	}
	si := windows.StartupInfo{Flags: windows.STARTF_USESTDHANDLES, StdInput: nul, StdOutput: output, StdErr: output}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	// Created suspended so the process joins the job before it can spawn
	// children that would escape it.
	if err = windows.CreateProcess(app, line, nil, nil, true,
		windows.CREATE_NO_WINDOW|windows.CREATE_SUSPENDED, nil, dir, &si, &pi); err != nil {
		return 0, err
	}
	defer func() {
		termErr := terminateJob(job)
		windows.CloseHandle(pi.Thread)
		windows.CloseHandle(pi.Process)
		if termErr != nil {
			err = termErr
		}
	}()
	if err = windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		_ = windows.TerminateProcess(pi.Process, 125)
		return 0, err
	}
	if err = checkWorker(deadline, cancelled); err != nil {
		return 0, err
	}
	if resumed, rerr := windows.ResumeThread(pi.Thread); resumed == 0xffffffff {
		return 0, rerr
	}
	for {
		if err = checkWorker(deadline, cancelled); err != nil {
			return 0, err
		}
		event, _ := windows.WaitForSingleObject(pi.Process, 10)
		if event == windows.WAIT_OBJECT_0 {
			if err = checkWorker(deadline, cancelled); err != nil {
				return 0, err
			}
			var exit uint32
			if err = windows.GetExitCodeProcess(pi.Process, &exit); err != nil {
				return 0, err
			}
			return int(exit), nil
		}
	}
}
