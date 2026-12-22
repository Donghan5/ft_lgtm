use std::hint::black_box;
fn main() { let mut s = 0u64; for i in 0..1_000_000u64 { let b = black_box(Box::new([i; 4])); s += b[0]; } let v: Vec<u8> = black_box(vec![0; 1_000_000]); println!("{} {}", s, v.len()); }
