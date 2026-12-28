package pick

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	ole32   = syscall.NewLazyDLL("ole32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")
	user32  = syscall.NewLazyDLL("user32.dll")

	coInitialize     = ole32.NewProc("CoInitializeEx")
	coUninitialize   = ole32.NewProc("CoUninitialize")
	coCreateInstance = ole32.NewProc("CoCreateInstance")
	coTaskMemFree    = ole32.NewProc("CoTaskMemFree")
	itemFromPath     = shell32.NewProc("SHCreateItemFromParsingName")
	createWindow     = user32.NewProc("CreateWindowExW")
	destroyWindow    = user32.NewProc("DestroyWindow")
	toForeground     = user32.NewProc("SetForegroundWindow")

	openDialogClass = syscall.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	openDialog      = syscall.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	shellItem       = syscall.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

const (
	apartmentThreaded = 2
	inProcess         = 1
	topmostTool       = 0x8 | 0x80
	popup             = 0x80000000
	onlyFolders       = 0x20 | 0x40
	asPath            = 0x80058000

	release        = 2
	show           = 3
	getDisplayName = 5
	setOptions     = 9
	setFolder      = 12
	setTitle       = 17
	getResult      = 20
)

type object struct{ methods *[32]uintptr }

func (o *object) call(method int, args ...uintptr) bool {
	r, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return int32(r) >= 0
}

func choose(start string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	coInitialize.Call(0, apartmentThreaded)
	defer coUninitialize.Call()

	var dialog *object
	coCreateInstance.Call(uintptr(unsafe.Pointer(&openDialogClass)), 0, inProcess, uintptr(unsafe.Pointer(&openDialog)), uintptr(unsafe.Pointer(&dialog)))
	if dialog == nil {
		return "", ErrMissing
	}
	defer dialog.call(release)
	title, _ := syscall.UTF16PtrFromString("Project folder")
	dialog.call(setOptions, onlyFolders)
	dialog.call(setTitle, uintptr(unsafe.Pointer(title)))
	if path, err := syscall.UTF16PtrFromString(start); err == nil && start != "" {
		var from *object
		itemFromPath.Call(uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&shellItem)), uintptr(unsafe.Pointer(&from)))
		if from != nil {
			dialog.call(setFolder, uintptr(unsafe.Pointer(from)))
			from.call(release)
		}
	}
	owner := aboveTheBrowser()
	defer destroyWindow.Call(owner)
	if !dialog.call(show, owner) {
		return "", nil
	}
	return chosen(dialog), nil
}

func aboveTheBrowser() uintptr {
	class, _ := syscall.UTF16PtrFromString("Static")
	owner, _, _ := createWindow.Call(topmostTool, uintptr(unsafe.Pointer(class)), 0, popup, 0, 0, 0, 0, 0, 0, 0, 0)
	toForeground.Call(owner)
	return owner
}

func chosen(dialog *object) string {
	var item *object
	if !dialog.call(getResult, uintptr(unsafe.Pointer(&item))) || item == nil {
		return ""
	}
	defer item.call(release)
	var path *uint16
	if !item.call(getDisplayName, asPath, uintptr(unsafe.Pointer(&path))) || path == nil {
		return ""
	}
	defer coTaskMemFree.Call(uintptr(unsafe.Pointer(path)))
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(path), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(path, n))
}
