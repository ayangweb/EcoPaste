//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

const testSID = `S-1-5-21-450628744-4123659401-4243273485-1001`

func TestBuildAdminTaskXMLElementsAndEncoding(t *testing.T) {
	spec := AdminTaskSpec{
		Name:         "EcoPasteAdmin-test",
		UserSID:      testSID,
		Executable:   `C:\Users\应用\EcoPaste.exe`,
		Arguments:    "--ecopaste-admin-task",
		LogonTrigger: true,
	}
	data, err := buildAdminTaskXML(spec, true)
	if err != nil {
		t.Fatalf("buildAdminTaskXML: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		`<?xml version="1.0" encoding="UTF-16"?>`,
		`xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task"`,
		`<RunLevel>HighestAvailable</RunLevel>`,
		`<LogonType>InteractiveToken</LogonType>`,
		`<LogonTrigger>`,
		`<UserId>` + testSID + `</UserId>`,
		`<Command>C:\Users\应用\EcoPaste.exe</Command>`,
		`<Arguments>--ecopaste-admin-task</Arguments>`,
		`<MultipleInstancesPolicy>Parallel</MultipleInstancesPolicy>`,
		`<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>`,
		`<AllowStartOnDemand>true</AllowStartOnDemand>`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("task XML missing %q:\n%s", want, text)
		}
	}
	encoded := encodeTaskFile(data)
	if len(encoded) < 2 || encoded[0] != 0xFF || encoded[1] != 0xFE {
		t.Fatalf("task XML should start with a UTF-16LE BOM, got %x", encoded[:min(len(encoded), 4)])
	}
	units := make([]uint16, 0, (len(encoded)-2)/2)
	for i := 2; i+1 < len(encoded); i += 2 {
		units = append(units, binary.LittleEndian.Uint16(encoded[i:i+2]))
	}
	if decoded := string(utf16.Decode(units)); decoded != text {
		t.Fatalf("UTF-16LE round trip differs:\n%s", decoded)
	}
}

func TestAdminTaskMatchesXMLRoundTrip(t *testing.T) {
	base := AdminTaskSpec{
		Name:       "EcoPasteAdmin-test",
		UserSID:    testSID,
		Executable: `C:\Program Files\EcoPaste\EcoPaste.exe`,
		Arguments:  "--ecopaste-admin-task",
	}
	for _, logon := range []bool{false, true} {
		spec := base
		spec.LogonTrigger = logon
		xmlData, err := buildAdminTaskXML(spec, true)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		ok, err := adminTaskMatchesXML(xmlData, spec)
		if err != nil || !ok {
			t.Fatalf("logon=%v: match=%v err=%v, want true", logon, ok, err)
		}
		flipped := spec
		flipped.LogonTrigger = !logon
		ok, err = adminTaskMatchesXML(xmlData, flipped)
		if err != nil || ok {
			t.Fatalf("logon=%v: flipping trigger matched=%v err=%v, want false", logon, ok, err)
		}
		otherArgs := spec
		otherArgs.Arguments = "--other"
		ok, err = adminTaskMatchesXML(xmlData, otherArgs)
		if err != nil || ok {
			t.Fatalf("logon=%v: different arguments matched=%v err=%v, want false", logon, ok, err)
		}
		otherExe := spec
		otherExe.Executable = `C:\Program Files\EcoPaste\Other.exe`
		ok, err = adminTaskMatchesXML(xmlData, otherExe)
		if err != nil || ok {
			t.Fatalf("logon=%v: different executable matched=%v err=%v, want false", logon, ok, err)
		}
	}
}

