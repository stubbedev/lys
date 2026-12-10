package tables

import (
	"encoding/binary"
	"testing"
)

func lysScriptList(scripts, langSys, features int) []byte {
	scriptAt := 2 + 6*scripts
	langSysAt := 4 + 6*langSys
	b := binary.BigEndian.AppendUint16(nil, uint16(scripts))
	for range scripts {
		b = append(b, 'l', 'a', 't', 'n')
		b = binary.BigEndian.AppendUint16(b, uint16(scriptAt))
	}
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, uint16(langSys))
	for range langSys {
		b = append(b, 'D', 'E', 'U', ' ')
		b = binary.BigEndian.AppendUint16(b, uint16(langSysAt))
	}
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, 0xFFFF)
	b = binary.BigEndian.AppendUint16(b, uint16(features))
	for i := range features {
		b = binary.BigEndian.AppendUint16(b, uint16(i))
	}
	return b
}

func TestScriptListsDecodeTheirLanguageSystems(t *testing.T) {
	list, _, err := ParseScriptList(lysScriptList(2, 3, 10))
	if err != nil {
		t.Fatalf("a script list of 2 scripts of 3 language systems: %v", err)
	}
	if len(list.Scripts) != 2 || len(list.Scripts[1].LangSys) != 3 || len(list.Scripts[1].LangSys[2].FeatureIndices) != 10 {
		t.Errorf("the list decodes as %+v", list)
	}
}

func TestScriptListsNamingOneArrayOverAndOverAreRejected(t *testing.T) {
	data := lysScriptList(1000, 1000, 1000)
	if _, _, err := ParseScriptList(data); err == nil {
		t.Errorf("a %d-byte script list naming one 1000-feature language system a million times decodes", len(data))
	}
}
