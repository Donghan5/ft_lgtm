#[inline(never)]
fn spin_hot(seed: u32) -> u32 {
    (0..2_000_000u32).fold(seed, |x, i| (x ^ i).wrapping_mul(16777619).rotate_left(5))
}
fn main() {
    println!("{}", (0..100).fold(1, |x, _| spin_hot(x)));
}
