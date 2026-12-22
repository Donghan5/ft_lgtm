use std::hint::black_box;
fn main() {
    let mut sum = 0u64;
    for i in 0..1_000_000u64 {
        sum += black_box(Box::new([i; 4]))[0];
    }
    println!("{sum}");
}
