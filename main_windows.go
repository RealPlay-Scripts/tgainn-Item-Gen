//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	pRegisterClassExW     = user32.NewProc("RegisterClassExW")
	pCreateWindowExW      = user32.NewProc("CreateWindowExW")
	pDefWindowProcW       = user32.NewProc("DefWindowProcW")
	pGetMessageW          = user32.NewProc("GetMessageW")
	pTranslateMessage     = user32.NewProc("TranslateMessage")
	pDispatchMessageW     = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW     = user32.NewProc("IsDialogMessageW")
	pPostQuitMessage      = user32.NewProc("PostQuitMessage")
	pShowWindow           = user32.NewProc("ShowWindow")
	pUpdateWindow         = user32.NewProc("UpdateWindow")
	pLoadCursorW          = user32.NewProc("LoadCursorW")
	pLoadIconW            = user32.NewProc("LoadIconW")
	pSendMessageW         = user32.NewProc("SendMessageW")
	pMoveWindow           = user32.NewProc("MoveWindow")
	pMessageBoxW          = user32.NewProc("MessageBoxW")
	pGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	pSetProcessDPIAware   = user32.NewProc("SetProcessDPIAware")
	pGetDC                = user32.NewProc("GetDC")
	pReleaseDC            = user32.NewProc("ReleaseDC")
	pEnableWindow         = user32.NewProc("EnableWindow")
	pSetCursor            = user32.NewProc("SetCursor")
	pGetClientRect        = user32.NewProc("GetClientRect")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pCreateActCtxW    = kernel32.NewProc("CreateActCtxW")
	pActivateActCtx   = kernel32.NewProc("ActivateActCtx")

	pCreateFontW   = gdi32.NewProc("CreateFontW")
	pGetDeviceCaps = gdi32.NewProc("GetDeviceCaps")

	pGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")

	pDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	pDragQueryFileW  = shell32.NewProc("DragQueryFileW")
	pDragFinish      = shell32.NewProc("DragFinish")
	pShellExecuteW   = shell32.NewProc("ShellExecuteW")

	pInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	wsChild            = 0x40000000
	wsTabStop          = 0x00010000
	wsGroup            = 0x00020000
	wsVScroll          = 0x00200000
	wsHScroll          = 0x00100000
	wsExClientEdge     = 0x00000200
	wsExAcceptFiles    = 0x00000010

	bsPushButton    = 0x0
	bsDefPushButton = 0x1
	bsAutoCheckBox  = 0x3
	bsAutoRadio     = 0x9

	lbsNotify          = 0x1
	lbsNoIntegral      = 0x100
	lbsExtendedSel     = 0x800
	lbsHasStrings      = 0x40
	lbAddString        = 0x180
	lbDeleteString     = 0x182
	lbResetContent     = 0x184
	lbGetSelCount      = 0x190
	lbGetSelItems      = 0x191
	lbSetHorizontalExt = 0x194

	esMultiline   = 0x4
	esAutoVScroll = 0x40
	esAutoHScroll = 0x80
	esReadOnly    = 0x800
	emSetSel      = 0xB1
	emReplaceSel  = 0xC2

	bmGetCheck = 0xF0
	bmSetCheck = 0xF1

	wmDestroy       = 0x2
	wmSize          = 0x5
	wmSetFont       = 0x30
	wmGetMinMaxInfo = 0x24
	wmCommand       = 0x111
	wmDropFiles     = 0x233

	idAdd     = 101
	idRemove  = 102
	idClear   = 103
	idConvert = 104
	idMerge   = 105
	idWebp    = 106
	idJSON    = 107
	idLua     = 108
	idMeta    = 112
	idCode    = 113
	idAmmo    = 114
	idList    = 110
	idLog     = 111

	mbOK        = 0x0
	mbYesNo     = 0x4
	mbIconInfo  = 0x40
	mbIconWarn  = 0x30
	mbIconError = 0x10
	idYes       = 6
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type minMaxInfo struct {
	reserved, maxSize, maxPosition, minTrackSize, maxTrackSize point
}

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

type actCtx struct {
	cbSize                 uint32
	dwFlags                uint32
	lpSource               *uint16
	wProcessorArchitecture uint16
	wLangID                uint16
	lpAssemblyDirectory    *uint16
	lpResourceName         *uint16
	lpApplicationName      *uint16
	hModule                uintptr
}

type initCommonControlsEx struct {
	dwSize uint32
	dwICC  uint32
}

