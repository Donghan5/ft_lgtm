fn main() { let mut kept: Vec<Vec<u8>> = Vec::new(); for i in 0..20 { kept.push(vec![i; 100_000]); } println!("{}", kept.iter().map(|k| k[7] as u32).sum::<u32>()); }
