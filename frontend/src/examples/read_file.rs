// The sandbox has no filesystem: the program is refused before it runs.
fn main() {
    match std::fs::read_to_string("/etc/passwd") {
        Ok(text) => println!("{text}"),
        Err(error) => println!("{error}"),
    }
}