var (
	hInst                   uintptr
	mainWnd                 uintptr
	hList, hLog, hLabel     uintptr
	hAdd, hRemove, hClear   uintptr
	hConvert, hMerge, hWebp uintptr
	hJSON, hLua, hOptLabel  uintptr
	hMeta, hCode, hAmmo     uintptr
	hAlsoLabel              uintptr
	hFont, hBold            uintptr
	dpi                     = 96
	files                   []string
	lastDir                 string
)

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// u16multi builds a double-NUL terminated list (for dialog filters).
func u16multi(parts ...string) *uint16 {
	var buf []uint16
	for _, p := range parts {
		buf = append(buf, utf16.Encode([]rune(p))...)
		buf = append(buf, 0)
	}
	buf = append(buf, 0)
	return &buf[0]
}

func sc(n int) int32 { return int32(n * dpi / 96) }

func send(h uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(h, uintptr(msg), w, l)
	return r
}

func msgBox(text, title string, flags uintptr) int {
	r, _, _ := pMessageBoxW.Call(mainWnd, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), flags)
	return int(r)
}

func createCtl(exStyle uintptr, class, text string, style uintptr, id int) uintptr {
	h, _, _ := pCreateWindowExW.Call(exStyle,
		uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(text))),
		style|wsChild|wsVisible, 0, 0, 10, 10, mainWnd, uintptr(id), hInst, 0)
	send(h, wmSetFont, hFont, 1)
	return h
}

