//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf16"

	win "golang.org/x/sys/windows"
)

const (
	adminTaskDescription = "EcoPaste administrator launch task"
	taskXMLNamespace     = "http://schemas.microsoft.com/windows/2004/02/mit/task"
)

// AdminTaskSpec describes the per-user Task Scheduler entry that launches
// EcoPaste elevated and, when requested, also at sign-in without a UAC prompt.
type AdminTaskSpec struct {
	Name         string
	UserSID      string
	Executable   string
	Arguments    string
	LogonTrigger bool
}

// BuildAdminTaskXML serializes a Task Scheduler 1.2 definition for the current
// user. encodeTaskFile adds the UTF-16LE BOM when writing the temporary file.
func buildAdminTaskXML(spec AdminTaskSpec, highest bool) ([]byte, error) {
	if spec.Name == "" || spec.UserSID == "" || spec.Executable == "" {
		return nil, errors.New("admin task spec is incomplete")
	}
	runLevel := "LeastPrivilege"
	if highest {
		runLevel = "HighestAvailable"
	}
	task := taskDocumentXML{
		Version: "1.2",
		XMLNS:   taskXMLNamespace,
		RegistrationInfo: taskRegistrationInfoXML{
			Description: adminTaskDescription,
		},
		Principals: taskPrincipalsXML{
			Principal: taskPrincipalXML{
				ID:        "Author",
				UserID:    spec.UserSID,
				LogonType: "InteractiveToken",
				RunLevel:  runLevel,
			},
		},
		Settings: taskSettingsXML{
			MultipleInstancesPolicy:    "Parallel",
			DisallowStartIfOnBatteries: false,
			StopIfGoingOnBatteries:     false,
			AllowHardTerminate:         true,
			StartWhenAvailable:         true,
			RunOnlyIfNetworkAvailable:  false,
			IdleSettings: taskIdleSettingsXML{
				StopOnIdleEnd: false,
				RestartOnIdle: false,
			},
			AllowStartOnDemand: true,
			Enabled:            true,
			Hidden:             false,
			RunOnlyIfIdle:      false,
			WakeToRun:          false,
			ExecutionTimeLimit: "PT0S",
			Priority:           4,
		},
		Actions: taskActionsXML{
			Context: "Author",
			Exec: &taskExecXML{
				Command:   spec.Executable,
				Arguments: spec.Arguments,
			},
		},
	}
	if spec.LogonTrigger {
		task.Triggers = taskTriggersXML{
			Logon: &taskLogonTriggerXML{
				Enabled: true,
				UserID:  spec.UserSID,
			},
		}
	}
	body, err := xml.MarshalIndent(task, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode admin task XML: %w", err)
	}
	header := []byte(`<?xml version="1.0" encoding="UTF-16"?>` + "\r\n")
	return append(header, body...), nil
}

type taskDocumentXML struct {
	XMLName          xml.Name                `xml:"Task"`
	Version          string                  `xml:"version,attr"`
	XMLNS            string                  `xml:"xmlns,attr"`
	RegistrationInfo taskRegistrationInfoXML `xml:"RegistrationInfo"`
	Triggers         taskTriggersXML         `xml:"Triggers"`
	Principals       taskPrincipalsXML       `xml:"Principals"`
	Settings         taskSettingsXML         `xml:"Settings"`
	Actions          taskActionsXML          `xml:"Actions"`
}

type taskRegistrationInfoXML struct {
	Description string `xml:"Description"`
}

type taskTriggersXML struct {
	Logon *taskLogonTriggerXML `xml:"LogonTrigger,omitempty"`
}

type taskLogonTriggerXML struct {
	Enabled bool   `xml:"Enabled"`
	UserID  string `xml:"UserId"`
}

type taskPrincipalsXML struct {
	Principal taskPrincipalXML `xml:"Principal"`
}

type taskPrincipalXML struct {
	ID        string `xml:"id,attr"`
	UserID    string `xml:"UserId"`
	LogonType string `xml:"LogonType"`
	RunLevel  string `xml:"RunLevel"`
}

type taskSettingsXML struct {
	MultipleInstancesPolicy    string              `xml:"MultipleInstancesPolicy"`
	DisallowStartIfOnBatteries bool                `xml:"DisallowStartIfOnBatteries"`
	StopIfGoingOnBatteries     bool                `xml:"StopIfGoingOnBatteries"`
	AllowHardTerminate         bool                `xml:"AllowHardTerminate"`
	StartWhenAvailable         bool                `xml:"StartWhenAvailable"`
	RunOnlyIfNetworkAvailable  bool                `xml:"RunOnlyIfNetworkAvailable"`
	IdleSettings               taskIdleSettingsXML `xml:"IdleSettings"`
	AllowStartOnDemand         bool                `xml:"AllowStartOnDemand"`
	Enabled                    bool                `xml:"Enabled"`
	Hidden                     bool                `xml:"Hidden"`
	RunOnlyIfIdle              bool                `xml:"RunOnlyIfIdle"`
	WakeToRun                  bool                `xml:"WakeToRun"`
	ExecutionTimeLimit         string              `xml:"ExecutionTimeLimit"`
	Priority                   int                 `xml:"Priority"`
}

type taskIdleSettingsXML struct {
	StopOnIdleEnd bool `xml:"StopOnIdleEnd"`
	RestartOnIdle bool `xml:"RestartOnIdle"`
}

type taskActionsXML struct {
	Context string       `xml:"Context,attr"`
	Exec    *taskExecXML `xml:"Exec,omitempty"`
}

