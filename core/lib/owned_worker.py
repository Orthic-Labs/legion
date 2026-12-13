"""Own a process group on POSIX or a kill-on-close Job Object on Windows."""
import ctypes
import os
import signal
import subprocess
import time


def _check(deadline, cancelled):
    if cancelled():
        raise InterruptedError("worker cancelled")
    if time.monotonic() >= deadline:
        raise TimeoutError("worker deadline elapsed")


def _windows(argv, cwd, deadline, cancelled):
    import _winapi as win
    import msvcrt
    from ctypes import wintypes as wt

    class Basic(ctypes.Structure):
        _fields_ = [("times", ctypes.c_longlong * 2), ("flags", wt.DWORD),
                    ("working_set", ctypes.c_size_t * 2), ("active_limit", wt.DWORD),
                    ("affinity", ctypes.c_size_t), ("priority", wt.DWORD), ("scheduling", wt.DWORD)]

    class Extended(ctypes.Structure):
        _fields_ = [("basic", Basic), ("io", ctypes.c_ulonglong * 6), ("memory", ctypes.c_size_t * 4)]

    kernel = ctypes.WinDLL("kernel32", use_last_error=True)
    kernel.CreateJobObjectW.restype = wt.HANDLE
    kernel.SetInformationJobObject.argtypes = [wt.HANDLE, ctypes.c_int, ctypes.c_void_p, wt.DWORD]
    kernel.AssignProcessToJobObject.argtypes = [wt.HANDLE, wt.HANDLE]
    kernel.ResumeThread.argtypes = [wt.HANDLE]
    kernel.ResumeThread.restype = wt.DWORD
    kernel.TerminateJobObject.argtypes = [wt.HANDLE, wt.UINT]
    kernel.QueryInformationJobObject.argtypes = [wt.HANDLE, ctypes.c_int, ctypes.c_void_p,
                                                 wt.DWORD, ctypes.c_void_p]
    job = kernel.CreateJobObjectW(None, None)
    if not job:
        raise ctypes.WinError(ctypes.get_last_error())
    try:
        info = Extended()
        info.basic.flags = 0x2000  # JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
        if not kernel.SetInformationJobObject(job, 9, ctypes.byref(info), ctypes.sizeof(info)):
            raise ctypes.WinError(ctypes.get_last_error())
        # Only inherit NUL. Create suspended so no worker code runs before assignment.
        with open(os.devnull, "r+b") as null:
            handle = msvcrt.get_osfhandle(null.fileno())
            os.set_handle_inheritable(handle, True)
            startup = subprocess.STARTUPINFO(dwFlags=win.STARTF_USESTDHANDLES, hStdInput=handle,
                                             hStdOutput=handle, hStdError=handle,
                                             lpAttributeList={"handle_list": [handle]})
            proc, thread, _, _ = win.CreateProcess(argv[0], subprocess.list2cmdline(argv), None, None,
                                                   True, subprocess.CREATE_NO_WINDOW | 4, None, str(cwd), startup)
        try:
            if not kernel.AssignProcessToJobObject(job, proc):
                error = ctypes.get_last_error()
                win.TerminateProcess(proc, 125)
                raise ctypes.WinError(error)
            _check(deadline, cancelled)
            if kernel.ResumeThread(thread) == 0xffffffff:
                raise ctypes.WinError(ctypes.get_last_error())
            while True:
                _check(deadline, cancelled)
                if win.WaitForSingleObject(proc, 10) == win.WAIT_OBJECT_0:
                    _check(deadline, cancelled)
                    return win.GetExitCodeProcess(proc)
        finally:
            try:
                if not kernel.TerminateJobObject(job, 125):
                    raise ctypes.WinError(ctypes.get_last_error())
                # JobObjectBasicAccountingInformation includes ActiveProcesses.
                stats = (wt.DWORD * 12)()
                until = time.monotonic() + 3
                while True:
                    if not kernel.QueryInformationJobObject(job, 1, stats, ctypes.sizeof(stats), None):
                        raise ctypes.WinError(ctypes.get_last_error())
                    if not stats[10]:
                        break
                    if time.monotonic() >= until:
                        raise RuntimeError("worker tree termination unconfirmed")
                    time.sleep(.01)
            finally:
                win.CloseHandle(thread)
                win.CloseHandle(proc)
    finally:
        win.CloseHandle(job)


def run(argv, cwd, deadline, cancelled):
    _check(deadline, cancelled)
    if os.name == "nt":
        return _windows(argv, cwd, deadline, cancelled)
    process = subprocess.Popen(argv, cwd=cwd, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                               stderr=subprocess.DEVNULL, start_new_session=True)
    try:
        while True:
            _check(deadline, cancelled)
            try:
                code = process.wait(timeout=.02)
            except subprocess.TimeoutExpired:
                continue
            _check(deadline, cancelled)
            return code
    finally:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        finally:
            process.wait()
