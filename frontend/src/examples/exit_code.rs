// Reports an error on stderr and exits with code 3, like a failing command-line tool.
use std::{env, process};

fn main() {
    println!("reading settings");
    match env::var("CONFIG_PATH") {
        Ok(path) => println!("using {path}"),
        Err(error) => {
            eprintln!("error: CONFIG_PATH: {error}");
            process::exit(3);
        }
    }
}
