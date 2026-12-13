package run

// Builders for minimal WebAssembly modules: the header and an import section are all checkImports reads.

type testImport struct {
	module string
	name   string
	kind   byte
}

func uleb(value int) []byte {
	var encoded []byte
	for {
		next := byte(value & 0x7f)
		value >>= 7
		if value == 0 {
			return append(encoded, next)
		}
		encoded = append(encoded, next|0x80)
	}
}

func name(text string) []byte {
	return append(uleb(len(text)), text...)
}

func importSection(imports ...testImport) []byte {
	payload := uleb(len(imports))
	for _, entry := range imports {
		payload = append(payload, name(entry.module)...)
		payload = append(payload, name(entry.name)...)
		payload = append(payload, entry.kind)
		switch entry.kind {
		case 0:
			payload = append(payload, 0)
		case 2:
			payload = append(payload, 0, 1)
		}
	}
	return append(append([]byte{importSectionID}, uleb(len(payload))...), payload...)
}

func testModule(imports ...testImport) []byte {
	note := append(name("note"), 'x')
	module := append([]byte{}, wasmHeader...)
	module = append(module, 0)
	module = append(module, uleb(len(note))...)
	module = append(module, note...)
	return append(module, importSection(imports...)...)
}

func wasi(function string) testImport {
	return testImport{module: wasiModule, name: function, kind: functionImportKind}
}

func helloModule() []byte {
	return testModule(wasi("fd_write"), wasi("proc_exit"))
}
