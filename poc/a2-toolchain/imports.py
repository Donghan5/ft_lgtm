import fnmatch
import sys
from collections.abc import Iterator
from pathlib import Path
from typing import NamedTuple

WASM_HEADER = b"\0asm\x01\0\0\0"
WASI_MODULE = "wasi_snapshot_preview1"
ALLOWED_FUNCTIONS = (
    "fd_write",
    "fd_read",
    "fd_close",
    "fd_seek",
    "fd_fdstat_get",
    "proc_exit",
    "args_*",
    "environ_*",
    "clock_*",
    "random_get",
    "sched_yield",
)

IMPORT_SECTION = 2
MEMORY_SECTION = 5

FUNCTION_KIND = 0
TABLE_KIND = 1
MEMORY_KIND = 2
GLOBAL_KIND = 3

TABLE_ELEMENT_TYPE_SIZE = 1
GLOBAL_TYPE_SIZE = 2

LEB128_PAYLOAD_BITS = 7
LEB128_PAYLOAD_MASK = 0x7F
LEB128_CONTINUATION_FLAG = 0x80
LIMITS_HAS_MAXIMUM_FLAG = 0x01

EXIT_ALLOWED = 0
EXIT_DENIED = 1
EXIT_UNREADABLE = 2

MemoryLimits = tuple[int, int | None]


class WasmFormatError(Exception):
    pass


class Import(NamedTuple):
    module: str
    name: str
    kind: int


class WasmReader:
    def __init__(self, content: bytes) -> None:
        self._content = content
        self._offset = 0

    def has_remaining(self) -> bool:
        return self._offset < len(self._content)

    def read_bytes(self, length: int) -> bytes:
        end = self._offset + length
        if end > len(self._content):
            raise WasmFormatError("truncated wasm module")
        chunk = self._content[self._offset:end]
        self._offset = end
        return chunk

    def read_byte(self) -> int:
        return self.read_bytes(1)[0]

    def read_unsigned(self) -> int:
        value = 0
        shift = 0
        while True:
            byte = self.read_byte()
            value |= (byte & LEB128_PAYLOAD_MASK) << shift
            if not byte & LEB128_CONTINUATION_FLAG:
                return value
            shift += LEB128_PAYLOAD_BITS

    def read_name(self) -> str:
        return self.read_bytes(self.read_unsigned()).decode()

    def read_limits(self) -> MemoryLimits:
        flags = self.read_unsigned()
        minimum = self.read_unsigned()
        if flags & LIMITS_HAS_MAXIMUM_FLAG:
            return minimum, self.read_unsigned()
        return minimum, None


def skip_import_type(reader: WasmReader, kind: int) -> None:
    if kind == FUNCTION_KIND:
        reader.read_unsigned()
    elif kind == TABLE_KIND:
        reader.read_bytes(TABLE_ELEMENT_TYPE_SIZE)
        reader.read_limits()
    elif kind == MEMORY_KIND:
        reader.read_limits()
    elif kind == GLOBAL_KIND:
        reader.read_bytes(GLOBAL_TYPE_SIZE)
    else:
        raise WasmFormatError(f"unknown import kind {kind}")


def read_import(reader: WasmReader) -> Import:
    module = reader.read_name()
    name = reader.read_name()
    kind = reader.read_byte()
    skip_import_type(reader, kind)
    return Import(module, name, kind)


def read_imports(reader: WasmReader) -> list[Import]:
    count = reader.read_unsigned()
    return [read_import(reader) for _ in range(count)]


def read_first_memory(reader: WasmReader) -> MemoryLimits | None:
    count = reader.read_unsigned()
    if count == 0:
        return None
    return reader.read_limits()


def read_sections(reader: WasmReader) -> Iterator[tuple[int, WasmReader]]:
    while reader.has_remaining():
        section_id = reader.read_byte()
        length = reader.read_unsigned()
        yield section_id, WasmReader(reader.read_bytes(length))


def parse_module(content: bytes) -> tuple[list[Import], MemoryLimits | None]:
    if not content.startswith(WASM_HEADER):
        raise WasmFormatError("not a core wasm module")
    imports: list[Import] = []
    memory = None
    for section_id, section in read_sections(WasmReader(content[len(WASM_HEADER):])):
        if section_id == IMPORT_SECTION:
            imports = read_imports(section)
        elif section_id == MEMORY_SECTION:
            memory = read_first_memory(section)
    return imports, memory


def is_allowed(imported: Import) -> bool:
    return (
        imported.module == WASI_MODULE
        and imported.kind == FUNCTION_KIND
        and any(fnmatch.fnmatchcase(imported.name, pattern) for pattern in ALLOWED_FUNCTIONS)
    )


def print_report(
    imports: list[Import], memory: MemoryLimits | None, denied: list[str]
) -> None:
    names = ",".join(imported.name for imported in imports)
    print(f"pages={memory} imports={names or '-'}")
    print(f"denied={','.join(denied) or '-'}")


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: imports.py <module.wasm>", file=sys.stderr)
        return EXIT_UNREADABLE
    path = Path(sys.argv[1])
    try:
        imports, memory = parse_module(path.read_bytes())
    except (OSError, UnicodeDecodeError, WasmFormatError) as error:
        print(f"{path}: {error}", file=sys.stderr)
        return EXIT_UNREADABLE
    denied = [f"{i.module}.{i.name}" for i in imports if not is_allowed(i)]
    print_report(imports, memory, denied)
    return EXIT_DENIED if denied else EXIT_ALLOWED


if __name__ == "__main__":
    sys.exit(main())
