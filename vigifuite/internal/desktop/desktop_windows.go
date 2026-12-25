package desktop

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi32          = syscall.NewLazyDLL("advapi32.dll")
	procCreateKey     = advapi32.NewProc("RegCreateKeyExW")
	procSetValue      = advapi32.NewProc("RegSetValueExW")
	procDeleteValue   = advapi32.NewProc("RegDeleteValueW")
	procMessageBox    = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	procAttachConsole = syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole")
)

// Console rattache l'application au terminal qui l'a lancée. Compilée sans fenêtre
// de console, elle n'afficherait rien sinon.
func Console() {
	if os.Stdout != nil {
		if _, err := os.Stdout.Stat(); err == nil {
			return // sortie déjà utilisable, par exemple redirigée vers un fichier
		}
	}
	const parent = ^uintptr(0)
	if ok, _, _ := procAttachConsole.Call(parent); ok == 0 {
		return
	}
	if out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = out, out
	}
}

// Detach n'est utile que sous macOS.
func Detach() bool { return false }

// Open ouvre une adresse dans le navigateur.
func Open(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// Alert affiche une erreur qui empêche le lancement.
func Alert(message string) {
	text, _ := syscall.UTF16PtrFromString(message)
	title, _ := syscall.UTF16PtrFromString("VigiFuite")
	const iconError = 0x10
	_, _, _ = procMessageBox.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), iconError)
}

func lock(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// Sans mode de partage, aucun autre programme ne peut ouvrir le fichier.
	h, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		const sharingViolation = syscall.Errno(32)
		if errors.Is(err, sharingViolation) {
			return nil, ErrRunning
		}
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

const (
	runKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	runName = "VigiFuite"
)

// openRun ouvre la clé du registre qui liste les programmes lancés à l'ouverture
// de session. Elle peut manquer sur un compte Windows neuf : voir createRun.
func openRun(access uint32) (key syscall.Handle, err error) {
	path, _ := syscall.UTF16PtrFromString(runKey)
	err = syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, access, &key)
	return key, err
}

// createRun ouvre la même clé pour y écrire, en la créant s'il le faut.
func createRun() (key syscall.Handle, err error) {
	path, _ := syscall.UTF16PtrFromString(runKey)
	code, _, _ := procCreateKey.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(path)), 0, 0, 0, syscall.KEY_SET_VALUE, 0, uintptr(unsafe.Pointer(&key)), 0)
	if code != 0 {
		return 0, syscall.Errno(code)
	}
	return key, nil
}

func (a Autostart) command() (string, error) {
	exe, err := program()
	if err != nil {
		return "", err
	}
	parts := []string{syscall.EscapeArg(exe)}
	for _, arg := range a.Args {
		parts = append(parts, syscall.EscapeArg(arg))
	}
	return strings.Join(parts, " "), nil
}

// Available indique si le lancement automatique est possible.
func (a Autostart) Available() bool { return true }

// Enabled indique si le lancement automatique est actif pour ce programme.
func (a Autostart) Enabled() bool {
	want, err := a.command()
	if err != nil {
		return false
	}
	key, err := openRun(syscall.KEY_QUERY_VALUE)
	if err != nil {
		return false
	}
	defer syscall.RegCloseKey(key)
	name, _ := syscall.UTF16PtrFromString(runName)
	buf := make([]uint16, 4096)
	size := uint32(len(buf) * 2)
	if syscall.RegQueryValueEx(key, name, nil, nil, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return false
	}
	return syscall.UTF16ToString(buf[:size/2]) == want
}

// Set active ou désactive le lancement automatique.
func (a Autostart) Set(on bool) error {
	name, _ := syscall.UTF16PtrFromString(runName)
	if !on {
		key, err := openRun(syscall.KEY_SET_VALUE)
		if err == syscall.ERROR_FILE_NOT_FOUND {
			return nil // aucun programme n'est lancé à l'ouverture de session
		}
		if err != nil {
			return err
		}
		defer syscall.RegCloseKey(key)
		code, _, _ := procDeleteValue.Call(uintptr(key), uintptr(unsafe.Pointer(name)))
		if e := syscall.Errno(code); e != 0 && e != syscall.ERROR_FILE_NOT_FOUND {
			return e
		}
		return nil
	}
	command, err := a.command()
	if err != nil {
		return err
	}
	value, err := syscall.UTF16FromString(command)
	if err != nil {
		return err
	}
	key, err := createRun()
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(key)
	code, _, _ := procSetValue.Call(uintptr(key), uintptr(unsafe.Pointer(name)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)*2))
	if code != 0 {
		return syscall.Errno(code)
	}
	return nil
}
