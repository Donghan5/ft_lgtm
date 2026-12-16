// Rust checks every index: the program panics instead of reading past the end.
fn main() {
    let primes = [2, 3, 5, 7];
    for index in 0..=primes.len() {
        println!("prime {index} is {}", primes[index]);
    }
}
