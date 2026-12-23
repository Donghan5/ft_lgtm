// Tries to print about 6 MB: stopped at the 10 kB output limit.
fn main() {
    for line in 0..100_000 {
        println!("line {line:>6}: the quick brown fox jumps over the lazy dog");
    }
}
