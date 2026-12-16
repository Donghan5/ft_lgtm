// The sandbox stops the program after 5 seconds and keeps what it printed.
use std::hint::black_box;

fn main() {
    println!("counting forever");
    let mut count = 0u64;
    loop {
        count = black_box(count.wrapping_add(1));
    }
}
