//go:build darwin

package macos

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const (
	legacyLoginAgentFile  = "EcoPaste.plist"
	legacyLoginAgentLabel = "EcoPaste"
	legacyAutoLaunchArg   = "--auto-launch"
)

// RemoveLegacyLoginAgent removes the LaunchAgent written by EcoPaste 1.x when
// it still launches EcoPaste. Without this, sign-in can start both the 1.x
// LaunchAgent and the 2.x SMAppService entry.
func RemoveLegacyLoginAgent() (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	return removeLegacyLoginAgent(filepath.Join(home, "Library", "LaunchAgents", legacyLoginAgentFile))
}

func removeLegacyLoginAgent(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if !legacyLoginAgentBelongsToEcoPaste(data) {
		return false, nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, nil
}

func legacyLoginAgentBelongsToEcoPaste(data []byte) bool {
	label, programArguments, ok := parseLegacyLoginAgent(data)
	if !ok || label != legacyLoginAgentLabel {
		return false
	}
	for _, arg := range programArguments {
		if arg == legacyAutoLaunchArg {
			return true
		}
	}
	return false
}

func parseLegacyLoginAgent(data []byte) (label string, programArguments []string, ok bool) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var currentKey string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return label, programArguments, true
		}
		if err != nil {
			return "", nil, false
		}
		switch element := token.(type) {
		case xml.StartElement:
			switch element.Name.Local {
			case "key":
				var key string
				if err := decoder.DecodeElement(&key, &element); err != nil {
					return "", nil, false
				}
				currentKey = key
			case "string":
				var value string
				if err := decoder.DecodeElement(&value, &element); err != nil {
					return "", nil, false
				}
				if currentKey == "Label" {
					label = value
				}
			case "array":
				if currentKey != "ProgramArguments" {
					if err := decoder.Skip(); err != nil {
						return "", nil, false
					}
					continue
				}
				args, err := decodePlistStringArray(decoder, element)
				if err != nil {
					return "", nil, false
				}
				programArguments = args
			}
		}
	}
}

func decodePlistStringArray(decoder *xml.Decoder, start xml.StartElement) ([]string, error) {
	var values []string
	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch element := token.(type) {
		case xml.StartElement:
			if element.Name.Local != "string" {
				if err := decoder.Skip(); err != nil {
					return nil, err
				}
				continue
			}
			var value string
			if err := decoder.DecodeElement(&value, &element); err != nil {
				return nil, err
			}
			values = append(values, value)
		case xml.EndElement:
			if element.Name.Local == start.Name.Local {
				return values, nil
			}
		}
	}
}
