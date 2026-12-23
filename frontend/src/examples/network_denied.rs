// The sandbox has no network: the program is refused before it runs.
use std::net::TcpStream;

fn main() {
    match TcpStream::connect("1.1.1.1:80") {
        Ok(_) => println!("connected"),
        Err(error) => println!("no network access: {error}"),
    }
}