type taskExecXML struct {
	Command   string `xml:"Command"`
	Arguments string `xml:"Arguments,omitempty"`
}

func encodeTaskFile(data []byte) []byte {
	units := utf16.Encode([]rune(string(data)))
	out := make([]byte, 2+len(units)*2)
	binary.LittleEndian.PutUint16(out[:2], 0xFEFF)
	for index, unit := range units {
		binary.LittleEndian.PutUint16(out[2+index*2:], unit)
	}
	return out
}

type queriedTask struct {
	Triggers   queriedTriggers
	Principals []queriedPrincipal
	Settings   queriedTaskSettings
	Actions    queriedActions
}

type queriedTaskXML struct {
	XMLName    xml.Name        `xml:"Task"`
	Triggers   queriedTriggers `xml:"Triggers"`
	Principals struct {
		Principal []queriedPrincipal `xml:"Principal"`
	} `xml:"Principals"`
	Settings queriedTaskSettings `xml:"Settings"`
	Actions  queriedActions      `xml:"Actions"`
}

type queriedTriggers struct {
	names  []string
	logons []queriedLogonTrigger
}

func (t *queriedTriggers) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case xml.StartElement:
			t.names = append(t.names, value.Name.Local)
			if value.Name.Local == "LogonTrigger" {
				var trigger queriedLogonTrigger
				if err := decoder.DecodeElement(&trigger, &value); err != nil {
					return err
				}
				t.logons = append(t.logons, trigger)
			} else if err := decoder.Skip(); err != nil {
				return err
			}
		case xml.EndElement:
			if value.Name == start.Name {
				return nil
			}
		}
	}
}

type queriedLogonTrigger struct {
	Enabled *bool  `xml:"Enabled"`
	UserID  string `xml:"UserId"`
}

type queriedPrincipal struct {
	UserID    string `xml:"UserId"`
	LogonType string `xml:"LogonType"`
	RunLevel  string `xml:"RunLevel"`
}

type queriedTaskSettings struct {
	Enabled *bool `xml:"Enabled"`
}

type queriedActions struct {
	names []string
	execs []queriedExec
}

func (a *queriedActions) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case xml.StartElement:
			a.names = append(a.names, value.Name.Local)
			if value.Name.Local == "Exec" {
				var action queriedExec
				if err := decoder.DecodeElement(&action, &value); err != nil {
					return err
				}
				a.execs = append(a.execs, action)
			} else if err := decoder.Skip(); err != nil {
				return err
			}
		case xml.EndElement:
			if value.Name == start.Name {
				return nil
			}
		}
	}
}

type queriedExec struct {
	Command   string `xml:"Command"`
	Arguments string `xml:"Arguments"`
}

func parseQueriedTask(data []byte) (queriedTask, error) {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})))
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) {
		return input, nil
	}
	var document queriedTaskXML
	if err := decoder.Decode(&document); err != nil {
		return queriedTask{}, fmt.Errorf("parse admin task XML: %w", err)
	}
	return queriedTask{
		Triggers:   document.Triggers,
		Principals: document.Principals.Principal,
		Settings:   document.Settings,
		Actions:    document.Actions,
	}, nil
}

func adminTaskMatchesXML(data []byte, spec AdminTaskSpec) (bool, error) {
	if spec.Name == "" || spec.UserSID == "" || spec.Executable == "" {
		return false, errors.New("admin task spec is incomplete")
	}
	task, err := parseQueriedTask(data)
	if err != nil {
		return false, err
	}
	if task.Settings.Enabled != nil && !*task.Settings.Enabled {
		return false, nil
	}
	wantSID, err := resolveUserSID(spec.UserSID)
	if err != nil {
		return false, err
	}
	if len(task.Principals) != 1 {
		return false, nil
	}
	principal := task.Principals[0]
	if !strings.EqualFold(principal.LogonType, "InteractiveToken") ||
		!strings.EqualFold(principal.RunLevel, "HighestAvailable") {
		return false, nil
	}
	principalSID, err := resolveUserSID(principal.UserID)
	if err != nil || !strings.EqualFold(principalSID, wantSID) {
		return false, nil
	}
	if spec.LogonTrigger {
		if len(task.Triggers.names) != 1 || task.Triggers.names[0] != "LogonTrigger" || len(task.Triggers.logons) != 1 {
			return false, nil
		}
		trigger := task.Triggers.logons[0]
		if trigger.Enabled != nil && !*trigger.Enabled {
			return false, nil
		}
		triggerSID, err := resolveUserSID(trigger.UserID)
		if err != nil || !strings.EqualFold(triggerSID, wantSID) {
			return false, nil
		}
	} else if len(task.Triggers.names) != 0 {
		return false, nil
	}
	if len(task.Actions.names) != 1 || task.Actions.names[0] != "Exec" || len(task.Actions.execs) != 1 {
		return false, nil
	}
	action := task.Actions.execs[0]
	if action.Arguments != spec.Arguments {
		return false, nil
	}
	return sameExecutablePath(action.Command, spec.Executable), nil
}

func resolveUserSID(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("empty task user")
	}
	if sid, err := win.StringToSid(value); err == nil && sid != nil {
		if canonical := sid.String(); canonical != "" {
			return canonical, nil
		}
	}
	sid, _, _, err := win.LookupSID("", value)
	if err != nil {
		return "", err
	}
	if sid == nil {
		return "", errors.New("resolved task user has no SID")
	}
	canonical := sid.String()
	if canonical == "" {
		return "", errors.New("convert resolved task user SID")
	}
	return canonical, nil
}

func sameExecutablePath(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