func TestAdminTaskMatchesWindowsNormalizedQueryXML(t *testing.T) {
	base := AdminTaskSpec{
		Name:       "EcoPasteAdmin-test",
		UserSID:    testSID,
		Executable: `C:\Program Files\EcoPaste\EcoPaste.exe`,
		Arguments:  "--ecopaste-admin-task",
	}
	const normalizedLogon = `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <Triggers>
    <LogonTrigger>
      <UserId>` + testSID + `</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + testSID + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>HighestAvailable</RunLevel>
    </Principal>
  </Principals>
  <Settings></Settings>
  <Actions Context="Author">
    <Exec>
      <Command>c:\program files\ecopaste\ecopaste.exe</Command>
      <Arguments>--ecopaste-admin-task</Arguments>
    </Exec>
  </Actions>
</Task>`
	spec := base
	spec.LogonTrigger = true
	ok, err := adminTaskMatchesXML([]byte(normalizedLogon), spec)
	if err != nil || !ok {
		t.Fatalf("normalized logon task: match=%v err=%v, want true", ok, err)
	}

	const normalizedDemand = `<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <Triggers />
  <Principals><Principal id="Author"><UserId>` + testSID + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
  <Settings><Enabled>true</Enabled></Settings>
  <Actions Context="Author"><Exec><Command>C:\Program Files\EcoPaste\EcoPaste.exe</Command><Arguments>--ecopaste-admin-task</Arguments></Exec></Actions>
</Task>`
	ok, err = adminTaskMatchesXML([]byte(normalizedDemand), base)
	if err != nil || !ok {
		t.Fatalf("normalized demand task: match=%v err=%v, want true", ok, err)
	}

	disabledTrigger := strings.Replace(normalizedLogon, "<LogonTrigger>", "<LogonTrigger><Enabled>false</Enabled>", 1)
	if ok, err := adminTaskMatchesXML([]byte(disabledTrigger), spec); err != nil || ok {
		t.Fatalf("disabled trigger matched=%v err=%v, want false", ok, err)
	}
	disabledTask := strings.Replace(normalizedLogon, "<Settings></Settings>", "<Settings><Enabled>false</Enabled></Settings>", 1)
	if ok, err := adminTaskMatchesXML([]byte(disabledTask), spec); err != nil || ok {
		t.Fatalf("disabled task matched=%v err=%v, want false", ok, err)
	}
	least := strings.Replace(normalizedLogon, "<RunLevel>HighestAvailable</RunLevel>", "<RunLevel>LeastPrivilege</RunLevel>", 1)
	if ok, err := adminTaskMatchesXML([]byte(least), spec); err != nil || ok {
		t.Fatalf("least privilege task matched=%v err=%v, want false", ok, err)
	}
	extraTrigger := strings.Replace(normalizedLogon, "</Triggers>", "<TimeTrigger><Enabled>true</Enabled></TimeTrigger></Triggers>", 1)
	if ok, err := adminTaskMatchesXML([]byte(extraTrigger), spec); err != nil || ok {
		t.Fatalf("extra trigger matched=%v err=%v, want false", ok, err)
	}
	otherUser := strings.ReplaceAll(normalizedLogon, testSID, `S-1-5-21-1-2-3-1002`)
	if ok, err := adminTaskMatchesXML([]byte(otherUser), spec); err != nil || ok {
		t.Fatalf("other user matched=%v err=%v, want false", ok, err)
	}
	otherArgs := strings.Replace(normalizedLogon, "--ecopaste-admin-task", "--other", 1)
	if ok, err := adminTaskMatchesXML([]byte(otherArgs), spec); err != nil || ok {
		t.Fatalf("other arguments matched=%v err=%v, want false", ok, err)
	}
	extraPrincipal := strings.Replace(normalizedLogon, "</Principals>", `<Principal id="Other"><UserId>`+testSID+`</UserId></Principal></Principals>`, 1)
	if ok, err := adminTaskMatchesXML([]byte(extraPrincipal), spec); err != nil || ok {
		t.Fatalf("extra principal matched=%v err=%v, want false", ok, err)
	}
	if _, err := adminTaskMatchesXML([]byte(`<Task>`), spec); err == nil {
		t.Fatal("malformed task XML should return an error")
	}
}

func TestAdminTaskNameIsolatesAppAndUser(t *testing.T) {
	a := AdminTaskName("com.ayangweb.eco-paste", testSID)
	b := AdminTaskName("com.ayangweb.eco-paste.dev", testSID)
	c := AdminTaskName("com.ayangweb.eco-paste", `S-1-5-21-1-2-3-1002`)
	if a == b || a == c || b == c {
		t.Fatalf("task names should differ: %q %q %q", a, b, c)
	}
	if !strings.HasPrefix(a, "EcoPasteAdmin-") || len(a) != len("EcoPasteAdmin-")+16 {
		t.Fatalf("unexpected task name %q", a)
	}
	if a != AdminTaskName("com.ayangweb.eco-paste", strings.ToLower(testSID)) {
		t.Fatal("task name should ignore SID case")
	}
}

func TestDecodeCommandOutputEncodings(t *testing.T) {
	if got := decodeCommandOutput([]byte("<Task />")); got != "<Task />" {
		t.Fatalf("ASCII decode = %q", got)
	}
	if got := decodeCommandOutput([]byte{0xEF, 0xBB, 0xBF, '<', 'T'}); got != "<T" {
		t.Fatalf("UTF-8 BOM decode = %q", got)
	}
	units := utf16.Encode([]rune(`<Command>C:\应用\EcoPaste.exe</Command>`))
	encoded := make([]byte, 2+len(units)*2)
	encoded[0], encoded[1] = 0xFF, 0xFE
	for i, unit := range units {
		binary.LittleEndian.PutUint16(encoded[2+i*2:], unit)
	}
	if got := decodeCommandOutput(encoded); got != `<Command>C:\应用\EcoPaste.exe</Command>` {
		t.Fatalf("UTF-16LE decode = %q", got)
	}
}

func TestLegacyTaskBelongsTo(t *testing.T) {
	if !legacyTaskBelongsTo(`C:\Apps\EcoPaste.exe`, `C:\Program Files\EcoPaste\EcoPaste.exe`) {
		t.Fatal("legacy task with EcoPaste.exe basename should be removed")
	}
	if !legacyTaskBelongsTo(`c:\apps\ecopaste.exe`, `C:\Apps\EcoPaste.exe`) {
		t.Fatal("legacy task path comparison should ignore case")
	}
	if legacyTaskBelongsTo(`C:\Apps\Other.exe`, `C:\Apps\EcoPaste.exe`) {
		t.Fatal("legacy task for another executable should be left alone")
	}
	if legacyTaskBelongsTo("", `C:\Apps\EcoPaste.exe`) {
		t.Fatal("empty legacy command should be left alone")
	}
}

func TestResolveCurrentUserSID(t *testing.T) {
	sid, err := CurrentUserSID()
	if err != nil {
		t.Fatalf("CurrentUserSID: %v", err)
	}
	if !strings.HasPrefix(sid, "S-1-") {
		t.Fatalf("unexpected SID %q", sid)
	}
	resolved, err := resolveUserSID(sid)
	if err != nil || !strings.EqualFold(resolved, sid) {
		t.Fatalf("resolve SID = %q err=%v, want %q", resolved, err, sid)
	}
	account := os.Getenv("USERDOMAIN") + `\` + os.Getenv("USERNAME")
	if !strings.Contains(account, `\`) || strings.HasPrefix(account, `\`) {
		return
	}
	resolved, err = resolveUserSID(account)
	if err != nil {
		t.Fatalf("resolve %q: %v", account, err)
	}
	if !strings.EqualFold(resolved, sid) {
		t.Fatalf("resolve %q = %q, want %q", account, resolved, sid)
	}
}

func TestLaunchArgumentsIncludesRawCommandLine(t *testing.T) {
	args := LaunchArguments()
	if len(args) == 0 {
		t.Fatal("LaunchArguments returned no parts")
	}
	if !bytes.Contains([]byte(strings.Join(args, " ")), []byte(args[0])) {
		t.Fatal("raw launch arguments should include the program path")
	}
}