func enableVisualStyles() {
	manifest := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
</assembly>`
	path := filepath.Join(os.TempDir(), "tgiann_item_converter.manifest")
	if err := os.WriteFile(path, []byte(manifest), 0644); err != nil {
		return
	}
	ctx := actCtx{lpSource: u16(path)}
	ctx.cbSize = uint32(unsafe.Sizeof(ctx))
	h, _, _ := pCreateActCtxW.Call(uintptr(unsafe.Pointer(&ctx)))
	if h != 0 && h != ^uintptr(0) {
		var cookie uintptr
		pActivateActCtx.Call(h, uintptr(unsafe.Pointer(&cookie)))
	}
	icc := initCommonControlsEx{dwICC: 0xFF}
	icc.dwSize = uint32(unsafe.Sizeof(icc))
	pInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
}

func appendLog(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", "\r\n") + "\r\n"
	n, _, _ := pGetWindowTextLengthW.Call(hLog)
	send(hLog, emSetSel, n, n)
	send(hLog, emReplaceSel, 0, uintptr(unsafe.Pointer(u16(s))))
}

func refreshList() {
	send(hList, lbResetContent, 0, 0)
	for _, f := range files {
		send(hList, lbAddString, 0, uintptr(unsafe.Pointer(u16(f))))
	}
	send(hList, lbSetHorizontalExt, uintptr(sc(1600)), 0)
	enabled := uintptr(0)
	if len(files) > 0 {
		enabled = 1
	}
	pEnableWindow.Call(hConvert, enabled)
}

func addFiles(paths []string) {
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st.IsDir() {
			// a dropped folder: take the item-like files in it
			entries, _ := os.ReadDir(p)
			for _, e := range entries {
				ext := strings.ToLower(filepath.Ext(e.Name()))
				if !e.IsDir() && (ext == ".lua" || ext == ".json" || ext == ".sql") {
					addFiles([]string{filepath.Join(p, e.Name())})
				}
			}
			continue
		}
		dup := false
		for _, f := range files {
			if strings.EqualFold(f, p) {
				dup = true
			}
		}
		if !dup {
			files = append(files, p)
			lastDir = filepath.Dir(p)
		}
	}
	refreshList()
}

func openDialog() {
	buf := make([]uint16, 65536)
	ofn := openFileName{
		hwndOwner:    mainWnd,
		lpstrFilter:  u16multi("Item files (*.lua; *.json; *.sql)", "*.lua;*.json;*.sql", "All files (*.*)", "*.*"),
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   u16("Choose item / weapon files"),
		flags:        0x200 | 0x80000 | 0x1000 | 0x800 | 0x8, // multiselect, explorer, file+path must exist, nochangedir
	}
	if lastDir != "" {
		ofn.lpstrInitialDir = u16(lastDir)
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(buf)
	if r == 0 {
		return
	}
	var parts []string
	start := 0
	for i, c := range buf {
		if c == 0 {
			if i == start {
				break
			}
			parts = append(parts, string(utf16.Decode(buf[start:i])))
			start = i + 1
		}
	}
	if len(parts) == 1 {
		addFiles(parts)
		return
	}
	var full []string
	for _, f := range parts[1:] {
		full = append(full, filepath.Join(parts[0], f))
	}
	addFiles(full)
}

func saveDialog(defName, defExt string, lua bool) string {
	buf := make([]uint16, 4096)
	copy(buf, utf16.Encode([]rune(defName)))
	filter := u16multi("JSON file (*.json)", "*.json", "All files (*.*)", "*.*")
	if lua {
		filter = u16multi("Lua file (*.lua)", "*.lua", "All files (*.*)", "*.*")
	}
	ofn := openFileName{
		hwndOwner:    mainWnd,
		lpstrFilter:  filter,
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   u16("Save tgiann-inventory items"),
		lpstrDefExt:  u16(defExt),
		flags:        0x80000 | 0x800 | 0x8, // explorer, pathmustexist, nochangedir (overwrite asked below)
	}
	if lastDir != "" {
		ofn.lpstrInitialDir = u16(lastDir)
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := pGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(buf)
	if r == 0 {
		return ""
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return string(utf16.Decode(buf[:n]))
}

func checked(h uintptr) bool { return send(h, bmGetCheck, 0, 0) == 1 }

func removeSelected() {
	cnt := int(send(hList, lbGetSelCount, 0, 0))
	if cnt <= 0 {
		return
	}
	sel := make([]int32, cnt)
	send(hList, lbGetSelItems, uintptr(cnt), uintptr(unsafe.Pointer(&sel[0])))
	drop := map[int]bool{}
	for _, i := range sel {
		drop[int(i)] = true
	}
	var keep []string
	for i, f := range files {
		if !drop[i] {
			keep = append(keep, f)
		}
	}
	files = keep
	refreshList()
}

func convert() {
	if len(files) == 0 {
		msgBox("Add some item files first (drag them onto this window or press Add files).", "Nothing to convert", mbOK|mbIconWarn)
		return
	}
	lua := checked(hLua)
	opt := Options{WebpImages: checked(hWebp), Merge: checked(hMerge) && !lua, Format: "json",
		Metadata: checked(hMeta), ItemCode: checked(hCode), AmmoConfig: checked(hAmmo)}
	if lua {
		opt.Format = "lua"
	}
	appendLog("──────── Converting " + fmt.Sprint(len(files)) + " file(s) ────────")
	r := NewResult()
	errs := 0
	for _, f := range files {
		if err := r.AddFile(f, opt); err != nil {
			appendLog("ERROR  " + err.Error())
			errs++
		}
	}
	for _, l := range r.Log {
		appendLog("OK     " + l)
	}
	if len(r.Warnings) > 0 {
		appendLog(fmt.Sprintf("NOTE   %d item(s) had Lua functions that can't be converted:", len(r.Warnings)))
		for _, w := range r.Warnings {
			appendLog("         " + w)
		}
	}
	if len(r.Items) == 0 {
		msgBox("No items were found in the selected files.", "Nothing found", mbOK|mbIconWarn)
		return
	}
	weapons := 0
	for _, it := range r.Items {
		if it.Type == "weapon" {
			weapons++
		}
	}
	appendLog(fmt.Sprintf("Total: %d unique items (%d weapons)", len(r.Items), weapons))

	defName, defExt := "items.json", "json"
	if lua {
		defName, defExt = "tgiann_items.lua", "lua"
	}
	out := saveDialog(defName, defExt, lua)
	if out == "" {
		appendLog("Save cancelled.")
		return
	}
	if _, err := os.Stat(out); err == nil && !opt.Merge {
		if msgBox(filepath.Base(out)+" already exists.\n\nReplace it? (Tick \"Merge into existing file\" to keep the items already in it.)", "Replace file?", mbYesNo|mbIconWarn) != idYes {
			appendLog("Save cancelled.")
			return
		}
	}
	msg, err := r.Write(out, opt)
	if err != nil {
		appendLog("ERROR  " + err.Error())
		msgBox(err.Error(), "Could not save", mbOK|mbIconError)
		return
	}
	appendLog("SAVED  " + msg)
	for _, m := range r.WriteExtras(out, opt) {
		if strings.HasPrefix(m, "ERROR") {
			appendLog(m)
		} else if strings.HasPrefix(m, "Saved") {
			appendLog("SAVED  " + m)
			msg += "\n" + m
		} else {
			appendLog("       " + m)
		}
	}
	if msgBox(msg+"\n\nOpen the folder?", "Done", mbYesNo|mbIconInfo) == idYes {
		pShellExecuteW.Call(mainWnd, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16("explorer.exe"))),
			uintptr(unsafe.Pointer(u16("/select,\""+out+"\""))), 0, 1)
	}
}

func layout(w, h int32) {
	m := sc(12)
	btnH := sc(30)
	rowH := sc(24)
	logH := sc(170)
	y := m
	pMoveWindow.Call(hLabel, uintptr(m), uintptr(y), uintptr(w-2*m), uintptr(sc(20)), 1)
	y += sc(24)
	bottom := btnH + sc(8) + rowH*4 + sc(8) + sc(36) + sc(10) + logH + m
	listH := h - y - bottom
	if listH < sc(60) {
		listH = sc(60)
	}
	pMoveWindow.Call(hList, uintptr(m), uintptr(y), uintptr(w-2*m), uintptr(listH), 1)
	y += listH + sc(8)
	bw := sc(130)
	pMoveWindow.Call(hAdd, uintptr(m), uintptr(y), uintptr(bw), uintptr(btnH), 1)
	pMoveWindow.Call(hRemove, uintptr(m+bw+sc(8)), uintptr(y), uintptr(bw), uintptr(btnH), 1)
	pMoveWindow.Call(hClear, uintptr(m+2*(bw+sc(8))), uintptr(y), uintptr(sc(90)), uintptr(btnH), 1)
	y += btnH + sc(8)
	half := (w - 2*m) / 2
	pMoveWindow.Call(hOptLabel, uintptr(m), uintptr(y+sc(3)), uintptr(sc(60)), uintptr(rowH), 1)
	pMoveWindow.Call(hJSON, uintptr(m+sc(60)), uintptr(y), uintptr(half-sc(60)), uintptr(rowH), 1)
	pMoveWindow.Call(hMerge, uintptr(m+half), uintptr(y), uintptr(half), uintptr(rowH), 1)
	y += rowH
	pMoveWindow.Call(hLua, uintptr(m+sc(60)), uintptr(y), uintptr(half-sc(60)), uintptr(rowH), 1)
	pMoveWindow.Call(hWebp, uintptr(m+half), uintptr(y), uintptr(half), uintptr(rowH), 1)
	y += rowH
	pMoveWindow.Call(hAlsoLabel, uintptr(m), uintptr(y+sc(3)), uintptr(sc(60)), uintptr(rowH), 1)
	pMoveWindow.Call(hMeta, uintptr(m+sc(60)), uintptr(y), uintptr(half-sc(60)), uintptr(rowH), 1)
	pMoveWindow.Call(hCode, uintptr(m+half), uintptr(y), uintptr(half), uintptr(rowH), 1)
	y += rowH
	pMoveWindow.Call(hAmmo, uintptr(m+half), uintptr(y), uintptr(half), uintptr(rowH), 1)
	y += rowH + sc(8)
	pMoveWindow.Call(hConvert, uintptr(m), uintptr(y), uintptr(w-2*m), uintptr(sc(36)), 1)
	y += sc(36) + sc(10)
	pMoveWindow.Call(hLog, uintptr(m), uintptr(y), uintptr(w-2*m), uintptr(h-y-m), 1)
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSize:
		layout(int32(lParam&0xFFFF), int32((lParam>>16)&0xFFFF))
		return 0
	case wmGetMinMaxInfo:
		mmi := (*minMaxInfo)(unsafe.Pointer(lParam))
		mmi.minTrackSize = point{sc(680), sc(620)}
		return 0
	case wmCommand:
		id := int(wParam & 0xFFFF)
		switch id {
		case idAdd:
			openDialog()
		case idRemove:
			removeSelected()
		case idClear:
			files = nil
			refreshList()
		case idConvert:
			convert()
		case idLua:
			pEnableWindow.Call(hMerge, 0)
		case idJSON:
			pEnableWindow.Call(hMerge, 1)
		}
		return 0
	case wmDropFiles:
		hDrop := wParam
		n, _, _ := pDragQueryFileW.Call(hDrop, 0xFFFFFFFF, 0, 0)
		var paths []string
		for i := uintptr(0); i < n; i++ {
			buf := make([]uint16, 1024)
			l, _, _ := pDragQueryFileW.Call(hDrop, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			paths = append(paths, string(utf16.Decode(buf[:l])))
		}
		pDragFinish.Call(hDrop)
		addFiles(paths)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func main() {
	runtime.LockOSThread()
	pSetProcessDPIAware.Call()
	enableVisualStyles()

	hInst, _, _ = pGetModuleHandleW.Call(0)
	if hdc, _, _ := pGetDC.Call(0); hdc != 0 {
		d, _, _ := pGetDeviceCaps.Call(hdc, 90) // LOGPIXELSY
		if d > 0 {
			dpi = int(d)
		}
		pReleaseDC.Call(0, hdc)
	}
	fontH := -(9 * dpi / 72)
	hFont, _, _ = pCreateFontW.Call(uintptr(fontH), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	hBold, _, _ = pCreateFontW.Call(uintptr(-(10 * dpi / 72)), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	monoFont, _, _ := pCreateFontW.Call(uintptr(fontH), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Consolas"))))

	cursor, _, _ := pLoadCursorW.Call(0, 32512)
	icon, _, _ := pLoadIconW.Call(0, 32512)
	className := u16("TgiannItemConverter")
	wc := wndClassEx{
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hCursor:       cursor,
		hIcon:         icon,
		hIconSm:       icon,
		hbrBackground: 16, // COLOR_BTNFACE + 1
		lpszClassName: className,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	mainWnd, _, _ = pCreateWindowExW.Call(wsExAcceptFiles,
		uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(u16("TGIANN Item Converter  —  FiveM items/weapons → tgiann-inventory"))),
		wsOverlappedWindow, 0x80000000, 0x80000000, uintptr(sc(800)), uintptr(sc(760)), 0, 0, hInst, 0)

	hLabel = createCtl(0, "STATIC", "Source files  (ox_inventory, qb-core / qbox, ps / lj, ESX .sql, .json)  —  drag && drop files or folders here", 0, 0)
	send(hLabel, wmSetFont, hBold, 1)
	hList = createCtl(wsExClientEdge, "LISTBOX", "", wsTabStop|wsVScroll|wsHScroll|lbsNotify|lbsNoIntegral|lbsExtendedSel|lbsHasStrings, idList)
	hAdd = createCtl(0, "BUTTON", "Add files…", wsTabStop|bsPushButton, idAdd)
	hRemove = createCtl(0, "BUTTON", "Remove selected", wsTabStop|bsPushButton, idRemove)
	hClear = createCtl(0, "BUTTON", "Clear", wsTabStop|bsPushButton, idClear)
	hOptLabel = createCtl(0, "STATIC", "Output:", 0, 0)
	hJSON = createCtl(0, "BUTTON", "items.json  (JSON)", wsTabStop|wsGroup|bsAutoRadio, idJSON)
	hLua = createCtl(0, "BUTTON", "Lua entries  (items.lua style)", bsAutoRadio, idLua)
	hMerge = createCtl(0, "BUTTON", "Merge into existing file (keep its items, make .bak)", wsTabStop|wsGroup|bsAutoCheckBox, idMerge)
	hWebp = createCtl(0, "BUTTON", "Use .webp image names (tgiann default)", wsTabStop|bsAutoCheckBox, idWebp)
	hAlsoLabel = createCtl(0, "STATIC", "Also:", 0, 0)
	hMeta = createCtl(0, "BUTTON", "Copy item metadata (ox metadata / qb info)", wsTabStop|bsAutoCheckBox, idMeta)
	hCode = createCtl(0, "BUTTON", "Create configItemCode (item buttons && callbacks)", wsTabStop|bsAutoCheckBox, idCode)
	hAmmo = createCtl(0, "BUTTON", "Create configAmmo (ammo items → weapons)", wsTabStop|bsAutoCheckBox, idAmmo)
	hConvert = createCtl(0, "BUTTON", "Convert && Save…", wsTabStop|bsDefPushButton, idConvert)
	send(hConvert, wmSetFont, hBold, 1)
	hLog = createCtl(wsExClientEdge, "EDIT", "", wsVScroll|wsHScroll|esMultiline|esAutoVScroll|esAutoHScroll|esReadOnly, idLog)
	send(hLog, wmSetFont, monoFont, 1)

	send(hJSON, bmSetCheck, 1, 0)
	send(hWebp, bmSetCheck, 1, 0)
	send(hMeta, bmSetCheck, 1, 0)
	send(hCode, bmSetCheck, 1, 0)
	send(hAmmo, bmSetCheck, 1, 0)
	pDragAcceptFiles.Call(mainWnd, 1)

	appendLog("Add your item files (e.g. ox_inventory/data/items.lua + weapons.lua, or qb-core/shared/items.lua + weapons.lua),")
	appendLog("then press Convert & Save. Files with the same item are merged (e.g. qb items.lua + weapons.lua).")
	appendLog("configItemCode_converted.lua and configAmmo_converted.lua are saved next to your output file.")
	appendLog("")

	if len(os.Args) > 1 {
		addFiles(os.Args[1:])
	} else {
		refreshList()
	}

	var rc struct{ l, t, r, b int32 }
	pGetClientRect.Call(mainWnd, uintptr(unsafe.Pointer(&rc)))
	layout(rc.r-rc.l, rc.b-rc.t)

	pShowWindow.Call(mainWnd, 1)
	pUpdateWindow.Call(mainWnd)
	pSetCursor.Call(cursor)

	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessageW.Call(mainWnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
