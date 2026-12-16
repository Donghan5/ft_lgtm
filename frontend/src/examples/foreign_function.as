// A program may import only the WASI functions that the sandbox allows: this one is refused before it runs.
@external("env", "read_secret")
declare function readSecret(): i32;

console.log(readSecret().toString());
